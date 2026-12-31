package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func resetGitHubCache(t *testing.T) {
	t.Helper()
	githubLatestCache.mu.Lock()
	githubLatestCache.at = time.Time{}
	githubLatestCache.release = githubRelease{}
	githubLatestCache.mu.Unlock()
}

func makeTestIPK(t *testing.T, releaseVersion string) []byte {
	t.Helper()
	control := makeControl(t, "Package: octabox\nVersion: "+releaseVersion+"\nArchitecture: aarch64-3.10\n")
	var raw bytes.Buffer
	gz := gzip.NewWriter(&raw)
	tw := tar.NewWriter(gz)
	writeEntry := func(name string, data []byte) {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(data))})
		tw.Write(data)
	}
	writeEntry("./debian-binary", []byte("2.0\n"))
	writeEntry("./data.tar.gz", []byte("data"))
	writeEntry("./control.tar.gz", control)
	tw.Close()
	gz.Close()
	return raw.Bytes()
}

func fakeGitHub(t *testing.T, latestVersion string, pkg []byte, sumOverride string) *httptest.Server {
	t.Helper()
	assetName := githubAssetName(latestVersion)
	sum := sumOverride
	if sum == "" {
		digest := sha256.Sum256(pkg)
		sum = hex.EncodeToString(digest[:])
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/"+githubRepo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		rel := githubRelease{
			TagName:     "v" + latestVersion,
			PublishedAt: "2026-01-01T00:00:00Z",
			HTMLURL:     "http://" + r.Host + "/releases/tag/v" + latestVersion,
			Assets: []githubAsset{
				{Name: assetName, BrowserDownloadURL: "http://" + r.Host + "/download/" + assetName, Size: int64(len(pkg))},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "http://" + r.Host + "/download/SHA256SUMS.txt", Size: 128},
			},
		}
		json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/download/"+assetName, func(w http.ResponseWriter, r *http.Request) {
		w.Write(pkg)
	})
	mux.HandleFunc("/download/SHA256SUMS.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", sum, assetName)
	})
	return httptest.NewServer(mux)
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0.2", "1.0.1", 1},
		{"1.0.1", "1.0.1", 0},
		{"1.0.1", "1.0.2", -1},
		{"1.10.0", "1.9.0", 1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.1-rc1", "1.0.1", -1},
		{"1.0.1", "1.0.1-rc1", 1},
		{"1.0.1-rc1", "1.0.1-rc2", -1},
		{"1.0.1-rc.10", "1.0.1-rc.2", 1},
		{"1.0.1-rc.2", "1.0.1-rc.10", -1},
		{"1.0.1-alpha.1", "1.0.1-alpha.beta", -1},
	} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Fatalf("compareVersions(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseSHA256Sums(t *testing.T) {
	good := strings.Repeat("ab", 32)
	data := []byte(good + "  octabox_1.2.3_aarch64-3.10.ipk\n" + strings.Repeat("cd", 32) + " *other.deb\n")
	sum, err := parseSHA256Sums(data, "octabox_1.2.3_aarch64-3.10.ipk")
	if err != nil || sum != good {
		t.Fatalf("%q %v", sum, err)
	}
	if _, err := parseSHA256Sums(data, "missing.ipk"); err == nil {
		t.Fatal("missing asset accepted")
	}
	if _, err := parseSHA256Sums([]byte("zz  octabox_1.2.3_aarch64-3.10.ipk\n"), "octabox_1.2.3_aarch64-3.10.ipk"); err == nil {
		t.Fatal("bad checksum accepted")
	}
}

func TestGitHubUpdateStatusAndDownload(t *testing.T) {
	origDist := distribution
	distribution = "keenetic"
	defer func() { distribution = origDist }()
	origBase := githubAPIBase
	defer func() { githubAPIBase = origBase }()
	resetGitHubCache(t)
	defer resetGitHubCache(t)

	pkg := makeTestIPK(t, "999.0.0")
	srv := fakeGitHub(t, "999.0.0", pkg, "")
	defer srv.Close()
	githubAPIBase = srv.URL

	st := openTestStore(t, t.TempDir())
	a := &App{store: st}
	dir := t.TempDir()

	w := httptest.NewRecorder()
	a.githubUpdateStatus(w, httptest.NewRequest("GET", "/api/update/github/status?refresh=1", nil))
	if w.Code != 200 {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	var status map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status["latestVersion"] != "999.0.0" || status["updateAvailable"] != true || status["assetName"] != "octabox_999.0.0_aarch64-3.10.ipk" {
		t.Fatalf("unexpected status: %+v", status)
	}

	w = httptest.NewRecorder()
	a.downloadGitHubUpdateIn(w, httptest.NewRequest("POST", "/api/update/github", nil), dir, st.dir)
	if w.Code != 200 {
		t.Fatalf("download: %d %s", w.Code, w.Body.String())
	}
	var info updateInfo
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(pkg)
	if info.Version != "999.0.0" || info.SHA256 != hex.EncodeToString(digest[:]) || info.Size != int64(len(pkg)) {
		t.Fatalf("unexpected info: %+v", info)
	}
	if _, err := os.Stat(filepath.Join(dir, pendingPackageName())); err != nil {
		t.Fatalf("pending package not saved: %v", err)
	}
}

func TestGitHubDownloadRejectsBadSums(t *testing.T) {
	origDist := distribution
	distribution = "keenetic"
	defer func() { distribution = origDist }()
	origBase := githubAPIBase
	defer func() { githubAPIBase = origBase }()
	resetGitHubCache(t)
	defer resetGitHubCache(t)

	pkg := makeTestIPK(t, "999.0.0")
	srv := fakeGitHub(t, "999.0.0", pkg, strings.Repeat("00", 32))
	defer srv.Close()
	githubAPIBase = srv.URL

	st := openTestStore(t, t.TempDir())
	a := &App{store: st}
	dir := t.TempDir()
	w := httptest.NewRecorder()
	a.downloadGitHubUpdateIn(w, httptest.NewRequest("POST", "/api/update/github", nil), dir, st.dir)
	if w.Code != 502 {
		t.Fatalf("download with bad sums: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, pendingPackageName())); !os.IsNotExist(err) {
		t.Fatalf("pending package must not be saved on checksum mismatch")
	}
}
