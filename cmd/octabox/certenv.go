package main

import (
	"crypto/x509"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Keep the probe's trust anchors aligned with sing-box's embedded stores.
// The PEM data is from the same sing-box-extended source revision as the
// bundled core (ec8956ae07d2c0103b19d56b02f0c798e802a68b).
var (
	//go:embed certs/mozilla.pem
	embeddedMozillaRoots string
	//go:embed certs/chrome.pem
	embeddedChromeRoots string
)

const (
	entwareCertFile = "/opt/etc/ssl/certs/ca-certificates.crt"
	entwareCertDir  = "/opt/etc/ssl/certs"
)

// configureSystemCertEnv makes Go's system root loader work on Entware, whose
// ca-bundle lives under /opt/etc/ssl instead of the usual /etc/ssl paths.
// Explicitly provided SSL_CERT_FILE/SSL_CERT_DIR values are left untouched.
func configureSystemCertEnv() {
	if os.Getenv("SSL_CERT_FILE") == "" {
		if info, err := os.Stat(entwareCertFile); err == nil && !info.IsDir() {
			_ = os.Setenv("SSL_CERT_FILE", entwareCertFile)
		}
	}
	if os.Getenv("SSL_CERT_DIR") == "" {
		if info, err := os.Stat(entwareCertDir); err == nil && info.IsDir() {
			_ = os.Setenv("SSL_CERT_DIR", entwareCertDir)
		}
	}
}

func applyCoreEnvironment(cmd *exec.Cmd) {
	configureSystemCertEnv()
	cmd.Env = os.Environ()
}

func systemCertPool(settings Settings) (*x509.CertPool, error) {
	store := strings.ToLower(strings.TrimSpace(settings.CertificateStore))
	var pool *x509.CertPool
	switch store {
	case "mozilla":
		pool = x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(embeddedMozillaRoots)) {
			return nil, fmt.Errorf("не удалось разобрать встроенные сертификаты Mozilla")
		}
	case "chrome":
		pool = x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(embeddedChromeRoots)) {
			return nil, fmt.Errorf("не удалось разобрать встроенные сертификаты Chrome")
		}
	case "none":
		pool = x509.NewCertPool()
	case "", "system":
		systemPool, err := x509.SystemCertPool()
		if err != nil || systemPool == nil {
			systemPool = x509.NewCertPool()
		}
		pool = systemPool
	default:
		return nil, fmt.Errorf("неизвестное хранилище сертификатов: %s", settings.CertificateStore)
	}
	if err := addConfiguredCertificates(pool, settings); err != nil {
		return nil, err
	}
	return pool, nil
}

func addConfiguredCertificates(pool *x509.CertPool, settings Settings) error {
	if certificate := strings.TrimSpace(settings.Certificate); certificate != "" {
		if !pool.AppendCertsFromPEM([]byte(certificate)) {
			return fmt.Errorf("не удалось разобрать дополнительный сертификат CA")
		}
	}
	if path := strings.TrimSpace(settings.CertificatePath); path != "" {
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("чтение сертификата CA %s: %w", path, err)
		}
		if !pool.AppendCertsFromPEM(content) {
			return fmt.Errorf("не удалось разобрать сертификат CA в %s", path)
		}
	}
	return nil
}
