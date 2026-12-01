package gateway

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mihomoAnalyticsFile           = "analytics.json.gz"
	mihomoAnalyticsPollInterval   = 2 * time.Second
	mihomoAnalyticsSaveInterval   = 30 * time.Second
	mihomoAnalyticsRetention      = 7 * 24 * time.Hour
	mihomoAnalyticsMinuteRetain   = 2 * time.Hour
	mihomoAnalyticsMaxBucketItems = 500
	mihomoAnalyticsMaxReturnRows  = 100
)

type mihomoFlowStats struct {
	Upload      int64 `json:"u"`
	Download    int64 `json:"d"`
	Connections int64 `json:"c"`
	LastSeen    int64 `json:"t"`
}

type mihomoAnalyticsBucket struct {
	Upload      int64                       `json:"u"`
	Download    int64                       `json:"d"`
	ProxyBytes  int64                       `json:"p"`
	DirectBytes int64                       `json:"r"`
	Connections int64                       `json:"c"`
	PeakRxRate  int64                       `json:"prx,omitempty"`
	PeakTxRate  int64                       `json:"ptx,omitempty"`
	Chains      map[string]*mihomoFlowStats `json:"ch,omitempty"`
	Domains     map[string]*mihomoFlowStats `json:"dm,omitempty"`
	Clients     map[string]*mihomoFlowStats `json:"cl,omitempty"`
	IPs         map[string]*mihomoFlowStats `json:"ip,omitempty"`
}

type mihomoConnCursor struct {
	Upload   int64
	Download int64
}

type mihomoAnalyticsDisk struct {
	Version         int                              `json:"version"`
	LastCollectedAt time.Time                        `json:"last_collected_at,omitempty"`
	Minutes         map[int64]*mihomoAnalyticsBucket `json:"minutes,omitempty"`
	Slots           map[int64]*mihomoAnalyticsBucket `json:"slots,omitempty"`
}

type mihomoAnalyticsStore struct {
	mu                sync.Mutex
	path              string
	minutes           map[int64]*mihomoAnalyticsBucket
	slots             map[int64]*mihomoAnalyticsBucket
	seen              map[string]mihomoConnCursor
	lastCollectedAt   time.Time
	lastRateAt        time.Time
	lastSavedAt       time.Time
	activeConnections int
	dirty             bool

	stopCh chan struct{}
	doneCh chan struct{}
}

// Response DTOs

type mihomoAnalyticsCollectorInfo struct {
	Running           bool      `json:"running"`
	IntervalSeconds   int       `json:"interval_seconds"`
	RetentionDays     int       `json:"retention_days"`
	DBBytes           int64     `json:"db_bytes"`
	LastCollectedAt   time.Time `json:"last_collected_at,omitzero"`
	ActiveConnections int       `json:"active_connections"`
}

type mihomoAnalyticsSummary struct {
	UploadTotal       int64   `json:"upload_total"`
	DownloadTotal     int64   `json:"download_total"`
	TotalBytes        int64   `json:"total_bytes"`
	ProxyBytes        int64   `json:"proxy_bytes"`
	DirectBytes       int64   `json:"direct_bytes"`
	ProxyRatio        float64 `json:"proxy_ratio"`
	Connections       int64   `json:"connections"`
	ActiveConnections int     `json:"active_connections"`
	UniqueDomains     int     `json:"unique_domains"`
	ActiveRules       int     `json:"active_rules"`
	PeakRxRate        int64   `json:"peak_rx_rate"`
	PeakTxRate        int64   `json:"peak_tx_rate"`
}

type mihomoAnalyticsTrendPoint struct {
	At       time.Time `json:"at"`
	Label    string    `json:"label"`
	Upload   int64     `json:"upload"`
	Download int64     `json:"download"`
}

type mihomoAnalyticsOutbound struct {
	Name        string  `json:"name"`
	IsDirect    bool    `json:"is_direct"`
	Upload      int64   `json:"upload"`
	Download    int64   `json:"download"`
	Total       int64   `json:"total"`
	Connections int64   `json:"connections"`
	Ratio       float64 `json:"ratio"`
}

type mihomoChainRuleMeta struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Upload      int64  `json:"upload"`
	Download    int64  `json:"download"`
	Total       int64  `json:"total"`
	Connections int64  `json:"connections"`
	PathText    string `json:"path_text"`
	IsZero      bool   `json:"is_zero,omitempty"`
}

type mihomoChainNode struct {
	ID          string   `json:"id"`
	Layer       int      `json:"layer"`
	Type        string   `json:"type"` // rule | group | proxy | direct | zero
	Title       string   `json:"title"`
	RuleKey     string   `json:"rule_key,omitempty"`
	Upload      int64    `json:"upload"`
	Download    int64    `json:"download"`
	Total       int64    `json:"total"`
	Connections int64    `json:"connections"`
	Rules       []string `json:"rules"`
	IsZero      bool     `json:"is_zero,omitempty"`
}

type mihomoChainLink struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	Target      string   `json:"target"`
	Kind        string   `json:"kind"` // group | proxy | direct | zero
	Upload      int64    `json:"upload"`
	Download    int64    `json:"download"`
	Total       int64    `json:"total"`
	Connections int64    `json:"connections"`
	Rules       []string `json:"rules"`
	IsZero      bool     `json:"is_zero,omitempty"`
}

type mihomoChainFlow struct {
	MaxLayer int                   `json:"max_layer"`
	Rules    []mihomoChainRuleMeta `json:"rules"`
	Nodes    []mihomoChainNode     `json:"nodes"`
	Links    []mihomoChainLink     `json:"links"`
}

type mihomoAnalyticsRow struct {
	Name        string  `json:"name"`
	Sub         string  `json:"sub,omitempty"`
	Proxy       string  `json:"proxy,omitempty"`
	IsDirect    bool    `json:"is_direct,omitempty"`
	Rule        string  `json:"rule,omitempty"`
	RuleKey     string  `json:"rule_key,omitempty"`
	Upload      int64   `json:"upload"`
	Download    int64   `json:"download"`
	Total       int64   `json:"total"`
	Share       float64 `json:"share"`
	Connections int64   `json:"connections"`
	LastSeen    int64   `json:"last_seen,omitempty"`
}

type mihomoAnalyticsResponse struct {
	Range       string                       `json:"range"`
	RuleFilter  string                       `json:"rule_filter,omitempty"`
	IncludeZero bool                         `json:"include_zero"`
	Collector   mihomoAnalyticsCollectorInfo `json:"collector"`
	Summary     mihomoAnalyticsSummary       `json:"summary"`
	Trend       []mihomoAnalyticsTrendPoint  `json:"trend"`
	Outbounds   []mihomoAnalyticsOutbound    `json:"outbounds"`
	ChainFlow   mihomoChainFlow              `json:"chain_flow"`
	Domains     []mihomoAnalyticsRow         `json:"domains"`
	Rules       []mihomoAnalyticsRow         `json:"rules"`
	Regions     []mihomoAnalyticsRow         `json:"regions"`
	Clients     []mihomoAnalyticsRow         `json:"clients"`
	IPs         []mihomoAnalyticsRow         `json:"ips"`
}

type mihomoControllerRule struct {
	Type    string `json:"type"`
	Payload string `json:"payload"`
	Proxy   string `json:"proxy"`
}

func newMihomoAnalyticsStore(dir string) *mihomoAnalyticsStore {
	s := &mihomoAnalyticsStore{
		path:    filepath.Join(dir, mihomoAnalyticsFile),
		minutes: make(map[int64]*mihomoAnalyticsBucket),
		slots:   make(map[int64]*mihomoAnalyticsBucket),
		seen:    make(map[string]mihomoConnCursor),
	}
	s.loadFromDisk()
	return s
}

func newAnalyticsBucket() *mihomoAnalyticsBucket {
	return &mihomoAnalyticsBucket{
		Chains:  make(map[string]*mihomoFlowStats),
		Domains: make(map[string]*mihomoFlowStats),
		Clients: make(map[string]*mihomoFlowStats),
		IPs:     make(map[string]*mihomoFlowStats),
	}
}

func (b *mihomoAnalyticsBucket) ensureMaps() {
	if b.Chains == nil {
		b.Chains = make(map[string]*mihomoFlowStats)
	}
	if b.Domains == nil {
		b.Domains = make(map[string]*mihomoFlowStats)
	}
	if b.Clients == nil {
		b.Clients = make(map[string]*mihomoFlowStats)
	}
	if b.IPs == nil {
		b.IPs = make(map[string]*mihomoFlowStats)
	}
}

func (s *mihomoAnalyticsStore) loadFromDisk() {
	raw, err := os.ReadFile(s.path)
	if err != nil || len(raw) == 0 {
		return
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return
	}
	defer gz.Close()
	body, err := io.ReadAll(io.LimitReader(gz, 64<<20))
	if err != nil {
		return
	}
	var disk mihomoAnalyticsDisk
	if err := json.Unmarshal(body, &disk); err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if disk.Minutes != nil {
		for k, b := range disk.Minutes {
			if b != nil {
				b.ensureMaps()
				s.minutes[k] = b
			}
		}
	}
	if disk.Slots != nil {
		for k, b := range disk.Slots {
			if b != nil {
				b.ensureMaps()
				s.slots[k] = b
			}
		}
	}
	s.lastCollectedAt = disk.LastCollectedAt
	s.pruneLocked(time.Now())
}

func (s *mihomoAnalyticsStore) pruneLocked(now time.Time) bool {
	changed := false
	minCutoff := now.Add(-mihomoAnalyticsMinuteRetain).Unix() / 60
	for k := range s.minutes {
		if k < minCutoff {
			delete(s.minutes, k)
			changed = true
		}
	}
	slotCutoff := now.Add(-mihomoAnalyticsRetention).Unix() / 900
	for k := range s.slots {
		if k < slotCutoff {
			delete(s.slots, k)
			changed = true
		}
	}
	return changed
}

func (s *mihomoAnalyticsStore) saveIfDirty(force bool) error {
	s.mu.Lock()
	if !s.dirty && !force {
		s.mu.Unlock()
		return nil
	}
	s.pruneLocked(time.Now())
	payload := mihomoAnalyticsDisk{
		Version:         1,
		LastCollectedAt: s.lastCollectedAt,
		Minutes:         s.minutes,
		Slots:           s.slots,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(raw); err != nil {
		_ = gz.Close()
		s.mu.Unlock()
		return err
	}
	if err := gz.Close(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.dirty = false
	s.lastSavedAt = time.Now()
	s.mu.Unlock()

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".analytics-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (s *mihomoAnalyticsStore) Clear() error {
	s.mu.Lock()
	s.minutes = make(map[int64]*mihomoAnalyticsBucket)
	s.slots = make(map[int64]*mihomoAnalyticsBucket)
	s.seen = make(map[string]mihomoConnCursor)
	s.lastCollectedAt = time.Time{}
	s.lastRateAt = time.Time{}
	s.activeConnections = 0
	s.dirty = false
	s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func formatMihomoRuleKey(rule, payload string) string {
	rule = strings.TrimSpace(rule)
	payload = strings.TrimSpace(payload)
	if rule == "" && payload == "" {
		return "MATCH"
	}
	if payload == "" {
		return rule
	}
	if rule == "" {
		return payload
	}
	return rule + "," + payload
}

func normalizeForwardChain(chains []string) []string {
	cleaned := make([]string, 0, len(chains))
	for i := len(chains) - 1; i >= 0; i-- {
		part := strings.TrimSpace(chains[i])
		if part != "" {
			cleaned = append(cleaned, part)
		}
	}
	if len(cleaned) == 0 {
		return []string{"DIRECT"}
	}
	return cleaned
}

func isDirectOutbound(name string) bool {
	u := strings.ToUpper(strings.TrimSpace(name))
	return u == "DIRECT" || u == "REJECT" || u == "REJECT-DROP"
}

func addFlowStatBounded(m map[string]*mihomoFlowStats, key string, up, down, conns, nowUnix int64) {
	if key == "" {
		return
	}
	entry, ok := m[key]
	if !ok {
		if len(m) >= mihomoAnalyticsMaxBucketItems {
			type kv struct {
				k     string
				bytes int64
			}
			all := make([]kv, 0, len(m))
			for existingKey, st := range m {
				all = append(all, kv{k: existingKey, bytes: st.Upload + st.Download})
			}
			sort.Slice(all, func(i, j int) bool { return all[i].bytes < all[j].bytes })
			dropCount := len(all) / 5
			if dropCount < 1 {
				dropCount = 1
			}
			for i := 0; i < dropCount; i++ {
				delete(m, all[i].k)
			}
		}
		entry = &mihomoFlowStats{}
		m[key] = entry
	}
	entry.Upload += up
	entry.Download += down
	entry.Connections += conns
	if nowUnix > entry.LastSeen {
		entry.LastSeen = nowUnix
	}
}

func (b *mihomoAnalyticsBucket) applyConnDelta(ruleKey string, forwardChain []string, domain, srcIP, dstIP string, du, dd, dc, nowUnix int64, rxRate, txRate int64) {
	b.ensureMaps()
	b.Upload += du
	b.Download += dd
	b.Connections += dc

	finalOutbound := forwardChain[len(forwardChain)-1]
	if isDirectOutbound(finalOutbound) {
		b.DirectBytes += du + dd
	} else {
		b.ProxyBytes += du + dd
	}
	if rxRate > b.PeakRxRate {
		b.PeakRxRate = rxRate
	}
	if txRate > b.PeakTxRate {
		b.PeakTxRate = txRate
	}

	chainKey := ruleKey + "\x1f" + strings.Join(forwardChain, "\x1f")
	addFlowStatBounded(b.Chains, chainKey, du, dd, dc, nowUnix)
	addFlowStatBounded(b.Domains, domain+"\x1f"+ruleKey+"\x1f"+finalOutbound, du, dd, dc, nowUnix)
	if srcIP != "" {
		addFlowStatBounded(b.Clients, srcIP+"\x1f"+ruleKey+"\x1f"+finalOutbound, du, dd, dc, nowUnix)
	}
	if dstIP != "" {
		addFlowStatBounded(b.IPs, dstIP+"\x1f"+ruleKey+"\x1f"+finalOutbound, du, dd, dc, nowUnix)
	}
}

func (s *mihomoAnalyticsStore) recordSnapshot(snap MihomoConnectionsSnapshot, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	nowUnix := now.Unix()
	minKey := nowUnix / 60
	slotKey := nowUnix / 900

	s.activeConnections = len(snap.Connections)
	if !snap.Running && len(snap.Connections) == 0 {
		clear(s.seen)
		s.lastRateAt = now
		return
	}

	present := make(map[string]struct{}, len(snap.Connections))
	type deltaRow struct {
		ruleKey string
		chain   []string
		domain  string
		srcIP   string
		dstIP   string
		du      int64
		dd      int64
		dc      int64
	}
	deltas := make([]deltaRow, 0, len(snap.Connections))
	var batchUp, batchDown int64

	for _, c := range snap.Connections {
		if c.ID == "" {
			continue
		}
		present[c.ID] = struct{}{}
		prev, exists := s.seen[c.ID]
		var du, dd, dc int64
		if !exists {
			dc = 1
			if c.Upload > 0 {
				du = c.Upload
			}
			if c.Download > 0 {
				dd = c.Download
			}
		} else {
			if c.Upload > prev.Upload {
				du = c.Upload - prev.Upload
			}
			if c.Download > prev.Download {
				dd = c.Download - prev.Download
			}
		}
		s.seen[c.ID] = mihomoConnCursor{Upload: c.Upload, Download: c.Download}

		if du == 0 && dd == 0 && dc == 0 {
			continue
		}

		domain := strings.TrimSpace(c.Metadata.Host)
		dstIP := strings.TrimSpace(c.Metadata.DestinationIP)
		srcIP := strings.TrimSpace(c.Metadata.SourceIP)
		if domain == "" {
			if dstIP != "" {
				domain = dstIP
			} else {
				domain = "未知目标"
			}
		}
		ruleKey := formatMihomoRuleKey(c.Rule, c.RulePayload)
		chain := normalizeForwardChain(c.Chains)

		batchUp += du
		batchDown += dd
		deltas = append(deltas, deltaRow{
			ruleKey: ruleKey,
			chain:   chain,
			domain:  domain,
			srcIP:   srcIP,
			dstIP:   dstIP,
			du:      du,
			dd:      dd,
			dc:      dc,
		})
	}

	for id := range s.seen {
		if _, ok := present[id]; !ok {
			delete(s.seen, id)
		}
	}

	var rxRate, txRate int64
	if !s.lastRateAt.IsZero() {
		dt := now.Sub(s.lastRateAt).Seconds()
		if dt >= 0.3 && dt <= 15 {
			rxRate = int64(float64(batchDown) / dt)
			txRate = int64(float64(batchUp) / dt)
		}
	}
	s.lastRateAt = now
	s.lastCollectedAt = now

	if len(deltas) == 0 {
		return
	}

	minBucket, ok := s.minutes[minKey]
	if !ok {
		minBucket = newAnalyticsBucket()
		s.minutes[minKey] = minBucket
	}
	slotBucket, ok := s.slots[slotKey]
	if !ok {
		slotBucket = newAnalyticsBucket()
		s.slots[slotKey] = slotBucket
	}

	for i, d := range deltas {
		prx, ptx := int64(0), int64(0)
		if i == 0 {
			prx, ptx = rxRate, txRate
		}
		minBucket.applyConnDelta(d.ruleKey, d.chain, d.domain, d.srcIP, d.dstIP, d.du, d.dd, d.dc, nowUnix, prx, ptx)
		slotBucket.applyConnDelta(d.ruleKey, d.chain, d.domain, d.srcIP, d.dstIP, d.du, d.dd, d.dc, nowUnix, prx, ptx)
	}
	s.dirty = true
	s.pruneLocked(now)
}

func (m *mihomoManager) startAnalyticsCollector() {
	if m.analytics == nil {
		return
	}
	m.analytics.mu.Lock()
	if m.analytics.stopCh != nil {
		m.analytics.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	m.analytics.stopCh = stopCh
	m.analytics.doneCh = doneCh
	m.analytics.mu.Unlock()

	go func() {
		defer close(doneCh)
		pollTicker := time.NewTicker(mihomoAnalyticsPollInterval)
		saveTicker := time.NewTicker(mihomoAnalyticsSaveInterval)
		defer pollTicker.Stop()
		defer saveTicker.Stop()

		// Take an immediate initial sample once healthy.
		if snap, err := m.GetConnections(); err == nil {
			m.analytics.recordSnapshot(snap, time.Now())
		}

		for {
			select {
			case <-stopCh:
				_ = m.analytics.saveIfDirty(false)
				return
			case <-pollTicker.C:
				if snap, err := m.GetConnections(); err == nil {
					m.analytics.recordSnapshot(snap, time.Now())
				}
			case <-saveTicker.C:
				_ = m.analytics.saveIfDirty(false)
			}
		}
	}()
}

func (m *mihomoManager) stopAnalyticsCollector() {
	if m.analytics == nil {
		return
	}
	m.analytics.mu.Lock()
	stopCh := m.analytics.stopCh
	doneCh := m.analytics.doneCh
	m.analytics.stopCh = nil
	m.analytics.doneCh = nil
	m.analytics.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
		if doneCh != nil {
			<-doneCh
		}
	}
}

func (m *mihomoManager) fetchControllerRulesBestEffort() []mihomoControllerRule {
	m.mu.Lock()
	running := m.running
	ctrlURL, secret := m.controllerURLAndSecretLocked()
	m.mu.Unlock()
	if !running || ctrlURL == "" {
		return nil
	}
	var payload struct {
		Rules []mihomoControllerRule `json:"rules"`
	}
	if err := m.doControllerJSONWithTimeout(http.MethodGet, ctrlURL+"/rules", secret, nil, &payload, 3*time.Second); err != nil {
		return nil
	}
	return payload.Rules
}

func mergeStatInto(dst map[string]*mihomoFlowStats, key string, st *mihomoFlowStats) {
	if st == nil {
		return
	}
	cur, ok := dst[key]
	if !ok {
		cur = &mihomoFlowStats{}
		dst[key] = cur
	}
	cur.Upload += st.Upload
	cur.Download += st.Download
	cur.Connections += st.Connections
	if st.LastSeen > cur.LastSeen {
		cur.LastSeen = st.LastSeen
	}
}

func topRegionLabel(rawIP string) string {
	full := ipRegion(rawIP)
	if full == "" {
		return "归属地未知"
	}
	if i := strings.Index(full, " · "); i > 0 {
		return full[:i]
	}
	return full
}

func buildAnalyticsRows(agg map[string]*mihomoFlowStats, maxRows int) []mihomoAnalyticsRow {
	rows := make([]mihomoAnalyticsRow, 0, len(agg))
	var maxTotal int64
	for key, st := range agg {
		parts := strings.Split(key, "\x1f")
		name := parts[0]
		sub, ruleKey, proxy := "", "", ""
		if len(parts) > 1 {
			ruleKey = parts[1]
		}
		if len(parts) > 2 {
			proxy = parts[2]
		}
		if len(parts) > 3 {
			sub = parts[3]
		}
		total := st.Upload + st.Download
		if total > maxTotal {
			maxTotal = total
		}
		rows = append(rows, mihomoAnalyticsRow{
			Name:        name,
			Sub:         sub,
			Proxy:       proxy,
			IsDirect:    isDirectOutbound(proxy),
			Rule:        ruleKey,
			RuleKey:     ruleKey,
			Upload:      st.Upload,
			Download:    st.Download,
			Total:       total,
			Connections: st.Connections,
			LastSeen:    st.LastSeen,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Total != rows[j].Total {
			return rows[i].Total > rows[j].Total
		}
		return rows[i].Connections > rows[j].Connections
	})
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	for i := range rows {
		if maxTotal > 0 {
			rows[i].Share = float64(rows[i].Total) * 100 / float64(maxTotal)
		}
	}
	return rows
}

func buildChainFlow(chainsAgg map[string]*mihomoFlowStats, extraRules []mihomoControllerRule) mihomoChainFlow {
	type parsedChain struct {
		ruleKey string
		steps   []string
		st      *mihomoFlowStats
	}
	parsed := make([]parsedChain, 0, len(chainsAgg))
	maxChainLen := 1
	ruleAgg := make(map[string]*mihomoFlowStats)
	ruleOutbound := make(map[string]string)

	for key, st := range chainsAgg {
		parts := strings.Split(key, "\x1f")
		if len(parts) < 2 {
			continue
		}
		ruleKey := parts[0]
		steps := parts[1:]
		if len(steps) > 4 {
			// Preserve first hop, two intermediate groups, and final outbound so layers stay clean.
			collapsed := make([]string, 0, 4)
			collapsed = append(collapsed, steps[0], steps[1], steps[len(steps)-2], steps[len(steps)-1])
			steps = collapsed
		}
		if len(steps) > maxChainLen {
			maxChainLen = len(steps)
		}
		parsed = append(parsed, parsedChain{ruleKey: ruleKey, steps: steps, st: st})
		mergeStatInto(ruleAgg, ruleKey, st)
		ruleOutbound[ruleKey] = steps[len(steps)-1]
	}

	// Ensure at least 2 layers (rules at 0, outbounds at maxLayer >= 2).
	maxLayer := maxChainLen
	if maxLayer < 2 {
		maxLayer = 2
	}

	nodesMap := make(map[string]*mihomoChainNode)
	nodeRules := make(map[string]map[string]struct{})
	linksMap := make(map[string]*mihomoChainLink)
	linkRules := make(map[string]map[string]struct{})

	ensureNode := func(id string, layer int, nodeType, title, ruleKey string, isZero bool) *mihomoChainNode {
		n, ok := nodesMap[id]
		if !ok {
			n = &mihomoChainNode{
				ID:      id,
				Layer:   layer,
				Type:    nodeType,
				Title:   title,
				RuleKey: ruleKey,
				IsZero:  isZero,
			}
			nodesMap[id] = n
			nodeRules[id] = make(map[string]struct{})
		}
		if ruleKey != "" {
			nodeRules[id][ruleKey] = struct{}{}
		}
		return n
	}

	addNodeTraffic := func(id, ruleKey string, st *mihomoFlowStats) {
		n := nodesMap[id]
		if n == nil || st == nil {
			return
		}
		n.Upload += st.Upload
		n.Download += st.Download
		n.Total += st.Upload + st.Download
		n.Connections += st.Connections
		if ruleKey != "" {
			nodeRules[id][ruleKey] = struct{}{}
		}
	}

	addLinkTraffic := func(src, dst, kind, ruleKey string, st *mihomoFlowStats, isZero bool) {
		lid := src + "->" + dst
		l, ok := linksMap[lid]
		if !ok {
			l = &mihomoChainLink{
				ID:     lid,
				Source: src,
				Target: dst,
				Kind:   kind,
				IsZero: isZero,
			}
			linksMap[lid] = l
			linkRules[lid] = make(map[string]struct{})
		}
		if !isZero && l.IsZero {
			l.IsZero = false
			l.Kind = kind
		}
		if st != nil {
			l.Upload += st.Upload
			l.Download += st.Download
			l.Total += st.Upload + st.Download
			l.Connections += st.Connections
		}
		if ruleKey != "" {
			linkRules[lid][ruleKey] = struct{}{}
		}
	}

	// Keep top 14 active rules by traffic in graph to keep DAG legible, while retaining rule list.
	sortedRules := make([]string, 0, len(ruleAgg))
	for rk := range ruleAgg {
		sortedRules = append(sortedRules, rk)
	}
	sort.Slice(sortedRules, func(i, j int) bool {
		ti := ruleAgg[sortedRules[i]].Upload + ruleAgg[sortedRules[i]].Download
		tj := ruleAgg[sortedRules[j]].Upload + ruleAgg[sortedRules[j]].Download
		if ti != tj {
			return ti > tj
		}
		return ruleAgg[sortedRules[i]].Connections > ruleAgg[sortedRules[j]].Connections
	})
	visibleRules := make(map[string]bool)
	for i, rk := range sortedRules {
		if i < 14 {
			visibleRules[rk] = true
		}
	}

	rulePaths := make(map[string][]string)
	for _, pc := range parsed {
		if !visibleRules[pc.ruleKey] {
			continue
		}
		rID := "R:" + pc.ruleKey
		ensureNode(rID, 0, "rule", pc.ruleKey, pc.ruleKey, false)
		addNodeTraffic(rID, pc.ruleKey, pc.st)

		prevID := rID
		pathTitles := []string{pc.ruleKey}
		for idx, stepName := range pc.steps {
			isFinal := idx == len(pc.steps)-1
			var nodeID, nodeType string
			var layer int
			if isFinal {
				layer = maxLayer
				if isDirectOutbound(stepName) {
					nodeType = "direct"
				} else {
					nodeType = "proxy"
				}
				nodeID = "P:" + stepName
			} else {
				layer = idx + 1
				if layer >= maxLayer {
					layer = maxLayer - 1
				}
				nodeType = "group"
				nodeID = "G:" + strconv.Itoa(layer) + ":" + stepName
			}
			ensureNode(nodeID, layer, nodeType, stepName, "", false)
			addNodeTraffic(nodeID, pc.ruleKey, pc.st)

			edgeKind := "group"
			if isFinal {
				if nodeType == "direct" {
					edgeKind = "direct"
				} else {
					edgeKind = "proxy"
				}
			}
			addLinkTraffic(prevID, nodeID, edgeKind, pc.ruleKey, pc.st, false)
			prevID = nodeID
			pathTitles = append(pathTitles, stepName)
		}
		// Keep highest-traffic path description per rule.
		if _, ok := rulePaths[pc.ruleKey]; !ok {
			rulePaths[pc.ruleKey] = pathTitles
		}
	}

	// Build rule summary pills (active + optional zero-traffic).
	ruleMetas := make([]mihomoChainRuleMeta, 0, len(sortedRules)+len(extraRules))
	for _, rk := range sortedRules {
		if !visibleRules[rk] {
			continue
		}
		st := ruleAgg[rk]
		pathText := rk
		if p := rulePaths[rk]; len(p) > 0 {
			pathText = strings.Join(p, " → ")
		}
		ruleMetas = append(ruleMetas, mihomoChainRuleMeta{
			Key:         rk,
			Label:       rk,
			Upload:      st.Upload,
			Download:    st.Download,
			Total:       st.Upload + st.Download,
			Connections: st.Connections,
			PathText:    pathText,
		})
	}

	if len(extraRules) > 0 {
		addedZero := 0
		for _, er := range extraRules {
			if addedZero >= 8 {
				break
			}
			rk := formatMihomoRuleKey(er.Type, er.Payload)
			if _, exists := ruleAgg[rk]; exists {
				continue
			}
			target := strings.TrimSpace(er.Proxy)
			if target == "" {
				target = "DIRECT"
			}
			rID := "R:" + rk
			ensureNode(rID, 0, "zero", rk, rk, true)
			// Attach to matching layer-1 group if already active, else final outbound.
			targetID := "G:1:" + target
			if _, ok := nodesMap[targetID]; !ok {
				targetID = "P:" + target
				if _, ok2 := nodesMap[targetID]; !ok2 {
					nodeType := "proxy"
					if isDirectOutbound(target) {
						nodeType = "direct"
					}
					ensureNode(targetID, maxLayer, nodeType, target, "", true)
				}
			}
			nodeRules[targetID][rk] = struct{}{}
			addLinkTraffic(rID, targetID, "zero", rk, nil, true)
			ruleMetas = append(ruleMetas, mihomoChainRuleMeta{
				Key:      rk,
				Label:    rk,
				PathText: rk + " → " + target + "（暂无流量）",
				IsZero:   true,
			})
			addedZero++
		}
	}

	nodes := make([]mihomoChainNode, 0, len(nodesMap))
	for id, n := range nodesMap {
		rList := make([]string, 0, len(nodeRules[id]))
		for rk := range nodeRules[id] {
			rList = append(rList, rk)
		}
		sort.Strings(rList)
		n.Rules = rList
		nodes = append(nodes, *n)
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Layer != nodes[j].Layer {
			return nodes[i].Layer < nodes[j].Layer
		}
		if nodes[i].Total != nodes[j].Total {
			return nodes[i].Total > nodes[j].Total
		}
		return nodes[i].Title < nodes[j].Title
	})

	links := make([]mihomoChainLink, 0, len(linksMap))
	for lid, l := range linksMap {
		rList := make([]string, 0, len(linkRules[lid]))
		for rk := range linkRules[lid] {
			rList = append(rList, rk)
		}
		sort.Strings(rList)
		l.Rules = rList
		links = append(links, *l)
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].Total != links[j].Total {
			return links[i].Total > links[j].Total
		}
		return links[i].ID < links[j].ID
	})

	return mihomoChainFlow{
		MaxLayer: maxLayer,
		Rules:    ruleMetas,
		Nodes:    nodes,
		Links:    links,
	}
}

func (m *mihomoManager) QueryAnalytics(rangeKey, ruleFilter string, includeZero bool) mihomoAnalyticsResponse {
	return m.queryAnalyticsAt(rangeKey, ruleFilter, includeZero, time.Now())
}

func (m *mihomoManager) queryAnalyticsAt(rangeKey, ruleFilter string, includeZero bool, now time.Time) mihomoAnalyticsResponse {
	rangeKey = strings.TrimSpace(strings.ToLower(rangeKey))
	switch rangeKey {
	case "30m", "1h", "24h", "7d":
	default:
		rangeKey = "24h"
	}
	ruleFilter = strings.TrimSpace(ruleFilter)

	m.mu.Lock()
	running := m.running
	m.mu.Unlock()

	var dbBytes int64
	if m.analytics != nil {
		if info, err := os.Stat(m.analytics.path); err == nil {
			dbBytes = info.Size()
		}
	}

	var extraRules []mihomoControllerRule
	if includeZero {
		extraRules = m.fetchControllerRulesBestEffort()
	}

	out := mihomoAnalyticsResponse{
		Range:       rangeKey,
		RuleFilter:  ruleFilter,
		IncludeZero: includeZero,
		Collector: mihomoAnalyticsCollectorInfo{
			Running:         running,
			IntervalSeconds: int(mihomoAnalyticsPollInterval.Seconds()),
			RetentionDays:   7,
			DBBytes:         dbBytes,
		},
		Trend:     []mihomoAnalyticsTrendPoint{},
		Outbounds: []mihomoAnalyticsOutbound{},
		ChainFlow: mihomoChainFlow{MaxLayer: 2, Rules: []mihomoChainRuleMeta{}, Nodes: []mihomoChainNode{}, Links: []mihomoChainLink{}},
		Domains:   []mihomoAnalyticsRow{},
		Rules:     []mihomoAnalyticsRow{},
		Regions:   []mihomoAnalyticsRow{},
		Clients:   []mihomoAnalyticsRow{},
		IPs:       []mihomoAnalyticsRow{},
	}

	if m.analytics == nil {
		return out
	}

	m.analytics.mu.Lock()
	out.Collector.LastCollectedAt = m.analytics.lastCollectedAt
	out.Collector.ActiveConnections = m.analytics.activeConnections
	out.Summary.ActiveConnections = m.analytics.activeConnections

	// Choose resolution & timeline buckets.
	var trendPoints []mihomoAnalyticsTrendPoint
	var selectedBuckets []*mihomoAnalyticsBucket

	switch rangeKey {
	case "30m", "1h":
		count := 30
		if rangeKey == "1h" {
			count = 60
		}
		endMin := now.Unix() / 60
		startMin := endMin - int64(count-1)
		trendPoints = make([]mihomoAnalyticsTrendPoint, 0, count)
		for k := startMin; k <= endMin; k++ {
			t := time.Unix(k*60, 0).In(now.Location())
			pt := mihomoAnalyticsTrendPoint{At: t, Label: t.Format("15:04")}
			if b, ok := m.analytics.minutes[k]; ok && b != nil {
				selectedBuckets = append(selectedBuckets, b)
				pt.Upload = b.Upload
				pt.Download = b.Download
			}
			trendPoints = append(trendPoints, pt)
		}
	case "24h":
		const slotsCount = 96
		endSlot := now.Unix() / 900
		startSlot := endSlot - int64(slotsCount-1)
		trendPoints = make([]mihomoAnalyticsTrendPoint, 0, slotsCount)
		for k := startSlot; k <= endSlot; k++ {
			t := time.Unix(k*900, 0).In(now.Location())
			pt := mihomoAnalyticsTrendPoint{At: t, Label: t.Format("15:04")}
			if b, ok := m.analytics.slots[k]; ok && b != nil {
				selectedBuckets = append(selectedBuckets, b)
				pt.Upload = b.Upload
				pt.Download = b.Download
			}
			trendPoints = append(trendPoints, pt)
		}
	case "7d":
		const hoursCount = 168
		endHour := now.Unix() / 3600
		startHour := endHour - int64(hoursCount-1)
		trendPoints = make([]mihomoAnalyticsTrendPoint, 0, hoursCount)
		for h := startHour; h <= endHour; h++ {
			t := time.Unix(h*3600, 0).In(now.Location())
			pt := mihomoAnalyticsTrendPoint{At: t, Label: t.Format("01/02 15:04")}
			for sIdx := int64(0); sIdx < 4; sIdx++ {
				slotKey := h*4 + sIdx
				if b, ok := m.analytics.slots[slotKey]; ok && b != nil {
					selectedBuckets = append(selectedBuckets, b)
					pt.Upload += b.Upload
					pt.Download += b.Download
				}
			}
			trendPoints = append(trendPoints, pt)
		}
	}

	chainsAgg := make(map[string]*mihomoFlowStats)
	domainsAgg := make(map[string]*mihomoFlowStats)
	rulesAgg := make(map[string]*mihomoFlowStats)
	clientsAgg := make(map[string]*mihomoFlowStats)
	ipsAgg := make(map[string]*mihomoFlowStats)
	outboundsAgg := make(map[string]*mihomoFlowStats)
	regionsAgg := make(map[string]*mihomoFlowStats)
	domainNames := make(map[string]struct{})
	ruleNames := make(map[string]struct{})

	for _, b := range selectedBuckets {
		out.Summary.UploadTotal += b.Upload
		out.Summary.DownloadTotal += b.Download
		out.Summary.ProxyBytes += b.ProxyBytes
		out.Summary.DirectBytes += b.DirectBytes
		out.Summary.Connections += b.Connections
		if b.PeakRxRate > out.Summary.PeakRxRate {
			out.Summary.PeakRxRate = b.PeakRxRate
		}
		if b.PeakTxRate > out.Summary.PeakTxRate {
			out.Summary.PeakTxRate = b.PeakTxRate
		}

		for k, st := range b.Chains {
			mergeStatInto(chainsAgg, k, st)
			parts := strings.Split(k, "\x1f")
			if len(parts) >= 2 {
				rk := parts[0]
				finalOutbound := parts[len(parts)-1]
				ruleNames[rk] = struct{}{}
				mergeStatInto(outboundsAgg, finalOutbound, st)
				if ruleFilter == "" || rk == ruleFilter {
					mergeStatInto(rulesAgg, rk+"\x1f"+rk+"\x1f"+finalOutbound, st)
				}
			}
		}
		for k, st := range b.Domains {
			parts := strings.Split(k, "\x1f")
			if len(parts) >= 2 {
				domainNames[parts[0]] = struct{}{}
				if ruleFilter != "" && parts[1] != ruleFilter {
					continue
				}
			}
			mergeStatInto(domainsAgg, k, st)
		}
		for k, st := range b.Clients {
			parts := strings.Split(k, "\x1f")
			if ruleFilter != "" && len(parts) >= 2 && parts[1] != ruleFilter {
				continue
			}
			mergeStatInto(clientsAgg, k, st)
		}
		for k, st := range b.IPs {
			parts := strings.Split(k, "\x1f")
			if ruleFilter != "" && len(parts) >= 2 && parts[1] != ruleFilter {
				continue
			}
			mergeStatInto(ipsAgg, k, st)
		}
	}
	m.analytics.mu.Unlock()

	out.Trend = trendPoints
	out.Summary.TotalBytes = out.Summary.UploadTotal + out.Summary.DownloadTotal
	if out.Summary.TotalBytes > 0 {
		out.Summary.ProxyRatio = float64(out.Summary.ProxyBytes) * 100 / float64(out.Summary.TotalBytes)
	}
	out.Summary.UniqueDomains = len(domainNames)
	out.Summary.ActiveRules = len(ruleNames)

	outbounds := make([]mihomoAnalyticsOutbound, 0, len(outboundsAgg))
	for name, st := range outboundsAgg {
		total := st.Upload + st.Download
		ratio := 0.0
		if out.Summary.TotalBytes > 0 {
			ratio = float64(total) * 100 / float64(out.Summary.TotalBytes)
		}
		outbounds = append(outbounds, mihomoAnalyticsOutbound{
			Name:        name,
			IsDirect:    isDirectOutbound(name),
			Upload:      st.Upload,
			Download:    st.Download,
			Total:       total,
			Connections: st.Connections,
			Ratio:       ratio,
		})
	}
	sort.Slice(outbounds, func(i, j int) bool {
		if outbounds[i].Total != outbounds[j].Total {
			return outbounds[i].Total > outbounds[j].Total
		}
		return outbounds[i].Name < outbounds[j].Name
	})
	out.Outbounds = outbounds

	// Compute IP rows + country/region dimension offline via ip2region.
	enrichedIPs := make(map[string]*mihomoFlowStats, len(ipsAgg))
	for k, st := range ipsAgg {
		parts := strings.Split(k, "\x1f")
		ip := parts[0]
		rk := ""
		proxy := ""
		if len(parts) > 1 {
			rk = parts[1]
		}
		if len(parts) > 2 {
			proxy = parts[2]
		}
		fullRegion := ipRegion(ip)
		country := topRegionLabel(ip)
		mergeStatInto(enrichedIPs, ip+"\x1f"+rk+"\x1f"+proxy+"\x1f"+fullRegion, st)
		mergeStatInto(regionsAgg, country+"\x1f"+rk+"\x1f"+proxy, st)
	}

	out.ChainFlow = buildChainFlow(chainsAgg, extraRules)
	out.Domains = buildAnalyticsRows(domainsAgg, mihomoAnalyticsMaxReturnRows)
	out.Rules = buildAnalyticsRows(rulesAgg, mihomoAnalyticsMaxReturnRows)
	out.Regions = buildAnalyticsRows(regionsAgg, mihomoAnalyticsMaxReturnRows)
	out.Clients = buildAnalyticsRows(clientsAgg, mihomoAnalyticsMaxReturnRows)
	out.IPs = buildAnalyticsRows(enrichedIPs, mihomoAnalyticsMaxReturnRows)
	return out
}
