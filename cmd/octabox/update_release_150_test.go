package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectReal150Packages(t *testing.T) {
	dir := os.Getenv("SBX_RELEASE_DIR")
	if dir == "" {
		t.Skip("SBX_RELEASE_DIR not set")
	}
	for _, tc := range []struct {
		name, arch string
		inspect    func(string) (updateInfo, error)
	}{{"octabox_1.5.0_aarch64-3.10.ipk", "aarch64-3.10", inspectIPK}, {"octabox_1.5.0_amd64.deb", "amd64", inspectDEB}} {
		info, err := tc.inspect(filepath.Join(dir, tc.name))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if info.Version != "1.5.0" || info.Architecture != tc.arch {
			t.Fatalf("%s: %+v", tc.name, info)
		}
	}
}
