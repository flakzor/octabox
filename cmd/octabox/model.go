package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type VLESSOptions struct {
	Server      string            `json:"server"`
	Port        int               `json:"port"`
	UUID        string            `json:"uuid"`
	Flow        string            `json:"flow,omitempty"`
	Security    string            `json:"security"` // none, tls, reality
	SNI         string            `json:"sni,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	PublicKey   string            `json:"publicKey,omitempty"`
	ShortID     string            `json:"shortId,omitempty"`
	ALPN        string            `json:"alpn,omitempty"`
	Insecure    bool              `json:"insecure,omitempty"`
	Network     string            `json:"network"` // tcp, ws, grpc, http, xhttp
	Host        string            `json:"host,omitempty"`
	Path        string            `json:"path,omitempty"`
	ServiceName string            `json:"serviceName,omitempty"`
	Mode        string            `json:"mode,omitempty"`
	Extra       map[string]string `json:"extra,omitempty"`
}

type VMessOptions struct {
	Server      string `json:"server"`
	Port        int    `json:"port"`
	UUID        string `json:"uuid"`
	AlterID     int    `json:"alterId"`
	Cipher      string `json:"cipher"`
	Security    string `json:"security"`
	SNI         string `json:"sni,omitempty"`
	ALPN        string `json:"alpn,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Insecure    bool   `json:"insecure,omitempty"`
	Network     string `json:"network"`
	Host        string `json:"host,omitempty"`
	Path        string `json:"path,omitempty"`
	ServiceName string `json:"serviceName,omitempty"`
}

type TrojanOptions struct {
	Server      string            `json:"server"`
	Port        int               `json:"port"`
	Password    string            `json:"password"`
	Security    string            `json:"security"`
	SNI         string            `json:"sni,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	PublicKey   string            `json:"publicKey,omitempty"`
	ShortID     string            `json:"shortId,omitempty"`
	ALPN        string            `json:"alpn,omitempty"`
	Insecure    bool              `json:"insecure,omitempty"`
	Network     string            `json:"network"`
	Host        string            `json:"host,omitempty"`
	Path        string            `json:"path,omitempty"`
	ServiceName string            `json:"serviceName,omitempty"`
	Mode        string            `json:"mode,omitempty"`
	Extra       map[string]string `json:"extra,omitempty"`
}
type AnyTLSOptions struct {
	Server                   string            `json:"server"`
	Port                     int               `json:"port"`
	Password                 string            `json:"password"`
	SNI                      string            `json:"sni,omitempty"`
	Fingerprint              string            `json:"fingerprint,omitempty"`
	ALPN                     string            `json:"alpn,omitempty"`
	Insecure                 bool              `json:"insecure,omitempty"`
	IdleSessionCheckInterval string            `json:"idleSessionCheckInterval,omitempty"`
	IdleSessionTimeout       string            `json:"idleSessionTimeout,omitempty"`
	MinIdleSession           int               `json:"minIdleSession,omitempty"`
	ClientMetadata           string            `json:"clientMetadata,omitempty"`
	Extra                    map[string]string `json:"extra,omitempty"`
}

type TUICOptions struct {
	Server            string `json:"server"`
	Port              int    `json:"port"`
	UUID              string `json:"uuid"`
	Password          string `json:"password"`
	SNI               string `json:"sni,omitempty"`
	ALPN              string `json:"alpn,omitempty"`
	Insecure          bool   `json:"insecure,omitempty"`
	CongestionControl string `json:"congestionControl,omitempty"`
	UDPRelayMode      string `json:"udpRelayMode,omitempty"`
	ZeroRTTHandshake  bool   `json:"zeroRttHandshake,omitempty"`
	Heartbeat         string `json:"heartbeat,omitempty"`
	IdleTimeout       string `json:"idleTimeout,omitempty"`
}

type Hysteria2Options struct {
	Server             string `json:"server"`
	Port               int    `json:"port"`
	Ports              string `json:"ports,omitempty"` // port hopping ranges
	Password           string `json:"password"`
	SNI                string `json:"sni,omitempty"`
	Insecure           bool   `json:"insecure,omitempty"`
	Obfs               string `json:"obfs,omitempty"`
	ObfsPass           string `json:"obfsPassword,omitempty"`
	UpMbps             int    `json:"upMbps,omitempty"`
	DownMbps           int    `json:"downMbps,omitempty"`
	ALPN               string `json:"alpn,omitempty"`
	HopInterval        string `json:"hopInterval,omitempty"`
	HopIntervalMax     string `json:"hopIntervalMax,omitempty"`
	IdleTimeout        string `json:"idleTimeout,omitempty"`
	KeepAlivePeriod    string `json:"keepAlivePeriod,omitempty"`
	BBRProfile         string `json:"bbrProfile,omitempty"`
	Fingerprint        string `json:"fingerprint,omitempty"` // retained from URI; not applied to Hysteria2 QUIC
	GeckoMinPacketSize int    `json:"geckoMinPacketSize,omitempty"`
	GeckoMaxPacketSize int    `json:"geckoMaxPacketSize,omitempty"`
}

type MieruBinding struct {
	Port     string `json:"port"`
	Protocol string `json:"protocol"`
}

type MieruOptions struct {
	Server         string         `json:"server"`
	Username       string         `json:"username"`
	Password       string         `json:"password"`
	Profile        string         `json:"profile,omitempty"`
	Bindings       []MieruBinding `json:"bindings"`
	ActiveBinding  int            `json:"activeBinding"`
	UseAllBindings bool           `json:"useAllBindings,omitempty"`
	MTU            int            `json:"mtu,omitempty"`
	Multiplexing   string         `json:"multiplexing,omitempty"`
	HandshakeMode  string         `json:"handshakeMode,omitempty"`
	TrafficPattern string         `json:"trafficPattern,omitempty"`
}

type NaiveOptions struct {
	Server                string            `json:"server"`
	Port                  int               `json:"port"`
	Username              string            `json:"username"`
	Password              string            `json:"password"`
	QUIC                  bool              `json:"quic"`
	UDPOverTCP            bool              `json:"udpOverTcp,omitempty"`
	SNI                   string            `json:"sni,omitempty"`
	Insecure              bool              `json:"insecure,omitempty"`
	Certificate           string            `json:"certificate,omitempty"`
	CertificatePath       string            `json:"certificatePath,omitempty"`
	ExtraHeaders          map[string]string `json:"extraHeaders,omitempty"`
	InsecureConcurrency   int               `json:"insecureConcurrency,omitempty"`
	QUICCongestionControl string            `json:"quicCongestionControl,omitempty"`
	Extra                 map[string]string `json:"extra,omitempty"`
}

type TrustTunnelOptions struct {
	Server                  string            `json:"server"`
	Port                    int               `json:"port"`
	Username                string            `json:"username"`
	Password                string            `json:"password"`
	SNI                     string            `json:"sni,omitempty"`
	QUIC                    bool              `json:"quic"`
	Insecure                bool              `json:"insecure,omitempty"`
	Certificate             string            `json:"certificate,omitempty"`
	Addresses               []string          `json:"addresses,omitempty"`
	DNSUpstreams            []string          `json:"dnsUpstreams,omitempty"`
	AntiDPI                 bool              `json:"antiDpi,omitempty"`
	HealthCheck             *bool             `json:"healthCheck,omitempty"`
	CongestionController    string            `json:"congestionController,omitempty"`
	CWND                    int               `json:"cwnd,omitempty"`
	DisablePathMTUDiscovery bool              `json:"disablePathMtuDiscovery,omitempty"`
	MultiplexEnabled        bool              `json:"multiplexEnabled,omitempty"`
	MultiplexMaxConnections int               `json:"multiplexMaxConnections,omitempty"`
	MultiplexMinStreams     int               `json:"multiplexMinStreams,omitempty"`
	MultiplexMaxStreams     int               `json:"multiplexMaxStreams,omitempty"`
	HasIPv6                 bool              `json:"hasIPv6"`
	ClientRandom            string            `json:"clientRandom,omitempty"`
	TLSProfile              string            `json:"tlsProfile,omitempty"`
	ClientRandomKey         string            `json:"clientRandomKey,omitempty"`
	SubscriptionURL         string            `json:"subscriptionUrl,omitempty"`
	ExtraTags               map[string]string `json:"extraTags,omitempty"`
	IgnoredFields           []string          `json:"ignoredFields,omitempty"`
}

type Profile struct {
	SubscriptionID         string              `json:"subscriptionId,omitempty"`
	SubscriptionName       string              `json:"subscriptionName,omitempty"`
	SubscriptionSourceHash string              `json:"subscriptionSourceHash,omitempty"`
	SubscriptionMissing    bool                `json:"subscriptionMissing,omitempty"`
	ID                     string              `json:"id"`
	Warnings               []string            `json:"warnings,omitempty"`
	Name                   string              `json:"name"`
	Type                   string              `json:"type"` // vless, hysteria2, mieru, naive, trusttunnel
	Enabled                bool                `json:"enabled"`
	Link                   string              `json:"link"`
	CreatedAt              time.Time           `json:"createdAt"`
	UpdatedAt              time.Time           `json:"updatedAt"`
	Trojan                 *TrojanOptions      `json:"trojan,omitempty"`
	AnyTLS                 *AnyTLSOptions      `json:"anytls,omitempty"`
	VMess                  *VMessOptions       `json:"vmess,omitempty"`
	VLESS                  *VLESSOptions       `json:"vless,omitempty"`
	TUIC                   *TUICOptions        `json:"tuic,omitempty"`
	Hysteria2              *Hysteria2Options   `json:"hysteria2,omitempty"`
	Mieru                  *MieruOptions       `json:"mieru,omitempty"`
	Naive                  *NaiveOptions       `json:"naive,omitempty"`
	TrustTunnel            *TrustTunnelOptions `json:"trusttunnel,omitempty"`
}

type InboundSettings struct {
	Enabled bool   `json:"enabled"`
	Listen  string `json:"listen"`
	Port    int    `json:"port"`
	Target  string `json:"target"` // profile id, direct, block
}

type TunSettings struct {
	Enabled       bool   `json:"enabled"`
	InterfaceName string `json:"interfaceName"`
	Address       string `json:"address"`
	MTU           int    `json:"mtu"`
	Stack         string `json:"stack"`
	AutoRoute     bool   `json:"autoRoute"`
	AutoRedirect  bool   `json:"autoRedirect"`
	StrictRoute   bool   `json:"strictRoute"`
	Target        string `json:"target"`
}

type ManagedInbound struct {
	MonitorOutbound  bool   `json:"monitorOutbound,omitempty"`
	MonitorInterface string `json:"monitorInterface,omitempty"`
	MonitorAuto      bool   `json:"monitorAuto,omitempty"`
	ID               string `json:"id"`
	Name             string `json:"name"`
	Type             string `json:"type"`
	Sniff            bool   `json:"sniff,omitempty"`
	SniffTimeout     string `json:"sniffTimeout,omitempty"`
	BlockUDP443      bool   `json:"blockUDP443,omitempty"`
	TunFirewall      bool   `json:"tunFirewall,omitempty"`
	Enabled          bool   `json:"enabled"`
	Target           string `json:"target"`
	Listen           string `json:"listen,omitempty"`
	Port             int    `json:"port,omitempty"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	InterfaceName    string `json:"interfaceName,omitempty"`
	Address          string `json:"address,omitempty"`
	MTU              int    `json:"mtu,omitempty"`
	Stack            string `json:"stack,omitempty"`
	AutoRoute        bool   `json:"autoRoute,omitempty"`
	AutoRedirect     bool   `json:"autoRedirect,omitempty"`
	StrictRoute      bool   `json:"strictRoute,omitempty"`
}

func effectiveInbounds(s Settings) []ManagedInbound {
	if s.Inbounds != nil {
		return s.Inbounds
	}
	return []ManagedInbound{
		{ID: "socks-in", Name: "SOCKS5", Type: "socks", Enabled: s.Socks.Enabled, Listen: s.Socks.Listen, Port: s.Socks.Port, Target: s.Socks.Target},
		{ID: "tun-in", Name: "TUN", Type: "tun", Enabled: s.Tun.Enabled, InterfaceName: s.Tun.InterfaceName, Address: s.Tun.Address, MTU: s.Tun.MTU, Stack: s.Tun.Stack, AutoRoute: s.Tun.AutoRoute, AutoRedirect: s.Tun.AutoRoute && s.Tun.AutoRedirect, StrictRoute: s.Tun.StrictRoute, Target: s.Tun.Target},
	}
}

type FallbackGroup struct {
	Type                      string   `json:"type,omitempty"`
	URL                       string   `json:"url,omitempty"`
	Interval                  string   `json:"interval,omitempty"`
	Tolerance                 uint16   `json:"tolerance,omitempty"`
	IdleTimeout               string   `json:"idleTimeout,omitempty"`
	InterruptExistConnections bool     `json:"interruptExistConnections,omitempty"`
	ID                        string   `json:"id"`
	Name                      string   `json:"name"`
	Profiles                  []string `json:"profiles"`
	BlacklistTimeout          string   `json:"blacklistTimeout"`
}

type PanelDisplay struct {
	ClientNetworks    []string       `json:"clientNetworks,omitempty"`
	Clients           []ClientRecord `json:"clients,omitempty"`
	GeoAutoDisabled   bool           `json:"geoAutoDisabled,omitempty"`
	HideConnections   bool           `json:"hideConnections"`
	ProfileOrder      []string       `json:"profileOrder,omitempty"`
	InboundOrder      []string       `json:"inboundOrder,omitempty"`
	RouteOrder        []string       `json:"routeOrder,omitempty"`
	GroupOrder        []string       `json:"groupOrder,omitempty"`
	SubscriptionOrder []string       `json:"subscriptionOrder,omitempty"`
}

type Settings struct {
	PanelDisplay     PanelDisplay     `json:"panelDisplay"`
	Subscriptions    []Subscription   `json:"subscriptions,omitempty"`
	Groups           []FallbackGroup  `json:"groups,omitempty"`
	Inbounds         []ManagedInbound `json:"inbounds"`
	WebListen        string           `json:"webListen"`
	WebAllowedHosts  []string         `json:"webAllowedHosts,omitempty"`
	WebAllowedSubnets []string        `json:"webAllowedSubnets,omitempty"`
	WebToken         string           `json:"webToken,omitempty"`
	AutoStart        bool             `json:"autoStart"`
	LogLevel         string           `json:"logLevel"`
	UIFont           string           `json:"uiFont,omitempty"`
	LogMaxSizeMB     int              `json:"logMaxSizeMB"`
	LogMaxFiles      int              `json:"logMaxFiles"`
	Socks            InboundSettings  `json:"socks"`
	Tun              TunSettings      `json:"tun"`
	TestURL          string           `json:"testUrl"`
	TestURL2         string           `json:"testUrl2"`
	CertificateStore string           `json:"certificateStore,omitempty"`
	Certificate      string           `json:"certificate,omitempty"`
	CertificatePath  string           `json:"certificatePath,omitempty"`
	CorePath         string           `json:"corePath"`
	ConfigDir        string           `json:"configDir"`
	LogFile          string           `json:"logFile"`
	ClashAPIListen   string           `json:"clashApiListen,omitempty"`
	ClashAPISecret   string           `json:"clashApiSecret,omitempty"`
	CorePidFile      string           `json:"corePidFile,omitempty"`
}

type Store struct {
	mu       sync.RWMutex
	dir      string
	Settings Settings  `json:"settings"`
	Profiles []Profile `json:"profiles"`
}

const defaultTestURL = "https://gstatic.com/generate_204"
const defaultSecondTestURL = "https://cp.cloudflare.com/generate_204"
const legacyGoogleURL326 = "https://www.gstatic.com/generate_204"

func normalizeUIFont(raw string) (string, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "":
		return "pt-sans", true
	case "system":
		return "system", true
	case "golos", "inter", "rubik", "roboto",
		"overpass", "onest", "ibm-plex-sans", "manrope",
		"nunito-sans", "fira-sans", "ubuntu", "pt-sans":
		return v, true
	default:
		return "", false
	}
}

// Select a second provider rather than another hostname on the same service.
func defaultSecondURL(first string) string {
	u, err := url.Parse(strings.TrimSpace(first))
	if err == nil {
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if host == "cloudflare.com" || strings.HasSuffix(host, ".cloudflare.com") {
			return defaultTestURL
		}
	}
	return defaultSecondTestURL
}

// 3.2.6 used an exact URL comparison; keep this for durable TUN journal compatibility.
func legacySecondURL326(first string) string {
	if strings.EqualFold(strings.TrimSpace(first), legacyGoogleURL326) {
		return defaultSecondTestURL
	}
	return legacyGoogleURL326
}

func DefaultSettings() Settings {
	s := Settings{
		WebListen:    "0.0.0.0:9090",
		AutoStart:    false,
		LogLevel:     "info",
		LogMaxSizeMB: 5,
		LogMaxFiles:  2,
		Socks: InboundSettings{
			Enabled: true,
			Listen:  "127.0.0.1",
			Port:    1080,
			Target:  "direct",
		},
		Tun: TunSettings{
			Enabled:       true,
			InterfaceName: "tun0",
			Address:       "172.31.250.1/30",
			MTU:           1500,
			Stack:         "gvisor",
			AutoRoute:     false,
			AutoRedirect:  false,
			StrictRoute:   false,
			Target:        "direct",
		},
		TestURL:          defaultTestURL,
		TestURL2:         defaultSecondTestURL,
		CertificateStore: "mozilla",
		CorePath:         corePathDefault(),
		ConfigDir:        configDirDefault(),
		LogFile:          logPathDefault(),
		CorePidFile:      pidPathDefault(),
	}
	if isUbuntu() {
		s.AutoStart = true
		s.Inbounds = []ManagedInbound{{ID: "socks-in", Name: "SOCKS5", Type: "socks", Enabled: true, Listen: "127.0.0.1", Port: 1080, Target: "direct"}}
		s.Tun.Enabled = false
	}
	return s
}

func NewStore(dir string) *Store {
	return &Store{dir: dir, Settings: DefaultSettings(), Profiles: []Profile{}}
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func migrateBundledCorePath(settings *Settings, bundledAvailable bool) {
	if !bundledAvailable {
		return
	}
	switch settings.CorePath {
	case "/opt/sbin/sing-box-extended",
		"/opt/libexec/sbx-keenetic/sing-box-extended",
		"/usr/libexec/sbx-panel/sing-box-extended":
		settings.CorePath = corePathDefault()
	}
}

func migrateLegacyDefaultPaths(settings *Settings) {
	switch settings.ConfigDir {
	case "/opt/etc/sbx-keenetic", "/etc/sbx-panel":
		settings.ConfigDir = configDirDefault()
	}
	switch settings.LogFile {
	case "/opt/var/log/sbx-keenetic.log", "/var/log/sbx-panel/sbx-panel.log":
		settings.LogFile = logPathDefault()
	}
	switch settings.CorePidFile {
	case "/opt/var/run/sbx-keenetic-core.pid", "/run/sbx-panel/core.pid":
		settings.CorePidFile = pidPathDefault()
	}
}

func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := secureConfigPermissions(s.dir); err != nil {
		return err
	}
	pairLock, err := lockPairTransaction(s.dir)
	if err != nil {
		return err
	}
	defer pairLock.Close()
	if err := recoverPairJournal(s.dir); err != nil {
		return fmt.Errorf("восстановление после прерванной записи: %w", err)
	}
	settingsPath := filepath.Join(s.dir, "settings.json")
	if data, err := os.ReadFile(settingsPath); err == nil {
		def := DefaultSettings()
		if err := json.Unmarshal(data, &def); err != nil {
			return fmt.Errorf("settings.json: %w", err)
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("settings.json: %w", err)
		}
		if _, found := raw["testUrl2"]; !found {
			def.TestURL2 = defaultSecondURL(def.TestURL)
		}
		s.Settings = def
	} else if !os.IsNotExist(err) {
		return err
	}
	// Migrate only former bundled defaults, never arbitrary custom paths.
	_, coreErr := os.Stat(corePathDefault())
	migrateBundledCorePath(&s.Settings, coreErr == nil)
	migrateLegacyDefaultPaths(&s.Settings)
	profilesPath := filepath.Join(s.dir, "profiles.json")
	if data, err := os.ReadFile(profilesPath); err == nil {
		var profiles []Profile
		if err := json.Unmarshal(data, &profiles); err != nil {
			return fmt.Errorf("profiles.json: %w", err)
		}
		if profiles == nil {
			profiles = []Profile{}
		}
		s.Profiles = profiles
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func atomicWrite(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close(); _ = os.Remove(tmp) }()
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	// Best effort: persist the rename itself so a power loss cannot silently
	// resurrect the previous file. A sync failure here must not fail a save
	// that has already been renamed into place.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func (s *Store) SaveSettings() error {
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Settings, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.dir, "settings.json"), append(data, '\n'), 0o600)
}

func (s *Store) SaveProfiles() error {
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Profiles, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.dir, "profiles.json"), append(data, '\n'), 0o600)
}

// cloneJSON detaches maps, slices and nested protocol structs from shared state.
func cloneJSON[T any](v T) T {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err = json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}
// webSurface returns the listen address and configured Host allowlist
// without cloning every profile (called on each HTTP request).
func (s *Store) webSurface() (string, []string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Settings.WebListen, append([]string(nil), s.Settings.WebAllowedHosts...)
}

// webAllowedSubnets returns the parsed CIDRs whose sources may reach the
// panel in addition to the LAN-interface/private rules. Invalid entries
// are rejected on settings save; here they are skipped defensively.
func (s *Store) webAllowedSubnets() []*net.IPNet {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []*net.IPNet
	for _, raw := range s.Settings.WebAllowedSubnets {
		if _, n, err := net.ParseCIDR(strings.TrimSpace(raw)); err == nil {
			out = append(out, n)
		}
	}
	return out
}
func (s *Store) Snapshot() (Settings, []Profile) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneJSON(s.Settings), cloneJSON(s.Profiles)
}

// settingsSnapshot clones only Settings. Profiles are usually the expensive
// part, and several polled handlers discard them anyway.
func (s *Store) settingsSnapshot() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneJSON(s.Settings)
}

// profilesSnapshot clones only Profiles.
func (s *Store) profilesSnapshot() []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneJSON(s.Profiles)
}
func (s *Store) UpdateSettings(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	next := cloneJSON(s.Settings)
	fn(&next)
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(s.dir, "settings.json"), append(data, '\n'), 0600); err != nil {
		return err
	}
	s.Settings = next
	return nil
}
func (s *Store) UpsertProfile(p *Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	next := cloneJSON(s.Profiles)
	candidate := cloneJSON(*p)
	now := time.Now()
	candidate.UpdatedAt = now
	if candidate.ID == "" {
		candidate.ID = newID()
		candidate.CreatedAt = now
		if candidate.Name == "" {
			candidate.Name = candidate.Type
		}
		next = append(next, candidate)
	} else {
		found := false
		for i := range next {
			if next[i].ID == candidate.ID {
				if candidate.CreatedAt.IsZero() {
					candidate.CreatedAt = next[i].CreatedAt
				}
				next[i] = candidate
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("profile not found")
		}
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(s.dir, "profiles.json"), append(data, '\n'), 0600); err != nil {
		return err
	}
	s.Profiles = next
	*p = cloneJSON(candidate)
	return nil
}
func (s *Store) DeleteProfile(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := pendingPairJournal(s.dir); err != nil {
		return err
	}
	for _, g := range s.Settings.Groups {
		for _, member := range g.Profiles {
			if member == id {
				return fmt.Errorf("профиль используется группой %q; сначала удалите его из группы", g.Name)
			}
		}
	}
	for _, in := range effectiveInbounds(s.Settings) {
		if in.Target == id {
			return fmt.Errorf("профиль используется входом %q; сначала измените привязку", in.Name)
		}
	}
	next := cloneJSON(s.Profiles)
	for i := range next {
		if next[i].ID == id {
			next = append(next[:i], next[i+1:]...)
			data, err := json.MarshalIndent(next, "", "  ")
			if err != nil {
				return err
			}
			if err = atomicWrite(filepath.Join(s.dir, "profiles.json"), append(data, '\n'), 0600); err != nil {
				return err
			}
			s.Profiles = next
			return nil
		}
	}
	return fmt.Errorf("profile not found")
}
func (s *Store) GetProfile(id string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Profiles {
		if p.ID == id {
			return cloneJSON(p), true
		}
	}
	return Profile{}, false
}
