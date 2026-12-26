package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditDowngradeServiceAndJournalGate(t *testing.T) {
	raw, err := os.ReadFile("../../packaging/data/opt/libexec/octabox/install-update")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                                             string
		stopFail, journal, symlink, recover, installFail bool
		wantStatus, wantCalls                            string
	}{
		{name: "safe", wantStatus: "succeeded", wantCalls: "stop\ninstall\n"},
		{name: "stop fails", stopFail: true, wantStatus: "failed", wantCalls: "stop\nstart\n"},
		{name: "journal remains", journal: true, wantStatus: "failed", wantCalls: "stop\nstart\n"},
		{name: "dangling journal symlink", symlink: true, wantStatus: "failed", wantCalls: "stop\nstart\n"},
		{name: "stop recovers journal", journal: true, recover: true, wantStatus: "succeeded", wantCalls: "stop\ninstall\n"},
		{name: "install fails", installFail: true, wantStatus: "failed", wantCalls: "stop\ninstall\nstart\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			bin := filepath.Join(d, "bin")
			if err := os.Mkdir(bin, 0700); err != nil {
				t.Fatal(err)
			}
			journal := filepath.Join(d, "journal")
			calls := filepath.Join(d, "calls")
			if tc.journal {
				if err := os.WriteFile(journal, []byte("journal"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.symlink {
				if err := os.Symlink(filepath.Join(d, "missing"), journal); err != nil {
					t.Fatal(err)
				}
			}
			service := filepath.Join(bin, "service")
			stop := "exit 0"
			if tc.stopFail {
				stop = "exit 1"
			} else if tc.recover {
				stop = fmt.Sprintf("rm -f %q; exit 0", journal)
			}
			serviceScript := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$1\" >> %q\ncase \"$1\" in stop) %s ;; start) exit 0 ;; esac\n", calls, stop)
			if err := os.WriteFile(service, []byte(serviceScript), 0700); err != nil {
				t.Fatal(err)
			}
			code := 0
			if tc.installFail {
				code = 1
			}
			opkg := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in status) if [ -f %q ]; then printf 'Version: 3.1.6\\nStatus: install user installed\\n'; else printf 'Version: 3.1.7-~rc.7\\nStatus: install user installed\\n'; fi;; compare-versions) [ \"$3\" = '=' ] && exit 1; exit 0;; *) echo install >> %q; if [ %d -eq 0 ]; then touch %q; fi; exit %d;; esac\n", filepath.Join(d, "installed"), calls, code, filepath.Join(d, "installed"), code)
			if err := os.WriteFile(filepath.Join(bin, "opkg"), []byte(opkg), 0700); err != nil {
				t.Fatal(err)
			}
			script := strings.ReplaceAll(string(raw), "/opt/var/lib/octabox-update", d)
			script = strings.ReplaceAll(script, "/opt/etc/init.d/octabox", service)
			script = strings.ReplaceAll(script, "/opt/etc/octabox/.pair-undo.json", journal)
			script = strings.Replace(script, "PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin", "PATH="+bin+":/usr/bin:/bin", 1)
			script = strings.Replace(script, "sleep 3", "sleep 0", 1)
			worker := filepath.Join(d, "worker.sh")
			if err := os.WriteFile(worker, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(d, "pending.ipk"), []byte("test"), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("sh", worker, "downgrade", "3.1.6").CombinedOutput()
			if err != nil {
				t.Fatalf("worker %v %s", err, out)
			}
			status, _ := os.ReadFile(filepath.Join(d, "status.json"))
			if !strings.Contains(string(status), tc.wantStatus) {
				t.Fatalf("status %s", status)
			}
			got, _ := os.ReadFile(calls)
			if string(got) != tc.wantCalls {
				t.Fatalf("calls got %q want %q", got, tc.wantCalls)
			}
		})
	}
}
