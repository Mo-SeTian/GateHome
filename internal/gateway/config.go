package gateway

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Access struct {
	Mode          string   `json:"mode"`
	CIDRs         []string `json:"cidrs"`
	Subscriptions []string `json:"subscriptions"`
}

type RouteAuthConfig struct {
	Enabled       bool   `json:"enabled"`
	Username      string `json:"username"`
	FailureLimit  int    `json:"failure_limit,omitempty"`
	FreezeSeconds int    `json:"freeze_seconds,omitempty"`
}

type Route struct {
	ID                           string          `json:"id,omitempty"`
	GroupID                      string          `json:"group_id"`
	Name                         string          `json:"name"`
	Host                         string          `json:"host"`
	Upstream                     string          `json:"upstream"`
	UpstreamInsecureSkipVerify   bool            `json:"upstream_insecure_skip_verify,omitempty"`
	UpstreamHost                 string          `json:"upstream_host,omitempty"`
	RedirectHTTPS                bool            `json:"redirect_https,omitempty"`
	StreamingMode                bool            `json:"streaming_mode,omitempty"`
	ResponseHeaderTimeoutSeconds int             `json:"response_header_timeout_seconds,omitempty"`
	AllowIframe                  bool            `json:"allow_iframe,omitempty"`
	WOLMAC                       string          `json:"wol_mac,omitempty"`
	WOLBroadcast                 string          `json:"wol_broadcast,omitempty"`
	Image                        string          `json:"image,omitempty"`
	Enabled                      bool            `json:"enabled"`
	TLS                          bool            `json:"tls"`
	FirewallID                   string          `json:"firewall_id"`
	Auth                         RouteAuthConfig `json:"auth"`
	Maintenance                  bool            `json:"maintenance,omitempty"`
	MaintenanceMessage           string          `json:"maintenance_message,omitempty"`
	Access                       *Access         `json:"access,omitempty"` // Original on-disk access policy, migrated on load.
}

type FirewallGroup struct {
	Name          string   `json:"name"`
	Match         string   `json:"match"`
	Action        string   `json:"action"`
	CIDRs         []string `json:"cidrs"`
	Subscriptions []string `json:"subscriptions"`
}

type Firewall struct {
	Protection    Protection      `json:"protection"`
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	DefaultAction string          `json:"default_action"`
	Groups        []FirewallGroup `json:"groups"`
}

type ProxyGroup struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	HTTPPort     int    `json:"http_port"`
	HTTPSPort    int    `json:"https_port"`
	DomainSuffix string `json:"domain_suffix,omitempty"`
	DDNSGroupID  string `json:"ddns_group_id,omitempty"`
}

type Subscription struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Enabled  bool   `json:"enabled"`
	Interval int    `json:"interval"`
}

type DNSRecord struct {
	Host string `json:"host"`
	Type string `json:"type"`
}

type DDNSConfig struct {
	IPMonitor IPMonitorConfig `json:"ip_monitor"`
	Groups    []DDNSGroup     `json:"groups"`
	Enabled   bool            `json:"enabled,omitempty"` // Legacy fields, migrated on load.
	Interval  int             `json:"interval,omitempty"`
	IPv4URL   string          `json:"ipv4_url,omitempty"`
	IPv6URL   string          `json:"ipv6_url,omitempty"`
	Records   []DNSRecord     `json:"records,omitempty"`
}

type IPMonitorConfig struct {
	GroupID    string `json:"group_id"`
	Interface  string `json:"interface"`
	IPv4Source string `json:"ipv4_source"`
	IPv6Source string `json:"ipv6_source"`
}

type DDNSGroup struct {
	Provider   string   `json:"provider"`
	Zone       string   `json:"zone"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Enabled    bool     `json:"enabled"`
	Interval   int      `json:"interval"`
	Mode       string   `json:"mode"`
	Hosts      []string `json:"hosts"`
	IPv4URL    string   `json:"ipv4_url,omitempty"` // Legacy single endpoints.
	IPv6URL    string   `json:"ipv6_url,omitempty"`
	IPv4URLs   []string `json:"ipv4_urls,omitempty"`
	IPv6URLs   []string `json:"ipv6_urls,omitempty"`
	Interface  string   `json:"interface,omitempty"`
	IPv4Source string   `json:"ipv4_source,omitempty"`
	IPv6Source string   `json:"ipv6_source,omitempty"`
}

func (g DDNSGroup) Records() []DNSRecord {
	records := []DNSRecord{}
	for _, host := range g.Hosts {
		if g.Mode == "ipv4" || g.Mode == "dual" {
			records = append(records, DNSRecord{Host: host, Type: "A"})
		}
		if g.Mode == "ipv6" || g.Mode == "dual" {
			records = append(records, DNSRecord{Host: host, Type: "AAAA"})
		}
	}
	return records
}

type OutboundProxyConfig struct {
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	Username string `json:"username"`
}

type ACMEConfig struct {
	DNSGroups   map[string]string    `json:"dns_groups"`
	Requests    []CertificateRequest `json:"requests"`
	Enabled     bool                 `json:"enabled"`
	Email       string               `json:"email"`
	Staging     bool                 `json:"staging"`
	AcceptTerms bool                 `json:"accept_terms"`
}

type CertificateRequest struct {
	ID       string   `json:"id"`
	Provider string   `json:"provider"`
	Domains  []string `json:"domains"`
	Enabled  bool     `json:"enabled"`
}

func (c Config) CertificateRequest(id string) (CertificateRequest, bool) {
	for _, request := range c.ACME.Requests {
		if request.ID == id {
			return request, true
		}
	}
	return CertificateRequest{}, false
}

type Config struct {
	TrustedProxies []string            `json:"trusted_proxies,omitempty"`
	Forwards       []PortForward       `json:"forwards,omitempty"`
	ServiceHealth  ServiceHealthConfig `json:"service_health"`
	SunPanel       SunPanelConfig      `json:"sunpanel"`
	// Read-only compatibility fields for migrating the original on-disk format.
	HTTPPort      int                 `json:"http_port,omitempty"`
	HTTPSPort     int                 `json:"https_port,omitempty"`
	Groups        []ProxyGroup        `json:"groups"`
	Subscriptions []Subscription      `json:"subscriptions"`
	Firewalls     []Firewall          `json:"firewalls"`
	Zone          string              `json:"zone,omitempty"` // Legacy DNS account zone.
	Routes        []Route             `json:"routes"`
	DDNS          DDNSConfig          `json:"ddns"`
	ACME          ACMEConfig          `json:"acme"`
	OutboundProxy OutboundProxyConfig `json:"outbound_proxy"`
	AdminAccess   AdminAccessConfig   `json:"admin_access"`
	LogRetention  LogRetentionConfig  `json:"log_retention"`
	Dashboard     DashboardConfig     `json:"dashboard"`
	WOLDevices    []WOLDevice         `json:"wol_devices,omitempty"`
}

type WOLDevice struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Icon           string `json:"icon,omitempty"` // server | desktop | nas | vm
	MAC            string `json:"mac"`
	Broadcast      string `json:"broadcast,omitempty"`
	IP             string `json:"ip,omitempty"`
	ProbePort      int    `json:"probe_port,omitempty"`
	RouteID        string `json:"route_id,omitempty"`
	Notes          string `json:"notes,omitempty"`
	LastWokenAt    string `json:"last_woken_at,omitempty"`
	MonitorMode    string `json:"monitor_mode,omitempty"`    // probe | agent
	AgentToken     string `json:"agent_token,omitempty"`     // Bearer token for Windows agent
	ReportInterval int    `json:"report_interval,omitempty"` // Report interval in seconds (10-300, default 30)
	NotifyPower    bool   `json:"notify_power,omitempty"`    // Emit power online/offline notification
}

type State struct {
	AssistantProviders     []assistantEndpoint      `json:"assistant_providers,omitempty"`
	Assistant              assistantEndpoint        `json:"assistant,omitzero"`
	NoticeHistory          alertHistory             `json:"notification_history,omitzero"`
	NoticePolicy           NotificationPolicy       `json:"notice_policy,omitzero"`
	WxPusher               wxPusherState            `json:"alert_wxpusher,omitzero"`
	Alerts                 webhookState             `json:"alert_webhook,omitzero"`
	Passkeys               []adminPasskey           `json:"admin_passkeys,omitempty"`
	PasskeyUserID          []byte                   `json:"admin_passkey_user_id,omitempty"`
	WebDAVBackup           WebDAVBackupState        `json:"webdav_backup,omitempty"`
	MCP                    MCPConfig                `json:"mcp,omitempty"`
	MCPTokenHash           string                   `json:"mcp_token_hash,omitempty"`
	MCPToken               string                   `json:"mcp_token,omitempty"`
	MCPClients             []MCPClient              `json:"mcp_clients,omitempty"`
	AdminUsername          string                   `json:"admin_username"`
	Config                 Config                   `json:"config"`
	PasswordHash           string                   `json:"password_hash"`
	CloudflareToken        string                   `json:"cloudflare_token"`
	Revision               int                      `json:"revision"`
	ProxyPassword          string                   `json:"proxy_password"`
	GitHubToken            string                   `json:"github_token,omitempty"`
	DNSCredentials         map[string]DNSCredential `json:"dns_credentials"`
	CertificateCredentials map[string]DNSCredential `json:"certificate_credentials"`
	RoutePasswordHashes    map[string]string        `json:"route_password_hashes,omitempty"`
	IPBlocks               map[string]IPBlock       `json:"ip_blocks,omitempty"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	paths StoragePaths
	state State
}

func DefaultConfig() Config {
	return Config{SunPanel: SunPanelConfig{Port: 16680}, Groups: []ProxyGroup{{ID: "default", Name: "默认组", Enabled: true, HTTPPort: 18080, HTTPSPort: 18443}}, Subscriptions: []Subscription{}, Firewalls: []Firewall{}, Routes: []Route{},
		DDNS: DDNSConfig{Groups: []DDNSGroup{}}, LogRetention: defaultLogRetention,
		ACME: ACMEConfig{Staging: true, DNSGroups: map[string]string{}, Requests: []CertificateRequest{}}}
}

func OpenStore(dir string) (*Store, error) {
	return OpenStorePaths(legacyStorage(dir))
}

func OpenStorePaths(paths StoragePaths) (*Store, error) {
	dir := paths.Config
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{path: paths.file("state.json"), paths: paths}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.state.Config = DefaultConfig()
		s.state.AdminUsername = defaultAdminUsername
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.state); err != nil {
		return nil, errors.New("配置文件无法解析")
	}
	migrated := migrateState(&s.state)
	if err := ValidateAdminUsername(s.state.AdminUsername); err != nil {
		return nil, err
	}
	if err := Validate(s.state.Config); err != nil {
		return nil, err
	}
	if err := validateCredentials(s.state); err != nil {
		return nil, err
	}
	if migrated {
		s.state.Revision++
		if err := writeJSON(s.path, s.state); err != nil {
			return nil, errors.New("旧配置迁移保存失败")
		}
	}
	return s, nil
}

func containsCredentialNewline(value string) bool { return strings.ContainsAny(value, "\r\n") }

func migrateState(s *State) bool {
	changed := migrateConfig(&s.Config)
	if s.AdminUsername == "" {
		s.AdminUsername = defaultAdminUsername
		changed = true
	}
	if s.DNSCredentials == nil {
		s.DNSCredentials = map[string]DNSCredential{}
		changed = true
	}
	if s.Config.ACME.DNSGroups == nil {
		s.Config.ACME.DNSGroups = map[string]string{}
		changed = true
	}
	oldZone := s.Config.Zone
	legacyGroupID := ""
	for i := range s.Config.DDNS.Groups {
		g := &s.Config.DDNS.Groups[i]
		if g.Provider == "" {
			g.Provider = "cloudflare"
			g.Zone = oldZone
			if legacyGroupID == "" {
				legacyGroupID = g.ID
			}
			if s.CloudflareToken != "" {
				s.DNSCredentials[g.ID] = DNSCredential{Token: s.CloudflareToken}
			}
			changed = true
		}
	}
	if oldZone != "" {
		found := false
		for _, g := range s.Config.DDNS.Groups {
			if g.Zone == oldZone {
				found = true
			}
		}
		if !found && (s.CloudflareToken != "" || s.Config.ACME.Enabled) {
			id := "migrated-account"
			for {
				if _, exists := s.Config.DNSGroup(id); !exists {
					break
				}
				id += "-old"
			}
			s.Config.DDNS.Groups = append(s.Config.DDNS.Groups, DDNSGroup{ID: id, Name: "原 DNS 账户", Provider: "cloudflare", Zone: oldZone, Mode: "dual", Hosts: []string{oldZone}, Interval: 300, IPv4URL: "https://api4.ipify.org", IPv6URL: "https://api6.ipify.org"})
			legacyGroupID = id
			if s.CloudflareToken != "" {
				s.DNSCredentials[id] = DNSCredential{Token: s.CloudflareToken}
			}
		}
		// Existing certificates used the global account, including when several groups shared it.
		if legacyGroupID != "" {
			for _, r := range s.Config.Routes {
				if r.TLS && inZone(r.Host, oldZone) && s.Config.ACME.DNSGroups[r.Host] == "" {
					s.Config.ACME.DNSGroups[r.Host] = legacyGroupID
				}
			}
		}
		s.Config.Zone = ""
		s.CloudflareToken = ""
		changed = true
	}
	if s.CertificateCredentials == nil {
		s.CertificateCredentials = map[string]DNSCredential{}
		changed = true
	}
	if s.Config.ACME.Requests == nil {
		s.Config.ACME.Requests = []CertificateRequest{}
		hosts := map[string]bool{}
		for _, route := range s.Config.Routes {
			if route.TLS {
				hosts[route.Host] = hosts[route.Host] || s.Config.RouteActive(route)
			}
		}
		names := make([]string, 0, len(hosts))
		for host := range hosts {
			names = append(names, host)
		}
		sort.Strings(names)
		for i, host := range names {
			request := CertificateRequest{ID: fmt.Sprintf("migrated-certificate-%d", i), Provider: "cloudflare", Domains: []string{host}, Enabled: hosts[host]}
			if group, err := s.Config.CertificateDNSGroup(host); err == nil {
				request.Provider = group.Provider
				s.CertificateCredentials[request.ID] = s.DNSCredentials[group.ID]
			}
			s.Config.ACME.Requests = append(s.Config.ACME.Requests, request)
		}
		changed = true
	}
	return changed
}

func migrateConfig(c *Config) bool {
	migrated := false
	if c.SunPanel == (SunPanelConfig{}) {
		c.SunPanel = SunPanelConfig{Port: 16680}
		migrated = true
	}
	if c.LogRetention == (LogRetentionConfig{}) {
		c.LogRetention = defaultLogRetention
		migrated = true
	}
	if c.DDNS.Groups == nil {
		old := c.DDNS
		c.DDNS = DDNSConfig{Groups: []DDNSGroup{}, IPMonitor: old.IPMonitor}
		families := map[string]string{}
		order := []string{}
		for _, r := range old.Records {
			if _, ok := families[r.Host]; !ok {
				order = append(order, r.Host)
			}
			mode := "ipv4"
			if r.Type == "AAAA" {
				mode = "ipv6"
			} else if r.Type != "A" {
				c.DDNS = old
				return false
			}
			if previous, ok := families[r.Host]; ok && previous != mode {
				mode = "dual"
			}
			families[r.Host] = mode
		}
		for _, mode := range []string{"ipv4", "ipv6", "dual"} {
			g := DDNSGroup{ID: "migrated-" + mode, Name: "原 DDNS · " + mode, Enabled: old.Enabled, Interval: old.Interval, Mode: mode, Hosts: []string{}, IPv4URL: old.IPv4URL, IPv6URL: old.IPv6URL}
			if g.Interval == 0 {
				g.Interval = 300
			}
			if g.IPv4URL == "" {
				g.IPv4URL = "https://api4.ipify.org"
			}
			if g.IPv6URL == "" {
				g.IPv6URL = "https://api6.ipify.org"
			}
			for _, host := range order {
				if families[host] == mode {
					g.Hosts = append(g.Hosts, host)
				}
			}
			if len(g.Hosts) > 0 {
				c.DDNS.Groups = append(c.DDNS.Groups, g)
			}
		}
		migrated = true
	}
	if c.Groups == nil {
		httpPort, httpsPort := c.HTTPPort, c.HTTPSPort
		if httpPort == 0 {
			httpPort = 18080
		}
		if httpsPort == 0 {
			httpsPort = 18443
		}
		c.Groups = []ProxyGroup{{ID: "default", Name: "默认组", Enabled: true, HTTPPort: httpPort, HTTPSPort: httpsPort}}
		for i := range c.Routes {
			c.Routes[i].GroupID = "default"
		}
		c.HTTPPort, c.HTTPSPort = 0, 0
		migrated = true
	}
	if c.Subscriptions == nil {
		c.Subscriptions = []Subscription{}
		migrated = true
	}
	if c.Firewalls == nil {
		c.Firewalls = []Firewall{}
		migrated = true
	}
	for i := range c.Routes {
		r := &c.Routes[i]
		if r.ID == "" {
			r.ID = "route-" + rand.Text()
			migrated = true
		}
		if r.Access == nil || r.FirewallID != "" {
			continue
		}
		a := r.Access
		if validateAccess(*a) != nil {
			continue // Validation rejects an invalid legacy policy instead of weakening it.
		}
		if a.Mode != "public" {
			id := fmt.Sprintf("migrated-%d", i+1)
			for {
				if _, exists := c.Firewall(id); !exists {
					break
				}
				id += "-old"
			}
			f := Firewall{ID: id, Name: r.Name, DefaultAction: "allow", Groups: []FirewallGroup{}}
			if f.Name == "" {
				f.Name = fmt.Sprintf("迁移防火墙 %d", i+1)
			}
			if a.Mode == "allow" {
				f.DefaultAction = "deny"
			}
			if len(a.CIDRs)+len(a.Subscriptions) > 0 {
				f.Groups = append(f.Groups, FirewallGroup{Name: "原 IP 列表", Match: "include", Action: a.Mode, CIDRs: a.CIDRs, Subscriptions: a.Subscriptions})
			}
			c.Firewalls = append(c.Firewalls, f)
			r.FirewallID = id
		}
		r.Access = nil
		migrated = true
	}
	return migrated
}

func (c Config) Firewall(id string) (Firewall, bool) {
	for _, f := range c.Firewalls {
		if f.ID == id {
			return f, true
		}
	}
	return Firewall{}, false
}

func (c Config) Group(id string) (ProxyGroup, bool) {
	for _, g := range c.Groups {
		if g.ID == id {
			return g, true
		}
	}
	return ProxyGroup{}, false
}

func (c Config) DDNSEnabled() bool {
	for _, g := range c.DDNS.Groups {
		if g.Enabled {
			return true
		}
	}
	return false
}

func (c Config) RouteActive(r Route) bool {
	g, ok := c.Group(r.GroupID)
	return ok && g.Enabled && r.Enabled
}

func (c Config) TLSHosts() []string {
	seen := map[string]bool{}
	for _, r := range c.Routes {
		if c.RouteActive(r) && r.TLS {
			seen[r.Host] = true
		}
	}
	hosts := make([]string, 0, len(seen))
	for host := range seen {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	return hosts
}

func listenerSignature(c Config) string {
	parts := []string{}
	for _, f := range c.Forwards {
		if f.Enabled {
			key := fmt.Sprintf("forward:%s:%s:%d:%s:%s", f.ID, f.Protocol, f.ListenPort, f.Upstream, f.FirewallID)
			if f.Protocol != "tcp" {
				key += ":" + forwardUDPTimeout(f).String()
			}
			parts = append(parts, key)
		}
	}
	if c.SunPanel.Enabled {
		parts = append(parts, fmt.Sprintf("sunpanel:%d", c.SunPanel.Port))
	}
	for _, g := range c.Groups {
		if g.Enabled {
			parts = append(parts, fmt.Sprintf("%s:%d:%d", g.ID, g.HTTPPort, g.HTTPSPort))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "/")
}

func validateAdminPort(c Config, port int) error {
	if c.SunPanel.Enabled && c.SunPanel.Port == port {
		return errors.New("Sun-Panel 端口不能与管理端口相同")
	}
	for _, g := range c.Groups {
		if g.HTTPPort == port || g.HTTPSPort == port {
			return errors.New("业务端口不能与管理端口相同")
		}
	}
	for _, f := range c.Forwards {
		if f.Protocol != "udp" && f.ListenPort == port {
			return errors.New("TCP 转发端口不能与管理端口相同")
		}
	}
	return nil
}

func ValidateAdminPort(c Config, port int) error { return validateAdminPort(c, port) }

// Snapshots are immutable after publication; callers must not modify slices.
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

func (s *Store) Update(c Config, token *string, revision int) error {
	return s.UpdateWithProxy(c, token, nil, revision)
}

func (s *Store) UpdateWithProxy(c Config, token, proxyPassword *string, revision int) error {
	return s.UpdateDNS(c, nil, token, proxyPassword, revision)
}

func (s *Store) UpdateDNS(c Config, tokens map[string]*string, legacyToken, proxyPassword *string, revision int) error {
	return s.UpdateCredentials(c, tokens, nil, legacyToken, proxyPassword, revision)
}

func (s *Store) UpdateCredentials(c Config, tokens, certificateTokens map[string]*string, legacyToken, proxyPassword *string, revision int) error {
	return s.UpdateRouteCredentials(c, tokens, certificateTokens, legacyToken, proxyPassword, nil, nil, revision)
}

func (s *Store) UpdateRouteCredentials(c Config, tokens, certificateTokens map[string]*string, legacyToken, proxyPassword *string, routePasswords map[string]*string, githubToken *string, revision int) error {
	return s.UpdateAllCredentials(c, tokens, certificateTokens, nil, nil, legacyToken, proxyPassword, routePasswords, githubToken, revision)
}

func (s *Store) UpdateAllCredentials(c Config, tokens, certificateTokens map[string]*string, dnsPatches, certPatches map[string]*DNSCredentialPatch, legacyToken, proxyPassword *string, routePasswords map[string]*string, githubToken *string, revision int) error {
	c = includeProxyDNSHosts(c)
	if err := Validate(c); err != nil {
		return err
	}
	hashes, err := hashRoutePasswords(c, routePasswords)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if revision != s.state.Revision {
		return errors.New("配置已被修改，请刷新页面后重试")
	}
	next := s.state
	for i := range c.Routes {
		if c.Routes[i].ID != "" {
			continue
		}
		for _, old := range s.state.Config.Routes {
			if routeKey(old) == routeKey(c.Routes[i]) {
				c.Routes[i].ID = old.ID
				break
			}
		}
		if c.Routes[i].ID == "" {
			c.Routes[i].ID = "route-" + rand.Text()
		}
	}
	if err := Validate(c); err != nil {
		return err
	}
	oldImages := make(map[string]string, len(s.state.Config.Routes))
	for _, route := range s.state.Config.Routes {
		oldImages[route.ID] = route.Image
	}
	for _, route := range c.Routes {
		if route.Image != "" && route.Image != oldImages[route.ID] && !routeImageExists(s.paths.Data, route.Image) {
			return errors.New("反代图片不存在或已失效，请重新选择图片")
		}
	}
	next.Config = c
	next.NoticeHistory.Active.pruneRemoved(c)
	next.Alerts.Active.pruneRemoved(c)
	next.WxPusher.Active.pruneRemoved(c)
	next.RoutePasswordHashes = map[string]string{}
	for _, route := range c.Routes {
		key := routeKey(route)
		for _, old := range s.state.Config.Routes {
			if routeKey(old) == key && old.Auth.Username == route.Auth.Username {
				next.RoutePasswordHashes[key] = s.state.RoutePasswordHashes[key]
				break
			}
		}
		if hash, changed := hashes[key]; changed {
			next.RoutePasswordHashes[key] = hash
		}
	}
	if legacyToken != nil {
		next.CloudflareToken = strings.TrimSpace(*legacyToken)
	}
	next.DNSCredentials = map[string]DNSCredential{}
	for _, g := range c.DDNS.Groups {
		old, exists := s.state.Config.DNSGroup(g.ID)
		if exists && old.Provider == g.Provider {
			next.DNSCredentials[g.ID] = s.state.DNSCredentials[g.ID]
		}
		if value, ok := tokens[g.ID]; ok && value != nil {
			cred := next.DNSCredentials[g.ID]
			cred.Token = strings.TrimSpace(*value)
			next.DNSCredentials[g.ID] = cred
		}
		if patch, ok := dnsPatches[g.ID]; ok && patch != nil {
			cred := next.DNSCredentials[g.ID]
			if patch.KeyID != nil {
				cred.KeyID = strings.TrimSpace(*patch.KeyID)
			}
			if patch.Token != nil {
				cred.Token = strings.TrimSpace(*patch.Token)
			}
			next.DNSCredentials[g.ID] = cred
		}
	}
	for id := range tokens {
		if _, exists := c.DNSGroup(id); !exists {
			return errors.New("凭据引用了不存在的 DNS 组")
		}
	}
	for id := range dnsPatches {
		if _, exists := c.DNSGroup(id); !exists {
			return errors.New("凭据引用了不存在的 DNS 组")
		}
	}
	next.CertificateCredentials = map[string]DNSCredential{}
	for _, request := range c.ACME.Requests {
		if old, exists := s.state.Config.CertificateRequest(request.ID); exists && old.Provider == request.Provider {
			next.CertificateCredentials[request.ID] = s.state.CertificateCredentials[request.ID]
		}
		if value, ok := certificateTokens[request.ID]; ok && value != nil {
			cred := next.CertificateCredentials[request.ID]
			cred.Token = strings.TrimSpace(*value)
			next.CertificateCredentials[request.ID] = cred
		}
		if patch, ok := certPatches[request.ID]; ok && patch != nil {
			cred := next.CertificateCredentials[request.ID]
			if patch.KeyID != nil {
				cred.KeyID = strings.TrimSpace(*patch.KeyID)
			}
			if patch.Token != nil {
				cred.Token = strings.TrimSpace(*patch.Token)
			}
			next.CertificateCredentials[request.ID] = cred
		}
	}
	for id := range certificateTokens {
		if _, exists := c.CertificateRequest(id); !exists {
			return errors.New("凭据引用了不存在的证书任务")
		}
	}
	for id := range certPatches {
		if _, exists := c.CertificateRequest(id); !exists {
			return errors.New("凭据引用了不存在的证书任务")
		}
	}
	if proxyPassword != nil {
		next.ProxyPassword = *proxyPassword
	}
	if githubToken != nil {
		next.GitHubToken = *githubToken
	}
	if next.Config.OutboundProxy.URL != s.state.Config.OutboundProxy.URL || next.Config.OutboundProxy.Username != s.state.Config.OutboundProxy.Username {
		if proxyPassword == nil {
			next.ProxyPassword = ""
		}
	}
	if err := validateCredentials(next); err != nil {
		return err
	}
	next.Revision++
	if err := writeJSON(s.path, next); err != nil {
		return errors.New("配置写入失败，请检查数据目录权限")
	}
	s.state = next
	return nil
}

func (s *Store) SetPassword(hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.state
	next.PasswordHash = hash
	if next.AdminUsername == "" {
		next.AdminUsername = defaultAdminUsername
	}
	if err := writeJSON(s.path, next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(path, b)
}

func atomicWrite(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

var labelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var idPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)

func validDomain(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") || net.ParseIP(s) != nil {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if !labelPattern.MatchString(label) {
			return false
		}
	}
	return true
}

func inZone(host, zone string) bool { return host == zone || strings.HasSuffix(host, "."+zone) }

func Validate(c Config) error {
	if err := validatePortForwards(c); err != nil {
		return err
	}
	if c.ServiceHealth.Interval != 0 && (c.ServiceHealth.Interval < 30 || c.ServiceHealth.Interval > 86400) {
		return errors.New("健康检查间隔需为 30–86400 秒")
	}
	if c.ServiceHealth.AlertDelaySeconds != 0 && (c.ServiceHealth.AlertDelaySeconds < 30 || c.ServiceHealth.AlertDelaySeconds > 86400) {
		return errors.New("反代故障通知延迟需为 0（默认连续 2 次失败）或 30–86400 秒")
	}
	if err := validateSunPanelListener(c.SunPanel, c.Groups); err != nil {
		return err
	}
	if err := validateDashboard(c.Dashboard); err != nil {
		return err
	}
	if err := validateLogRetention(c.LogRetention); err != nil {
		return err
	}
	if err := validateAdminAccess(c.AdminAccess); err != nil {
		return err
	}
	if _, err := parseTrustedProxies(c.TrustedProxies); err != nil {
		return err
	}
	if c.HTTPPort != 0 || c.HTTPSPort != 0 {
		return errors.New("旧版监听配置已迁移，请刷新后使用反代组配置")
	}
	if c.Firewalls == nil {
		return errors.New("缺少防火墙配置，请刷新页面后重试；无防火墙时使用空列表")
	}
	if len(c.Groups) > 100 || len(c.Subscriptions) > 100 || len(c.Firewalls) > 100 {
		return errors.New("最多支持 100 个反代组、100 个订阅和 100 个防火墙")
	}
	groups, ports := map[string]bool{}, map[int]bool{}
	for _, g := range c.Groups {
		if !idPattern.MatchString(g.ID) || groups[g.ID] || strings.TrimSpace(g.Name) == "" || len(g.Name) > 100 {
			return errors.New("反代组名称或 ID 无效，ID 不能重复")
		}
		groups[g.ID] = true
		if g.DomainSuffix != "" && !validDomain(g.DomainSuffix) {
			return errors.New("反代组域名后缀无效，请填写 example.com")
		}
		if g.DDNSGroupID != "" {
			dns, exists := c.DNSGroup(g.DDNSGroupID)
			if !exists || g.DomainSuffix == "" || !inZone(g.DomainSuffix, dns.Zone) {
				return errors.New("反代组须填写绑定 DDNS 组根域名范围内的后缀；删除 DDNS 组前请先解除绑定")
			}
			for _, route := range c.Routes {
				if route.GroupID == g.ID && !inZone(route.Host, dns.Zone) {
					return errors.New("反代组中有域名不属于绑定 DDNS 组的根域名")
				}
			}
		}
		if g.Enabled && g.HTTPPort == 0 && g.HTTPSPort == 0 {
			return errors.New("启用的反代组至少需要一个监听端口")
		}
		for _, port := range []int{g.HTTPPort, g.HTTPSPort} {
			if port == 0 {
				continue
			}
			if port < 1024 || port > 65535 || ports[port] {
				return errors.New("所有组的监听端口须为不同的 1024–65535 端口；0 表示关闭该协议")
			}
			ports[port] = true
		}
	}
	subscriptions := map[string]Subscription{}
	for _, s := range c.Subscriptions {
		if !idPattern.MatchString(s.ID) || strings.TrimSpace(s.Name) == "" || len(s.Name) > 100 {
			return errors.New("订阅名称或 ID 无效")
		}
		if _, exists := subscriptions[s.ID]; exists {
			return errors.New("订阅 ID 不能重复")
		}
		u, err := url.Parse(s.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(s.URL) > 4096 {
			return errors.New("订阅地址须为 HTTPS 链接，不含账号或片段")
		}
		if s.Interval < 300 || s.Interval > 604800 {
			return errors.New("订阅更新间隔应为 300–604800 秒")
		}
		subscriptions[s.ID] = s
	}
	firewalls := map[string]bool{}
	for _, f := range c.Firewalls {
		if !idPattern.MatchString(f.ID) || firewalls[f.ID] || strings.TrimSpace(f.Name) == "" || len(f.Name) > 100 {
			return errors.New("防火墙名称或 ID 无效，ID 不能重复")
		}
		if err := validateProtection(f.Protection); err != nil {
			return fmt.Errorf("防火墙「%s」：%w", f.Name, err)
		}
		firewalls[f.ID] = true
		if f.DefaultAction != "allow" && f.DefaultAction != "deny" {
			return errors.New("防火墙默认动作须为允许或禁止")
		}
		if len(f.Groups) > 100 {
			return errors.New("每个防火墙最多支持 100 个 IP 规则组")
		}
		for _, group := range f.Groups {
			if strings.TrimSpace(group.Name) == "" || len(group.Name) > 100 || (group.Match != "include" && group.Match != "exclude") || (group.Action != "allow" && group.Action != "deny") {
				return errors.New("防火墙组须有名称，匹配方式为包含或排除，动作为允许或禁止")
			}
			if len(group.CIDRs)+len(group.Subscriptions) == 0 || len(group.CIDRs) > 200 {
				return errors.New("每个防火墙组至少需要一个 IP / CIDR 或订阅，手动条目最多 200 个")
			}
			for _, cidr := range group.CIDRs {
				if _, err := parsePrefix(cidr); err != nil {
					return errors.New("防火墙组的 IP / CIDR 格式错误")
				}
			}
			refs := map[string]bool{}
			for _, id := range group.Subscriptions {
				s, ok := subscriptions[id]
				if !ok || !s.Enabled || refs[id] {
					return errors.New("防火墙组引用的订阅须存在、已启用且不重复；停用或删除前请移除引用")
				}
				refs[id] = true
			}
		}
	}
	if c.Zone != "" && !validDomain(c.Zone) {
		return errors.New("根域名格式错误，请使用小写 ASCII 域名（国际化域名使用 Punycode）")
	}
	if len(c.Routes) > 100 {
		return errors.New("第一版最多支持 100 条代理及 DNS 记录")
	}
	seen := map[string]bool{}
	routeIDs := map[string]bool{}
	for _, r := range c.Routes {
		if r.ID != "" {
			if !idPattern.MatchString(r.ID) || routeIDs[r.ID] {
				return errors.New("反代标识无效或重复")
			}
			routeIDs[r.ID] = true
		}
		key := r.GroupID + "/" + r.Host
		if r.Image != "" && !routeImageID.MatchString(r.Image) && !isLibraryImage(r.Image) {
			return errors.New("反代图片引用无效，请重新选择图片")
		}
		if !groups[r.GroupID] {
			return errors.New("代理规则引用了不存在的反代组")
		}
		if !validDomain(r.Host) || seen[key] {
			return errors.New("代理域名格式错误或在组内重复")
		}
		seen[key] = true
		g, _ := c.Group(r.GroupID)
		if r.TLS && r.Enabled && g.Enabled && g.HTTPSPort == 0 {
			return errors.New("HTTPS 代理规则需要所属组开启 HTTPS 监听端口")
		}
		if !r.TLS && r.Enabled && g.Enabled && g.HTTPPort == 0 {
			return errors.New("HTTP 代理规则需要所属组开启 HTTP 监听端口")
		}
		u, err := url.Parse(r.Upstream)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return errors.New("后端地址应为 http(s)://主机:端口，不包含账号、路径、查询参数或片段")
		}
		if port := u.Port(); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return errors.New("后端端口必须是 1–65535")
			}
		}
		if r.ResponseHeaderTimeoutSeconds != 0 && (r.ResponseHeaderTimeoutSeconds < 5 || r.ResponseHeaderTimeoutSeconds > 3600) {
			return errors.New("响应超时须为 5–3600 秒（或留空使用默认值）")
		}
		if customHost := strings.TrimSpace(r.UpstreamHost); customHost != "" {
			if len(customHost) > 253 || strings.ContainsAny(customHost, "\r\n\t /") {
				return errors.New("自定义上游 Host 请求头格式无效")
			}
		}
		if strings.TrimSpace(r.WOLMAC) != "" {
			hw, err := net.ParseMAC(strings.TrimSpace(r.WOLMAC))
			if err != nil || len(hw) != 6 {
				return errors.New("WOL 网卡 MAC 地址格式无效，示例：AA:BB:CC:DD:EE:FF")
			}
		}
		if strings.TrimSpace(r.WOLBroadcast) != "" {
			if _, err := normalizeWOLBroadcast(r.WOLBroadcast); err != nil {
				return err
			}
		}
		if err := validateRouteAuth(r.Auth); err != nil {
			return err
		}
		if len(r.Name) > 100 {
			return errors.New("服务名称过长")
		}
		if len([]rune(r.MaintenanceMessage)) > 300 || strings.ContainsRune(r.MaintenanceMessage, '\x00') {
			return errors.New("维护提示说明长度不能超过 300 字")
		}
		if r.Access != nil {
			return errors.New("旧版访问策略已迁移，请刷新后选择防火墙")
		}
		if r.FirewallID != "" && !firewalls[r.FirewallID] {
			return errors.New("代理规则引用了不存在的防火墙；删除前请移除代理引用")
		}

	}
	if c.DDNS.Groups == nil || c.DDNS.Enabled || c.DDNS.Interval != 0 || c.DDNS.IPv4URL != "" || c.DDNS.IPv6URL != "" || len(c.DDNS.Records) > 0 {
		return errors.New("DDNS 配置已升级，请刷新后使用任务组")
	}
	if len(c.DDNS.Groups) > 100 {
		return errors.New("最多支持 100 个 DDNS 组")
	}
	seen = map[string]bool{}
	ids := map[string]bool{}
	recordCount := 0
	for _, g := range c.DDNS.Groups {
		if !idPattern.MatchString(g.ID) || ids[g.ID] || strings.TrimSpace(g.Name) == "" || len(g.Name) > 100 {
			return errors.New("DDNS 组名称或 ID 无效，ID 不能重复")
		}
		ids[g.ID] = true
		if !supportedDNSProvider(g.Provider) {
			return errors.New("请选择已支持的 DNS 服务商")
		}
		if !validDomain(g.Zone) {
			return errors.New("请在 DNS 组中填写有效的根域名")
		}
		if g.Interval < 60 || g.Interval > 86400 {
			return errors.New("DDNS 组检查间隔应为 60–86400 秒")
		}
		if g.Mode != "ipv4" && g.Mode != "ipv6" && g.Mode != "dual" {
			return errors.New("DDNS 同步类型须为 IPv4、IPv6 或双栈")
		}
		if err := validateIPSources(g); err != nil {
			return err
		}
		if len(g.Hosts) == 0 || len(g.Hosts) > 100 {
			return errors.New("每个 DDNS 组须填写 1–100 个域名")
		}
		if err := validateIPEndpoints(g); err != nil {
			return err
		}
		for _, r := range g.Records() {
			key := r.Host + "/" + r.Type
			if !validDomain(r.Host) || !inZone(r.Host, g.Zone) || seen[key] {
				return errors.New("DDNS 域名须属于所属组的根域名，同一 A / AAAA 记录不能在组内或跨组重复")
			}
			seen[key] = true
			recordCount++
		}
	}
	if recordCount > 1000 {
		return errors.New("DDNS 最多同步 1000 条 A / AAAA 记录")
	}
	monitor := c.DDNS.IPMonitor
	if monitor.GroupID != "" {
		if _, ok := c.DNSGroup(monitor.GroupID); !ok {
			return errors.New("公网 IP 检测引用了不存在的 DDNS 组，请重新选择检测配置")
		}
	} else if err := validateIPSources(DDNSGroup{Mode: "dual", Interface: monitor.Interface, IPv4Source: monitor.IPv4Source, IPv6Source: monitor.IPv6Source}); err != nil {
		return err
	}

	if err := validateOutboundProxy(c.OutboundProxy); err != nil {
		return err
	}
	if len(c.ACME.Requests) > 100 {
		return errors.New("最多配置 100 个证书任务")
	}
	requestIDs, requestedDomains := map[string]bool{}, map[string]bool{}
	for _, request := range c.ACME.Requests {
		if !idPattern.MatchString(request.ID) || requestIDs[request.ID] || !supportedDNSProvider(request.Provider) {
			return errors.New("证书任务 ID 重复、无效或 DNS 服务商不支持")
		}
		requestIDs[request.ID] = true
		if len(request.Domains) == 0 || len(request.Domains) > 100 {
			return errors.New("每个证书任务须包含 1–100 个域名")
		}
		for _, domain := range request.Domains {
			if !validDomain(strings.TrimPrefix(domain, "*.")) || requestedDomains[domain] {
				return errors.New("证书域名无效或重复；泛域名应填写 *.example.com")
			}
			requestedDomains[domain] = true
		}
	}
	if c.ACME.Enabled {
		a, err := mail.ParseAddress(c.ACME.Email)
		if err != nil || a.Address != c.ACME.Email {
			return errors.New("请填写有效的 ACME 联系邮箱")
		}
		if !c.ACME.AcceptTerms {
			return errors.New("启用证书前需同意 Let's Encrypt 服务条款")
		}
	}
	if len(c.WOLDevices) > 100 {
		return errors.New("最多支持 100 台局域网唤醒设备")
	}
	wolIDs := map[string]bool{}
	for _, d := range c.WOLDevices {
		if !idPattern.MatchString(d.ID) || wolIDs[d.ID] {
			return errors.New("WOL 设备标识无效或重复")
		}
		wolIDs[d.ID] = true
		if strings.TrimSpace(d.Name) == "" || len([]rune(d.Name)) > 100 {
			return errors.New("WOL 设备名称须为 1–100 个字符")
		}
		if _, err := buildWOLMagicPacket(d.MAC); err != nil {
			return err
		}
		if strings.TrimSpace(d.Broadcast) != "" {
			if _, err := normalizeWOLBroadcast(d.Broadcast); err != nil {
				return err
			}
		}
		if strings.TrimSpace(d.IP) != "" {
			if _, err := netip.ParseAddr(strings.TrimSpace(d.IP)); err != nil {
				return errors.New("WOL 设备探测 IP 格式无效")
			}
		}
		if d.ProbePort < 0 || d.ProbePort > 65535 {
			return errors.New("WOL 设备探测端口须在 0–65535 之间")
		}
		if d.MonitorMode != "" && d.MonitorMode != "probe" && d.MonitorMode != "agent" {
			return errors.New("WOL 设备监控模式仅支持 probe 或 agent")
		}
		if d.ReportInterval != 0 && (d.ReportInterval < 10 || d.ReportInterval > 300) {
			return errors.New("Agent 上报周期须在 10–300 秒之间")
		}
		if len([]rune(d.Notes)) > 300 {
			return errors.New("WOL 设备备注长度不能超过 300 字")
		}
	}
	return nil
}

func validateAccess(a Access) error {
	if a.Mode != "public" && a.Mode != "allow" && a.Mode != "deny" {
		return errors.New("无效的访问控制模式")
	}
	if a.Mode == "allow" && len(a.CIDRs) == 0 && len(a.Subscriptions) == 0 {
		return errors.New("白名单不能为空，以免封锁所有访问")
	}
	if len(a.CIDRs) > 200 {
		return errors.New("每条规则最多支持 200 个 IP / CIDR")
	}
	if a.Mode == "public" && len(a.Subscriptions) > 0 {
		return errors.New("订阅仅可用于黑名单或白名单策略")
	}
	for _, v := range a.CIDRs {
		if _, err := parsePrefix(v); err != nil {
			return fmt.Errorf("IP / CIDR 格式错误：%s", v)
		}
	}
	return nil
}

func parsePrefix(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		if p.Addr().Is4In6() {
			if p.Bits() < 96 {
				return netip.Prefix{}, errors.New("无效的 IPv4 映射 CIDR")
			}
			return netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96).Masked(), nil
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}
