package main

import (
	"encoding/pem"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCertificateStoresAndConfiguredRoots(t *testing.T) {
	for _, name := range []string{"mozilla", "chrome"} {
		p, err := systemCertPool(Settings{CertificateStore: name})
		if err != nil || len(p.Subjects()) == 0 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	empty, err := systemCertPool(Settings{CertificateStore: "none"})
	if err != nil || len(empty.Subjects()) != 0 {
		t.Fatalf("none: %v", err)
	}
	block, _ := pem.Decode([]byte(embeddedMozillaRoots))
	if block == nil {
		t.Fatal("missing certificate")
	}
	cert := string(pem.EncodeToMemory(block))
	file := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(file, []byte(cert), 0600); err != nil {
		t.Fatal(err)
	}
	for _, settings := range []Settings{{CertificateStore: "none", Certificate: cert}, {CertificateStore: "none", CertificatePath: file}} {
		p, err := systemCertPool(settings)
		if err != nil || len(p.Subjects()) != 1 {
			t.Fatalf("configured root: %v", err)
		}
	}
	for _, settings := range []Settings{{CertificateStore: "unknown"}, {CertificateStore: "none", Certificate: "invalid"}, {CertificateStore: "none", CertificatePath: file + "missing"}} {
		if _, err := systemCertPool(settings); err == nil {
			t.Fatalf("expected failure: %+v", settings)
		}
	}
}

func TestNaiveCertificateLinkAndOutbound(t *testing.T) {
	cert := "-----BEGIN CERTIFICATE-----\nexample\n-----END CERTIFICATE-----"
	p, err := parseNaive("naive+https://u:p@example.org?certificate=" + url.QueryEscape(cert) + "&certificate_path=" + url.QueryEscape("/tmp/ca.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Naive.Certificate != cert || p.Naive.CertificatePath != "/tmp/ca.pem" {
		t.Fatalf("parsed: %+v", p.Naive)
	}
	out, err := buildNaiveOutbound(*p)
	if err != nil {
		t.Fatal(err)
	}
	tls := out["tls"].(map[string]interface{})
	if tls["certificate_path"] != "/tmp/ca.pem" || !strings.Contains(tls["certificate"].([]string)[0], "example") {
		t.Fatalf("tls: %#v", tls)
	}
	if _, exists := tls["insecure"]; exists {
		t.Fatal("naive insecure emitted")
	}
}
