package main

// Keenetic-only experimental client-address preservation. Rules are IPv4 and
// scoped to TCP/UDP leaving enabled TUN interfaces; unrelated NAT is untouched.
//
// On this device the whole SBXCN_* chain has been observed to disappear while
// the core kept running. A monitor therefore re-verifies the chain, its rules
// and the POSTROUTING jump and repairs them in place: no core restart and no
// conntrack clearing, existing flows are never interrupted. Repair is refused
// when the chain holds rules this application did not install. Foreign writers
// that ignore the xtables lock can still interleave between single commands;
// windows are kept short and every write is verified again after applying.
import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const clientNATPrefix = "OCTACN_"

var validClientNATChain = regexp.MustCompile(`^OCTACN_[0-9]+_[0-9]+$`)
var validClientNATInterface = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,15}$`)

func clientNATInterfaces(s Settings) []string {
	if isUbuntu() {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, in := range effectiveInbounds(s) {
		if in.Enabled && in.Type == "tun" && validClientNATInterface.MatchString(in.InterfaceName) && !seen[in.InterfaceName] {
			seen[in.InterfaceName] = true
			out = append(out, in.InterfaceName)
		}
	}
	return out
}
func natRun(args ...string) error { return firewallCommand(append([]string{"-t", "nat"}, args...)...) }
func natCapture(args ...string) (string, error) {
	return firewallCapture(append([]string{"-t", "nat"}, args...)...)
}

// clientNATRuleSpec is the only rule shape this application installs.
func clientNATRuleSpec(name, proto string) []string {
	return []string{"-o", name, "-p", proto, "-j", "ACCEPT"}
}
func clientNATExpected(ifaces []string) [][]string {
	var out [][]string
	for _, name := range ifaces {
		for _, proto := range []string{"tcp", "udp"} {
			out = append(out, clientNATRuleSpec(name, proto))
		}
	}
	return out
}

// isCanonicalClientNATRule reports whether a rule found inside an SBXCN chain
// has exactly the shape this application installs, so cleanup may remove it.
// Anything else is foreign and keeps the chain alive.
func isCanonicalClientNATRule(rule []string) bool {
	return len(rule) == 6 && rule[0] == "-o" && validClientNATInterface.MatchString(rule[1]) &&
		rule[2] == "-p" && (rule[3] == "tcp" || rule[3] == "udp") &&
		rule[4] == "-j" && rule[5] == "ACCEPT"
}

// parseNATSnapshot reads `iptables -t nat -S` output into user-chain rules and
// ordered POSTROUTING rules. Lines that do not parse cleanly become foreign
// rules, which can only cause a safe refusal and never a deletion.
func parseNATSnapshot(out string) (map[string][][]string, [][]string) {
	chains := map[string][][]string{}
	var post [][]string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "-N" {
			if _, ok := chains[f[1]]; !ok {
				chains[f[1]] = [][]string{}
			}
			continue
		}
		if len(f) >= 3 && f[0] == "-A" {
			rule := slices.Clone(f[2:])
			if f[1] == "POSTROUTING" {
				post = append(post, rule)
			} else {
				chains[f[1]] = append(chains[f[1]], rule)
			}
		}
	}
	return chains, post
}

func natRuleIn(needle []string, rules [][]string) bool {
	for _, r := range rules {
		if slices.Equal(r, needle) {
			return true
		}
	}
	return false
}

// reconcileClientNAT verifies and, when needed, repairs only this run's chain
// and jump. It reports whether anything was written. A chain containing rules
// this application did not install is left completely untouched.
// natRepair describes one reconcile pass: what was found damaged (empty when
// intact) and, when anything was wrong, the nat table exactly as it looked
// before this pass wrote anything — forensic evidence of who removed or
// rewrote the rules.
type natRepair struct {
	Wrote    bool
	Damage   string
	Snapshot string
}

func reconcileClientNAT(chain string, ifaces []string) (natRepair, error) {
	var rep natRepair
	out, err := natCapture("-S")
	if err != nil {
		return rep, err
	}
	chains, post := parseNATSnapshot(out)
	expected := clientNATExpected(ifaces)
	var damage []string
	inner, exists := chains[chain]
	if !exists {
		damage = append(damage, "цепочка отсутствовала")
		rep.Snapshot = out
		if err := natRun("-N", chain); err != nil {
			return rep, err
		}
		rep.Wrote = true
		for _, rule := range expected {
			if err := natRun(append([]string{"-A", chain}, rule...)...); err != nil {
				return rep, err
			}
		}
	} else {
		present := 0
		for _, rule := range expected {
			if natRuleIn(rule, inner) {
				present++
			}
		}
		if present != len(inner) {
			rep.Snapshot = out
			return rep, fmt.Errorf("в своей цепочке обнаружены лишние или повторные правила: ремонт остановлен")
		}
		missing := false
		for _, rule := range expected {
			if !natRuleIn(rule, inner) {
				missing = true
				if err := natRun(append([]string{"-A", chain}, rule...)...); err != nil {
					return rep, err
				}
				rep.Wrote = true
			}
		}
		if missing {
			damage = append(damage, "не хватало правил в цепочке")
			rep.Snapshot = out
		}
	}
	jump := []string{"-j", chain}
	jumpCount := natCountRules(post, jump)
	if len(post) > 0 && slices.Equal(post[0], jump) && jumpCount == 1 {
		rep.Damage = strings.Join(damage, "; ")
		return rep, nil
	}
	switch {
	case jumpCount == 0:
		damage = append(damage, "переход в POSTROUTING отсутствовал")
	case jumpCount > 1:
		damage = append(damage, "переход в POSTROUTING был продублирован")
	default:
		damage = append(damage, "переход в POSTROUTING был не первым")
	}
	rep.Snapshot = out
	// The jump must sit first in POSTROUTING, before any general masquerade.
	for i := 0; i < 8 && natRun("-C", "POSTROUTING", "-j", chain) == nil; i++ {
		if err := natRun("-D", "POSTROUTING", "-j", chain); err != nil {
			return rep, err
		}
		rep.Wrote = true
	}
	if err := natRun("-I", "POSTROUTING", "1", "-j", chain); err != nil {
		return rep, err
	}
	rep.Wrote = true
	rep.Damage = strings.Join(damage, "; ")
	return rep, nil
}

func natCountRules(rules [][]string, needle []string) int {
	n := 0
	for _, r := range rules {
		if slices.Equal(r, needle) {
			n++
		}
	}
	return n
}

// verifyClientNAT re-reads the table after a repair. A foreign writer that
// ignored the lock cannot be excluded, but a repair that did not survive is
// reported instead of silently assumed done.
func verifyClientNAT(chain string, ifaces []string) error {
	out, err := natCapture("-S")
	if err != nil {
		return err
	}
	chains, post := parseNATSnapshot(out)
	expected := clientNATExpected(ifaces)
	inner := chains[chain]
	if len(inner) != len(expected) {
		return fmt.Errorf("повторная сверка не подтвердила правила цепочки")
	}
	for _, rule := range expected {
		if !natRuleIn(rule, inner) {
			return fmt.Errorf("повторная сверка не подтвердила правила цепочки")
		}
	}
	jump := []string{"-j", chain}
	if len(post) == 0 || !slices.Equal(post[0], jump) || natCountRules(post, jump) != 1 {
		return fmt.Errorf("повторная сверка не подтвердила переход в POSTROUTING")
	}
	return nil
}

// removeClientNAT removes only what this application installs: the jump and
// rules with its exact canonical shape. A chain that still holds foreign rules
// is kept, with a message, instead of being flushed.
func removeClientNAT(chain string) error {
	if !validClientNATChain.MatchString(chain) {
		return fmt.Errorf("invalid Octabox NAT chain")
	}
	for i := 0; i < 8 && natRun("-C", "POSTROUTING", "-j", chain) == nil; i++ {
		if err := natRun("-D", "POSTROUTING", "-j", chain); err != nil {
			return err
		}
	}
	out, err := natCapture("-S", chain)
	if err != nil {
		return nil // chain is already gone
	}
	chains, _ := parseNATSnapshot(out)
	for _, rule := range chains[chain] {
		if isCanonicalClientNATRule(rule) {
			if err := natRun(append([]string{"-D", chain}, rule...)...); err != nil {
				return err
			}
		}
	}
	if out, err := natCapture("-S", chain); err == nil {
		if chains, _ := parseNATSnapshot(out); len(chains[chain]) > 0 {
			return fmt.Errorf("цепочка %s сохранена: содержит чужие правила", chain)
		}
	}
	return natRun("-X", chain)
}

func clearStaleClientNAT() error {
	var errors []string
	// A hook from a crashed run must not resurrect a stale chain.
	if e := removeClientNATHook(); e != nil {
		errors = append(errors, e.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "iptables", "-t", "nat", "-S").Output()
	if err != nil {
		if len(errors) > 0 {
			return fmt.Errorf("%s", strings.Join(append(errors, err.Error()), "; "))
		}
		return err
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "-N" && validClientNATChain.MatchString(f[1]) {
			if e := removeClientNAT(f[1]); e != nil {
				errors = append(errors, e.Error())
			}
		}
	}
	if len(errors) > 0 {
		return fmt.Errorf("%s", strings.Join(errors, "; "))
	}
	return nil
}

// KeeneticOS rewrites its whole nat table on network events (NDMS) and erases
// foreign chains with it. The official extension point for that is a hook in
// /opt/etc/ndm/netfilter.d: NDMS runs executable scripts there right after a
// table is rewritten, with $type (iptables|ip6tables) and $table (nat|filter|
// mangle) in the environment. This hook re-creates our chain within the same
// rewrite that removed it, so there is no window without client NAT. The
// monitor below remains the safety net when the hook cannot be installed.
var clientNATHookDir = "/opt/etc/ndm/netfilter.d"

func clientNATHookPath() string {
	return filepath.Join(clientNATHookDir, "octabox-client-nat.sh")
}

// renderClientNATHook returns the idempotent hook script: every command
// tolerates running twice and the jump is inserted only when missing. The
// chain name and interface names are validated upstream, so they are safe to
// embed literally.
func renderClientNATHook(chain string, ifaces []string) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("# octabox: восстанавливает цепочку клиентского NAT сразу после\n")
	b.WriteString("# пересборки таблицы nat силами KeeneticOS (NDMS). Файл создаёт и\n")
	b.WriteString("# удаляет панель octabox; вручную не редактировать.\n")
	b.WriteString("[ \"${type:-$1}\" = \"iptables\" ] || exit 0\n")
	b.WriteString("[ \"${table:-$2}\" = \"nat\" ] || exit 0\n")
	fmt.Fprintf(&b, "chain=%s\n", chain)
	b.WriteString("iptables -t nat -F \"$chain\" 2>/dev/null\n")
	b.WriteString("iptables -t nat -N \"$chain\" 2>/dev/null\n")
	for _, name := range ifaces {
		for _, proto := range []string{"tcp", "udp"} {
			fmt.Fprintf(&b, "iptables -t nat -A \"$chain\" -o %s -p %s -j ACCEPT\n", name, proto)
		}
	}
	b.WriteString("iptables -t nat -C POSTROUTING -j \"$chain\" 2>/dev/null || iptables -t nat -I POSTROUTING 1 -j \"$chain\" 2>/dev/null\n")
	b.WriteString("exit 0\n")
	return b.String()
}

// installClientNATHook writes the hook only when its content would change, so
// the steady state performs no disk writes at all.
func installClientNATHook(chain string, ifaces []string) error {
	if !validClientNATChain.MatchString(chain) {
		return fmt.Errorf("invalid Octabox NAT chain")
	}
	script := renderClientNATHook(chain, ifaces)
	if old, err := os.ReadFile(clientNATHookPath()); err == nil && string(old) == script {
		return nil
	}
	if err := os.MkdirAll(clientNATHookDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(clientNATHookPath(), []byte(script), 0755)
}

func removeClientNATHook() error {
	if err := os.Remove(clientNATHookPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// The independent watcher removes only its own uniquely named chain after the
// panel or the core has actually exited. Process identity is PID plus start
// time, so a recycled PID cannot keep the chain alive. A later start has a
// different chain, so cleanup cannot remove the new run's rules. Kernel
// firewall state disappears on reboot.
const clientNATWatcher = `
chain="$1"; panel="$2"; panel_start="$3"; core="$4"; core_start="$5"
alive() {
  st=$(cat "/proc/$1/stat" 2>/dev/null) || return 1
  rest=${st##*) }
  case "${rest%% *}" in Z|X) return 1 ;; esac
  i=1; start=
  for w in $rest; do
    [ "$i" -eq 20 ] && start=$w
    i=$((i+1))
  done
  [ -n "$start" ] && [ "$start" = "$2" ]
}
cleanup() {
  n=0
  while [ "$n" -lt 8 ] && iptables -t nat -D POSTROUTING -j "$chain" 2>/dev/null; do n=$((n+1)); done
  iptables -t nat -S "$chain" 2>/dev/null | while read -r line; do
    set -- $line
    if [ "$#" -eq 8 ] && [ "$1" = "-A" ] && [ "$2" = "$chain" ] && [ "$3" = "-o" ] && [ "$5" = "-p" ] && [ "$7" = "-j" ] && [ "$8" = "ACCEPT" ]; then
      case "$4" in ''|*[!a-zA-Z0-9_.-]*) ;; *)
        case "$6" in tcp|udp) iptables -t nat -D "$chain" "$3" "$4" "$5" "$6" "$7" "$8" 2>/dev/null ;; esac
      ;;
      esac
    fi
  done
  iptables -t nat -X "$chain" 2>/dev/null
  [ -n "$6" ] && rm -f "$6" 2>/dev/null
}
trap 'cleanup; exit 0' TERM INT HUP
while alive "$panel" "$panel_start" && alive "$core" "$core_start"; do sleep 2; done
cleanup
`

type clientNATLease struct {
	chain   string
	watcher *exec.Cmd
	done    chan error
	stopMon chan struct{}
	monDone chan struct{}
	monOn   bool
}

// clientNATInterval is the safety-net cadence of monitorClientNAT. The
// netfilter.d hook already repairs the chain inside the very NDMS rewrite
// that removed it, so this loop only has to catch damage the hook cannot
// see; 10s keeps iptables exec pressure negligible on weak routers
// (6 passes/min instead of 60). Tests shorten it via fastClientNATTicks.
var clientNATInterval = 10 * time.Second

// monitorClientNAT keeps the chain, its rules and the jump in place while the
// core lives. It exits without cleanup when the core identity disappears; the
// independent watcher or the process waiter owns removal.
func monitorClientNAT(chain string, ifaces []string, corePID int, coreStart string, stop <-chan struct{}, done chan<- struct{}, status func(string)) {
	defer close(done)
	ticker := time.NewTicker(clientNATInterval)
	defer ticker.Stop()
	last := ""
	restored := 0
	lastRestoredAt := time.Time{}
	var recent []time.Time
	fighting := false
	lastSnapshotLog := time.Time{}
	var lastHookCheck time.Time
	for {
		select {
		case <-stop:
			return
		default:
		}
		id, err := identifyCore(corePID)
		if err != nil || id.Start != coreStart {
			return
		}
		rep, err := reconcileClientNAT(chain, ifaces)
		if err == nil && rep.Wrote {
			if verr := verifyClientNAT(chain, ifaces); verr != nil {
				err = verr
			}
		}
		if rep.Wrote {
			// Every repair is an event: what was damaged and how the table
			// looked before the repair — evidence of who removed the rules.
			log.Printf("TUN client NAT: восстановление %s: %s", chain, rep.Damage)
			// The full pre-repair table is forensic evidence, but during a
			// storm it floods the journal: log it once per quiet window.
			// An empty table is itself evidence — someone flushed everything.
			if lastSnapshotLog.IsZero() || time.Since(lastSnapshotLog) >= 15*time.Minute {
				if rep.Snapshot != "" {
					log.Printf("TUN client NAT: таблица nat до ремонта:\n%s", rep.Snapshot)
				} else {
					log.Printf("TUN client NAT: таблица nat до ремонта: пусто")
				}
				lastSnapshotLog = time.Now()
			}
			if herr := installClientNATHook(chain, ifaces); herr != nil {
				log.Printf("TUN client NAT: хук netfilter.d не установлен: %v", herr)
			}
			restored++
			lastRestoredAt = time.Now()
			recent = append(recent, lastRestoredAt)
			if len(recent) > 8 {
				recent = recent[len(recent)-8:]
			}
		}
		// Re-check the hook on a wall-clock cadence, not per tick: the
		// tick is now 10s, and a deleted hook should still be restored
		// within about half a minute.
		if lastHookCheck.IsZero() || time.Since(lastHookCheck) >= 30*time.Second {
			lastHookCheck = time.Now()
			if _, serr := os.Stat(clientNATHookPath()); os.IsNotExist(serr) {
				if herr := installClientNATHook(chain, ifaces); herr != nil {
					log.Printf("TUN client NAT: хук netfilter.d не установлен: %v", herr)
				}
			}
		}
		fight := len(recent) >= 3 && recent[len(recent)-3].After(time.Now().Add(-10*time.Minute))
		if fight && !fighting {
			log.Printf("TUN client NAT: частые восстановления — правила, похоже, удаляет другая программа; снимки таблицы nat в журнале")
		}
		fighting = fight
		var state string
		switch {
		case err != nil:
			state = "ошибка: " + err.Error()
		case restored > 0:
			state = fmt.Sprintf("активна, восстановлена в %s (%d)", lastRestoredAt.Format("15:04:05"), restored)
		default:
			state = "активна"
		}
		if state != last {
			if err != nil {
				log.Printf("TUN client NAT: %s", err)
				if rep.Snapshot != "" && !rep.Wrote {
					log.Printf("TUN client NAT: таблица nat при отказе:\n%s", rep.Snapshot)
				}
			}
			last = state
		}
		status(state)
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

// startClientNAT installs the rules and takes ownership of their lifecycle.
// The watcher starts first so a panel crash during setup cannot leave a chain.
func startClientNAT(s Settings, corePID int, status func(string)) (*clientNATLease, error) {
	ifaces := clientNATInterfaces(s)
	if len(ifaces) == 0 {
		return nil, nil
	}
	chain := fmt.Sprintf("%s%d_%d", clientNATPrefix, os.Getpid(), corePID)
	if !validClientNATChain.MatchString(chain) {
		return nil, fmt.Errorf("invalid chain")
	}
	coreID, err := identifyCore(corePID)
	if err != nil {
		return nil, fmt.Errorf("NAT ядро не идентифицировано: %w", err)
	}
	panelID, err := identifyCore(os.Getpid())
	if err != nil {
		return nil, fmt.Errorf("NAT панель не идентифицирована: %w", err)
	}
	cmd := exec.Command("/bin/sh", "-c", clientNATWatcher, "octabox-nat-watch",
		chain, strconv.Itoa(os.Getpid()), panelID.Start, strconv.Itoa(corePID), coreID.Start, clientNATHookPath())
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("NAT watchdog: %w", err)
	}
	l := &clientNATLease{chain: chain, watcher: cmd, done: make(chan error, 1),
		stopMon: make(chan struct{}), monDone: make(chan struct{})}
	go func() { l.done <- cmd.Wait() }()
	fail := func(err error) (*clientNATLease, error) { l.close(); return nil, err }
	rep, err := reconcileClientNAT(chain, ifaces)
	if err != nil {
		return fail(fmt.Errorf("NAT правила: %w", err))
	}
	if rep.Wrote {
		if err := verifyClientNAT(chain, ifaces); err != nil {
			return fail(err)
		}
	}
	if err := installClientNATHook(chain, ifaces); err != nil {
		// Not fatal: the monitor keeps the chain even without the hook.
		log.Printf("TUN client NAT: хук netfilter.d не установлен: %v", err)
	}
	go monitorClientNAT(chain, ifaces, corePID, coreID.Start, l.stopMon, l.monDone, status)
	l.monOn = true
	return l, nil
}

func (l *clientNATLease) close() {
	if l == nil {
		return
	}
	if l.monOn {
		l.monOn = false
		close(l.stopMon)
		<-l.monDone
	}
	if l.watcher != nil && l.watcher.Process != nil {
		_ = l.watcher.Process.Signal(syscall.SIGTERM)
		select {
		case <-l.done:
		case <-time.After(5 * time.Second):
			_ = l.watcher.Process.Kill()
			<-l.done
		}
	}
	if err := removeClientNAT(l.chain); err != nil {
		log.Printf("TUN client NAT cleanup: %v", err)
	}
	if err := removeClientNATHook(); err != nil {
		log.Printf("TUN client NAT: хук netfilter.d не удалён: %v", err)
	}
}
