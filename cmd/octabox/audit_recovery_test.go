package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAuditRestoreWriteFailureRollsBack(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{true: "existing", false: "no_prior_files"}[existing], func(t *testing.T) {
			d := t.TempDir()
			s := NewStore(d)
			if err := s.Load(); err != nil {
				t.Fatal(err)
			}
			old, oldP := s.Snapshot()
			if existing {
				if err := s.UpdateSettings(func(v *Settings) { v.AutoStart = false }); err != nil {
					t.Fatal(err)
				}
				if err := s.replaceBackup(old, oldP); err != nil {
					t.Fatal(err)
				}
			}
			before, readErr := os.ReadFile(filepath.Join(d, "settings.json"))
			if existing && readErr != nil {
				t.Fatal(readErr)
			}
			if err := os.Mkdir(filepath.Join(d, "profiles.json.tmp"), 0700); err != nil {
				t.Fatal(err)
			}
			next := old
			next.AutoStart = !old.AutoStart
			if err := s.replaceBackup(next, oldP); err == nil {
				t.Fatal("expected profile write error")
			}
			after, err := os.ReadFile(filepath.Join(d, "settings.json"))
			if existing {
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("settings not restored: %v", err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("created settings not removed: %v", err)
			}
			got, gotP := s.Snapshot()
			if !reflect.DeepEqual(got, old) || !reflect.DeepEqual(gotP, oldP) {
				t.Fatal("memory changed despite error")
			}
			restarted := NewStore(d)
			if err := restarted.Load(); err != nil {
				t.Fatal(err)
			}
			loaded, loadedP := restarted.Snapshot()
			if !reflect.DeepEqual(loaded, old) || !reflect.DeepEqual(loadedP, oldP) {
				t.Fatal("reload differs after rollback")
			}
		})
	}
}
