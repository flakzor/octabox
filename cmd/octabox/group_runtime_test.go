package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestGroupControllerPrivateRuntime(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "source.json")
	if err := os.WriteFile(src, []byte(`{"experimental":{"v2ray_api":{"listen":"unix:/tmp/stats"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := DefaultSettings()
	s.Inbounds = []ManagedInbound{{ID: "i", Type: "tun", Enabled: true, Target: "group:g"}}
	path, dir, ctl, err := prepareGroupController(s, nil, src, "")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if dir == d || ctl.secret == "" || len(ctl.secret) != 64 {
		t.Fatalf("not private: %v %v", dir, ctl)
	}
	host, _, err := net.SplitHostPort(ctl.addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("not loopback: %q", ctl.addr)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0700 {
		t.Fatal(st.Mode())
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	var m map[string]interface{}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	exp := m["experimental"].(map[string]interface{})
	if exp["v2ray_api"] == nil {
		t.Fatal("lost existing runtime statistics")
	}
	clash := exp["clash_api"].(map[string]interface{})
	if clash["secret"] != ctl.secret || clash["external_controller"] != ctl.addr {
		t.Fatal("wrong controller")
	}
	original, _ := os.ReadFile(src)
	if string(original) != `{"experimental":{"v2ray_api":{"listen":"unix:/tmp/stats"}}}` {
		t.Fatal("modified persistent config")
	}
	s.ClashAPIListen = "127.0.0.1:9099"
	path2, dir2, ctl2, err := prepareGroupController(s, nil, src, "")
	if err != nil || path2 != src || dir2 != "" || ctl2.addr != "" {
		t.Fatal("user controller replaced", path2, dir2, ctl2, err)
	}
	s.ClashAPIListen = ""
	s.Inbounds[0].Enabled = false
	path2, dir2, ctl2, err = prepareGroupController(s, nil, src, "")
	if err != nil || path2 != src || dir2 != "" || ctl2.addr != "" {
		t.Fatal("unnecessary controller", err)
	}
}
