package gateway

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
)

const maxConfigSnapshots = 20

type ConfigSnapshot struct {
	ID        string    `json:"id"`
	Revision  int       `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	Reason    string    `json:"reason"`
	Summary   string    `json:"summary"`
	Config    Config    `json:"config"`
}

type configSnapshotMeta struct {
	ID        string    `json:"id"`
	Revision  int       `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	Reason    string    `json:"reason"`
	Summary   string    `json:"summary"`
}

type configDiffEntry struct {
	Section string `json:"section"`
	Summary string `json:"summary"`
}

type configDiffLine struct {
	Kind string `json:"kind"` // context | add | remove
	Text string `json:"text"`
}

func cloneConfig(cfg Config) (Config, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return Config{}, err
	}
	var out Config
	if err := json.Unmarshal(data, &out); err != nil {
		return Config{}, err
	}
	return out, nil
}

func summarizeConfigCounts(cfg Config) string {
	return fmt.Sprintf("%d 反代路由 · %d 端口转发 · %d 防火墙 · %d DDNS",
		len(cfg.Routes), len(cfg.Forwards), len(cfg.Firewalls), len(cfg.DDNS.Groups))
}

func (a *Admin) snapshotsPath() string {
	return a.store.paths.file("config-snapshots.json")
}

func (a *Admin) readConfigSnapshots() []ConfigSnapshot {
	if a == nil || a.store == nil {
		return nil
	}
	data, err := os.ReadFile(a.snapshotsPath())
	if err != nil {
		return nil
	}
	var list []ConfigSnapshot
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

func (a *Admin) writeConfigSnapshots(list []ConfigSnapshot) error {
	if len(list) > maxConfigSnapshots {
		list = list[:maxConfigSnapshots]
	}
	return writeJSON(a.snapshotsPath(), list)
}

func (a *Admin) recordConfigSnapshot(cfg Config, revision int, reason string) {
	if a == nil || a.store == nil {
		return
	}
	cloned, err := cloneConfig(cfg)
	if err != nil {
		return
	}
	snap := ConfigSnapshot{
		ID:        rand.Text(),
		Revision:  revision,
		CreatedAt: time.Now().UTC(),
		Reason:    reason,
		Summary:   summarizeConfigCounts(cloned),
		Config:    cloned,
	}
	list := append([]ConfigSnapshot{snap}, a.readConfigSnapshots()...)
	_ = a.writeConfigSnapshots(list)
}

func sameJSONValue(a, b any) bool {
	ba, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ba) == string(bb)
}

func diffNamedSection[T any](section string, oldItems, newItems []T, idFn func(T) string, nameFn func(T) string) []configDiffEntry {
	oldMap := make(map[string]T, len(oldItems))
	newMap := make(map[string]T, len(newItems))
	for _, it := range oldItems {
		oldMap[idFn(it)] = it
	}
	for _, it := range newItems {
		newMap[idFn(it)] = it
	}
	var added, removed, modified []string
	for k, it := range oldMap {
		if _, ok := newMap[k]; !ok {
			removed = append(removed, nameFn(it))
		}
	}
	for k, it := range newMap {
		prev, ok := oldMap[k]
		if !ok {
			added = append(added, nameFn(it))
			continue
		}
		if !sameJSONValue(prev, it) {
			modified = append(modified, nameFn(it))
		}
	}
	slices.Sort(added)
	slices.Sort(removed)
	slices.Sort(modified)
	var out []configDiffEntry
	if len(added) > 0 {
		out = append(out, configDiffEntry{Section: section, Summary: "回滚后将恢复：" + strings.Join(added, "、")})
	}
	if len(removed) > 0 {
		out = append(out, configDiffEntry{Section: section, Summary: "回滚后将移除新增项：" + strings.Join(removed, "、")})
	}
	if len(modified) > 0 {
		out = append(out, configDiffEntry{Section: section, Summary: "字段变化：" + strings.Join(modified, "、")})
	}
	return out
}

func lineDiffJSON(current, target Config) []configDiffLine {
	curRaw, _ := json.MarshalIndent(current, "", "  ")
	tgtRaw, _ := json.MarshalIndent(target, "", "  ")
	curLines := strings.Split(string(curRaw), "\n")
	tgtLines := strings.Split(string(tgtRaw), "\n")
	n, m := len(curLines), len(tgtLines)
	// Fallback to compact summary when configs are unexpectedly huge to avoid O(n*m) memory spikes.
	if n > 1200 || m > 1200 {
		var lines []configDiffLine
		for _, l := range curLines {
			lines = append(lines, configDiffLine{Kind: "remove", Text: "- " + l})
		}
		for _, l := range tgtLines {
			lines = append(lines, configDiffLine{Kind: "add", Text: "+ " + l})
		}
		return lines
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if curLines[i] == tgtLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var all []configDiffLine
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && curLines[i] == tgtLines[j] {
			all = append(all, configDiffLine{Kind: "context", Text: "  " + curLines[i]})
			i++
			j++
		} else if i < n && (j == m || dp[i+1][j] >= dp[i][j+1]) {
			all = append(all, configDiffLine{Kind: "remove", Text: "- " + curLines[i]})
			i++
		} else {
			all = append(all, configDiffLine{Kind: "add", Text: "+ " + tgtLines[j]})
			j++
		}
	}
	// Keep context lines right around changes so the diff stays concise and readable.
	keep := make([]bool, len(all))
	hasChange := false
	for idx, item := range all {
		if item.Kind != "context" {
			hasChange = true
			for k := max(0, idx-2); k <= min(len(all)-1, idx+2); k++ {
				keep[k] = true
			}
		}
	}
	if !hasChange {
		return nil
	}
	var out []configDiffLine
	skipping := false
	for idx, item := range all {
		if keep[idx] {
			out = append(out, item)
			skipping = false
		} else if !skipping {
			out = append(out, configDiffLine{Kind: "context", Text: "  ..."})
			skipping = true
		}
	}
	return out
}

func buildConfigDiff(current, target Config) ([]configDiffEntry, []configDiffLine) {
	var changes []configDiffEntry
	changes = append(changes, diffNamedSection("反代路由", current.Routes, target.Routes,
		func(r Route) string { return routeKey(r) },
		func(r Route) string {
			if r.Name != "" {
				return r.Name + " (" + r.Host + ")"
			}
			return r.Host
		})...)
	changes = append(changes, diffNamedSection("反代组", current.Groups, target.Groups,
		func(g ProxyGroup) string { return g.ID },
		func(g ProxyGroup) string { return g.Name })...)
	changes = append(changes, diffNamedSection("端口转发", current.Forwards, target.Forwards,
		func(f PortForward) string { return f.ID },
		func(f PortForward) string {
			return fmt.Sprintf("%s :%d", strings.ToUpper(f.Protocol), f.ListenPort)
		})...)
	changes = append(changes, diffNamedSection("防火墙", current.Firewalls, target.Firewalls,
		func(f Firewall) string { return f.ID },
		func(f Firewall) string { return f.Name })...)
	changes = append(changes, diffNamedSection("DDNS 分组", current.DDNS.Groups, target.DDNS.Groups,
		func(g DDNSGroup) string { return g.ID },
		func(g DDNSGroup) string { return g.Name })...)
	changes = append(changes, diffNamedSection("SSL 证书", current.ACME.Requests, target.ACME.Requests,
		func(c CertificateRequest) string { return c.ID },
		func(c CertificateRequest) string { return strings.Join(c.Domains, ",") })...)
	if !sameJSONValue(current.Subscriptions, target.Subscriptions) {
		changes = append(changes, configDiffEntry{Section: "IP 订阅列表", Summary: "订阅配置存在差异"})
	}
	if !sameJSONValue(current.ServiceHealth, target.ServiceHealth) {
		changes = append(changes, configDiffEntry{Section: "健康检查策略", Summary: "探测周期或告警延迟存在差异"})
	}
	if !sameJSONValue(current.TrustedProxies, target.TrustedProxies) {
		changes = append(changes, configDiffEntry{Section: "可信代理", Summary: "可信代理 CIDR 配置存在差异"})
	}
	if !sameJSONValue(current.LogRetention, target.LogRetention) {
		changes = append(changes, configDiffEntry{Section: "日志保留策略", Summary: "日志保留规则存在差异"})
	}
	if !sameJSONValue(current.AdminAccess, target.AdminAccess) {
		changes = append(changes, configDiffEntry{Section: "管理访问策略", Summary: "管理入口访问限制存在差异"})
	}
	if len(changes) == 0 && !sameJSONValue(current, target) {
		changes = append(changes, configDiffEntry{Section: "其他配置", Summary: "仪表盘布局或基础字段存在差异"})
	}
	lines := lineDiffJSON(current, target)
	return changes, lines
}

func (a *Admin) listConfigSnapshots(w http.ResponseWriter, r *http.Request) {
	list := a.readConfigSnapshots()
	meta := make([]configSnapshotMeta, 0, len(list))
	for _, s := range list {
		meta = append(meta, configSnapshotMeta{
			ID:        s.ID,
			Revision:  s.Revision,
			CreatedAt: s.CreatedAt,
			Reason:    s.Reason,
			Summary:   s.Summary,
		})
	}
	jsonResponse(w, 200, meta)
}

func (a *Admin) diffConfigSnapshot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var target *ConfigSnapshot
	for _, s := range a.readConfigSnapshots() {
		if s.ID == id {
			copySnap := s
			target = &copySnap
			break
		}
	}
	if target == nil {
		apiError(w, 404, "未找到对应的配置快照")
		return
	}
	current := a.store.Snapshot()
	changes, lines := buildConfigDiff(current.Config, target.Config)
	jsonResponse(w, 200, map[string]any{
		"snapshot": configSnapshotMeta{
			ID:        target.ID,
			Revision:  target.Revision,
			CreatedAt: target.CreatedAt,
			Reason:    target.Reason,
			Summary:   target.Summary,
		},
		"current_revision": current.Revision,
		"identical":        len(changes) == 0,
		"changes":          changes,
		"lines":            lines,
	})
}

func (a *Admin) rollbackConfigSnapshot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var target *ConfigSnapshot
	for _, s := range a.readConfigSnapshots() {
		if s.ID == id {
			copySnap := s
			target = &copySnap
			break
		}
	}
	if target == nil {
		apiError(w, 404, "未找到对应的配置快照")
		return
	}

	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance != nil && a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请待重启完成后再回滚配置")
		return
	}
	cfg, err := cloneConfig(target.Config)
	if err != nil {
		apiError(w, 500, "快照解析失败")
		return
	}
	if err := Validate(cfg); err != nil {
		apiError(w, 400, "该快照配置已不满足当前校验要求："+err.Error())
		return
	}
	if wgPort := a.remoteHome.configuredPort(); wgPort > 0 {
		for _, f := range cfg.Forwards {
			if f.Protocol != "tcp" && f.ListenPort == wgPort {
				apiError(w, 400, "快照中的 UDP 转发端口与内置 WireGuard 端口冲突")
				return
			}
		}
	}
	if a.mihomo != nil {
		a.mihomo.mu.Lock()
		mCfg := a.mihomo.cfg
		mActive := mCfg.Enabled || a.mihomo.running
		a.mihomo.mu.Unlock()
		if mActive {
			if err := validateMihomoSettings(mCfg, cfg, a.adminPort); err != nil {
				apiError(w, 400, "与代理分流端口冲突: "+err.Error())
				return
			}
		}
	}
	prepared, err := a.proxy.prepareFirewalls(cfg)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}

	before := a.store.Snapshot()
	disabledAuthRoutes := make([]string, 0)
	for i := range cfg.Routes {
		if cfg.Routes[i].Auth.Enabled && before.RoutePasswordHashes[routeKey(cfg.Routes[i])] == "" {
			label := cfg.Routes[i].Name
			if label == "" {
				label = cfg.Routes[i].Host
			}
			disabledAuthRoutes = append(disabledAuthRoutes, label)
			cfg.Routes[i].Auth.Enabled = false
		}
	}
	if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, before.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	a.recordConfigSnapshot(before.Config, before.Revision, fmt.Sprintf("回滚至修订 #%d 前自动备份", target.Revision))

	if a.proxy.subscriptions != nil {
		a.proxy.subscriptions.Reload()
		a.proxy.subscriptions.Trigger("")
	}
	state := a.store.Snapshot()
	if a.logs != nil {
		_ = a.logs.Cleanup(time.Now())
		a.logs.Add(LogEntry{
			Category: "admin",
			Action:   "配置回滚",
			OK:       true,
			Message:  fmt.Sprintf("已将配置回滚至修订 #%d（%s）", target.Revision, target.CreatedAt.Local().Format("2006-01-02 15:04:05")),
		})
	}
	a.proxy.configurePrepared(state.Config, state.RoutePasswordHashes, prepared)
	if a.certs != nil {
		a.certs.Reload()
	}
	if a.jobs != nil {
		a.jobs.Trigger("ddns")
		a.jobs.Trigger("acme")
	}
	jsonResponse(w, 200, map[string]any{
		"ok":                      true,
		"revision":                state.Revision,
		"missing_route_passwords": disabledAuthRoutes,
	})
}
