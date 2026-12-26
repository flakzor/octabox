package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Model an opkg invocation that exits 0 without changing installed version.
// Real opkg has been observed returning 0 for a skipped downgrade; this fixture
// does not claim that specific skip occurs with --force-downgrade.
func TestAuditWorkerNoOpMustNotClaimSuccess(t *testing.T) {
	raw, err := os.ReadFile("../../packaging/data/opt/libexec/octabox/install-update")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"normal", "downgrade"} {
		t.Run(mode, func(t *testing.T) {
			d := t.TempDir()
			bin := filepath.Join(d, "bin")
			os.Mkdir(bin, 0700)
			service := filepath.Join(bin, "service")
			os.WriteFile(service, []byte("#!/bin/sh\nexit 0\n"), 0700)
			opkg := `#!/bin/sh
case "$1" in
 status) printf 'Package: octabox\nVersion: 3.1.7-~rc.8\nStatus: install user installed\n';;
 compare-versions) exit 1;;
 *) exit 0;;
esac
`
			os.WriteFile(filepath.Join(bin, "opkg"), []byte(opkg), 0700)
			s := strings.ReplaceAll(string(raw), "/opt/var/lib/octabox-update", d)
			s = strings.ReplaceAll(s, "/opt/etc/init.d/octabox", service)
			s = strings.ReplaceAll(s, "/opt/etc/octabox/.pair-undo.json", filepath.Join(d, "journal"))
			s = strings.Replace(s, "PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin", "PATH="+bin+":/usr/bin:/bin", 1)
			s = strings.Replace(s, "sleep 3", "sleep 0", 1)
			worker := filepath.Join(d, "worker.sh")
			os.WriteFile(worker, []byte(s), 0700)
			pkg := filepath.Join(d, "pending.ipk")
			os.WriteFile(pkg, []byte("fixture"), 0600)
			target := "3.1.7-~rc.9"
			if mode == "downgrade" {
				target = "3.1.6"
			}
			out, e := exec.Command("sh", worker, mode, target).CombinedOutput()
			if e != nil {
				t.Fatal(e, string(out))
			}
			b, e := os.ReadFile(filepath.Join(d, "status.json"))
			if e != nil {
				t.Fatal(e)
			}
			var status map[string]string
			if e = json.Unmarshal(b, &status); e != nil {
				t.Fatal(e)
			}
			if status["status"] != "failed" {
				t.Errorf("%s: opkg no-op reported %s", mode, status["status"])
			}
			if _, e = os.Stat(pkg); e != nil {
				t.Error(fmt.Sprintf("%s: package removed despite no-op: %v", mode, e))
			}
		})
	}
}
