package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Обновление напрямую с GitHub: панель сама находит последний релиз,
// скачивает пакет своей платформы и сверяет его SHA-256 с SHA256SUMS.txt
// из того же релиза. Дальше работает обычный путь установки с подтверждением
// паролем (installUpdate), как после ручной загрузки файла.

const githubRepo = "flakzor/octabox"
const defaultGitHubAPIBase = "https://api.github.com"
const githubLatestCacheTTL = 15 * time.Minute
const githubSumsMaxSize int64 = 64 << 10

// Переменная, а не константа, чтобы тесты могли подменить GitHub локальным сервером.
var githubAPIBase = defaultGitHubAPIBase

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	PublishedAt string        `json:"published_at"`
	HTMLURL     string        `json:"html_url"`
	Assets      []githubAsset `json:"assets"`
}

var githubLatestCache struct {
	mu      sync.Mutex
	at      time.Time
	release githubRelease
}

func githubAssetName(releaseVersion string) string {
	if isUbuntu() {
		return fmt.Sprintf("octabox_%s_amd64.deb", releaseVersion)
	}
	return fmt.Sprintf("octabox_%s_aarch64-3.10.ipk", releaseVersion)
}

type parsedVersion struct {
	core   [3]int
	suffix string
}

func splitVersion(v string) parsedVersion {
	var p parsedVersion
	if i := strings.Index(v, "-"); i >= 0 {
		p.suffix = v[i+1:]
		v = v[:i]
	}
	for i, part := range strings.Split(v, ".") {
		if i > 2 {
			break
		}
		n, _ := strconv.Atoi(part)
		p.core[i] = n
	}
	return p
}

func compareVersions(a, b string) int {
	pa, pb := splitVersion(a), splitVersion(b)
	for i := 0; i < 3; i++ {
		if pa.core[i] != pb.core[i] {
			if pa.core[i] < pb.core[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa.suffix == pb.suffix:
		return 0
	case pa.suffix == "":
		return 1
	case pb.suffix == "":
		return -1
	default:
		return compareVersionSuffix(pa.suffix, pb.suffix)
	}
}

// compareVersionSuffix orders pre-release suffixes naturally: digit runs
// compare by value, so "rc.10" sorts after "rc.2" (a plain string compare
// would invert them).
func compareVersionSuffix(a, b string) int {
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if isDigit(ca) && isDigit(cb) {
			ja := ia
			for ja < len(a) && isDigit(a[ja]) {
				ja++
			}
			jb := ib
			for jb < len(b) && isDigit(b[jb]) {
				jb++
			}
			na := strings.TrimLeft(a[ia:ja], "0")
			nb := strings.TrimLeft(b[ib:jb], "0")
			if len(na) != len(nb) {
				if len(na) < len(nb) {
					return -1
				}
				return 1
			}
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			ia, ib = ja, jb
			continue
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		ia++
		ib++
	}
	switch {
	case ia < len(a):
		return 1
	case ib < len(b):
		return -1
	}
	return 0
}

func releaseVersion(rel githubRelease) (string, bool) {
	v := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if !versionPattern.MatchString(v) {
		return "", false
	}
	return v, true
}

func findGitHubAsset(rel githubRelease, name string) (githubAsset, bool) {
	for _, a := range rel.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

func checkDownloadURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("некорректная ссылка загрузки")
	}
	if githubAPIBase == defaultGitHubAPIBase && !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("ссылка загрузки должна использовать HTTPS")
	}
	return nil
}

func parseSHA256Sums(data []byte, assetName string) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") != assetName {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			return "", fmt.Errorf("неверная контрольная сумма в SHA256SUMS.txt")
		}
		if _, err := hex.DecodeString(sum); err != nil {
			return "", fmt.Errorf("неверная контрольная сумма в SHA256SUMS.txt")
		}
		return sum, nil
	}
	return "", fmt.Errorf("в SHA256SUMS.txt нет пакета %s", assetName)
}

func latestGitHubRelease(ctx context.Context, force bool) (githubRelease, error) {
	githubLatestCache.mu.Lock()
	if !force && !githubLatestCache.at.IsZero() && time.Since(githubLatestCache.at) < githubLatestCacheTTL {
		rel := githubLatestCache.release
		githubLatestCache.mu.Unlock()
		return rel, nil
	}
	githubLatestCache.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(githubAPIBase, "/")+"/repos/"+githubRepo+"/releases/latest", nil)
	if err != nil {
		return githubRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "octabox/"+version)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return githubRelease{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return githubRelease{}, fmt.Errorf("GitHub ответил %d", resp.StatusCode)
	}
	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return githubRelease{}, err
	}
	if _, ok := releaseVersion(rel); !ok {
		return githubRelease{}, fmt.Errorf("неожиданный ответ GitHub о последнем релизе")
	}
	githubLatestCache.mu.Lock()
	githubLatestCache.at = time.Now()
	githubLatestCache.release = rel
	githubLatestCache.mu.Unlock()
	return rel, nil
}

func fetchGitHubSums(ctx context.Context, rel githubRelease, assetName string) (string, error) {
	asset, ok := findGitHubAsset(rel, "SHA256SUMS.txt")
	if !ok {
		return "", fmt.Errorf("в релизе нет SHA256SUMS.txt")
	}
	if err := checkDownloadURL(asset.BrowserDownloadURL); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "octabox/" + version)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("сервер загрузки ответил %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, githubSumsMaxSize+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > githubSumsMaxSize {
		return "", fmt.Errorf("SHA256SUMS.txt слишком большой")
	}
	return parseSHA256Sums(data, assetName)
}

func downloadGitHubPackage(ctx context.Context, rawURL, dir string) (string, string, int64, error) {
	if err := checkDownloadURL(rawURL); err != nil {
		return "", "", 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", 0, err
	}
	req.Header.Set("User-Agent", "octabox/" + version)
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", 0, fmt.Errorf("сервер загрузки ответил %d", resp.StatusCode)
	}
	file, err := os.CreateTemp(dir, "github-*.tmp")
	if err != nil {
		return "", "", 0, err
	}
	tmp := file.Name()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, updateMaxSize+1))
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return "", "", 0, err
	}
	if size == 0 || size > updateMaxSize {
		os.Remove(tmp)
		return "", "", 0, fmt.Errorf("размер пакета должен быть от 1 байта до 100 МиБ")
	}
	return tmp, hex.EncodeToString(hash.Sum(nil)), size, nil
}

func (a *App) githubUpdateStatus(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1"
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	rel, err := latestGitHubRelease(ctx, force)
	if err != nil {
		writeError(w, 502, "не удалось проверить обновления на GitHub: "+err.Error())
		return
	}
	latest, _ := releaseVersion(rel)
	assetName := githubAssetName(latest)
	asset, found := findGitHubAsset(rel, assetName)
	resp := map[string]interface{}{
		"currentVersion":  version,
		"latestVersion":   latest,
		"updateAvailable": compareVersions(latest, version) > 0,
		"assetName":       assetName,
		"assetAvailable":  found,
		"releaseUrl":      rel.HTMLURL,
		"publishedAt":     rel.PublishedAt,
	}
	if found {
		resp["assetSize"] = asset.Size
	}
	writeJSON(w, 200, resp)
}

func (a *App) downloadGitHubUpdate(w http.ResponseWriter, r *http.Request) {
	a.downloadGitHubUpdateIn(w, r, updateDirDefault(), configDirDefault())
}

func (a *App) downloadGitHubUpdateIn(w http.ResponseWriter, r *http.Request, dir, allowedDir string) {
	if filepath.Clean(a.store.dir) != filepath.Clean(allowedDir) {
		writeError(w, 400, "обновление доступно только для стандартной установки Entware")
		return
	}
	lock, err := updateLock(dir)
	if err != nil {
		writeError(w, 409, err.Error())
		return
	}
	defer lock.Close()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	rel, err := latestGitHubRelease(ctx, true)
	if err != nil {
		writeError(w, 502, "не удалось получить сведения о релизе на GitHub: "+err.Error())
		return
	}
	latest, _ := releaseVersion(rel)
	assetName := githubAssetName(latest)
	asset, found := findGitHubAsset(rel, assetName)
	if !found {
		writeError(w, 502, "в последнем релизе нет пакета для этой платформы")
		return
	}
	if asset.Size > updateMaxSize {
		writeError(w, 413, "пакет из релиза больше 100 МиБ")
		return
	}
	expectedSum, err := fetchGitHubSums(ctx, rel, assetName)
	if err != nil {
		writeError(w, 502, "не удалось проверить контрольную сумму пакета: "+err.Error())
		return
	}
	tmp, digest, size, err := downloadGitHubPackage(ctx, asset.BrowserDownloadURL, dir)
	if err != nil {
		writeError(w, 502, "не удалось скачать пакет с GitHub: "+err.Error())
		return
	}
	defer os.Remove(tmp)
	if digest != expectedSum {
		writeError(w, 502, "контрольная сумма скачанного пакета не совпала с SHA256SUMS.txt; установка отменена")
		return
	}
	var info updateInfo
	if isUbuntu() {
		info, err = inspectDEB(tmp)
	} else {
		info, err = inspectIPK(tmp)
	}
	if err != nil {
		writeError(w, 400, "неподходящий пакет: "+err.Error())
		return
	}
	if info.Version != latest {
		writeError(w, 400, "версия пакета не совпадает с версией релиза на GitHub")
		return
	}
	info.Size = size
	info.SHA256 = digest
	if err := savePendingPackage(dir, tmp, info); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, info)
}
