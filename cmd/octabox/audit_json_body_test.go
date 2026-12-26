package main

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuditStrictJSONBody(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"valid", `{"x":1}`, true},
		{"whitespace", " \n{\"x\":1} \n", true},
		{"multiple", `{"x":1} {"x":2}`, false},
		{"garbage", `{"x":1} trailing`, false},
		{"oversized_prefix", `{"x":1}` + strings.Repeat(" ", 4<<20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", bytes.NewBufferString(tc.body))
			var dst struct {
				X int `json:"x"`
			}
			err := decodeBody(r, &dst)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t err=%v", tc.valid, err)
			}
		})
	}
}

func TestAuditJSONLimitUnknownLength(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra int
		valid bool
	}{
		{"at_limit", (4 << 20) - len(`{"x":1}`), true},
		{"over_limit", (4 << 20) - len(`{"x":1}`) + 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(`{"x":1}`+strings.Repeat(" ", tc.extra)))
			r.ContentLength = -1
			var dst struct {
				X int `json:"x"`
			}
			err := decodeBody(r, &dst)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t err=%v", tc.valid, err)
			}
			if err == nil && dst.X != 1 {
				t.Fatal(dst)
			}
		})
	}
}
