package main

import (
	"io/fs"
	"strings"
	"testing"
)

func TestWebHasNoNamedExternalRoutingTool(t *testing.T) {
	err := fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(webFS, path)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(string(b)), "magitrickle") {
			t.Errorf("external product mentioned in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
