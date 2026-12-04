package gateway

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type wolDeviceStatus struct {
	State     string `json:"state"` // online | offline | unknown
	Port      int    `json:"port,omitempty"`
	LatencyMS int64  `json:"latency_ms,omitempty"`
	CheckedAt string `json:"checked_at"`
}

type arpNeighbor struct {
	IP        string `json:"ip"`
	MAC       string `json:"mac"`
	Interface string `json:"interface,omitempty"`
}

func buildWOLMagicPacket(macStr string) ([]byte, error) {
	hw, err := net.ParseMAC(strings.TrimSpace(macStr))
	if err != nil || len(hw) != 6 {
		return nil, errors.New("WOL 网卡 MAC 地址格式无效，示例：AA:BB:CC:DD:EE:FF")
	}
	packet := make([]byte, 102)
	for i := 0; i < 6; i++ {
		packet[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(packet[6+i*6:], hw)
	}
	return packet, nil
}

func normalizeWOLMAC(macStr string) string {
	hw, err := net.ParseMAC(strings.TrimSpace(macStr))
	if err != nil || len(hw) != 6 {
		return strings.ToUpper(strings.TrimSpace(macStr))
	}
	return strings.ToUpper(hw.String())
}

func normalizeWOLBroadcast(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "255.255.255.255:9", nil
	}
	host := trimmed
	portStr := "9"
	if strings.Contains(trimmed, ":") {
		h, p, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", errors.New("WOL 广播地址格式无效，示例：192.168.1.255 或 192.168.1.255:9")
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strings.TrimSpace(h) == "" {
			return "", errors.New("WOL 广播端口须在 1–65535 之间")
		}
		host = strings.TrimSpace(h)
		portStr = p
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is4() || !(addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLoopback() || addr.String() == "255.255.255.255") {
		return "", errors.New("WOL 广播地址须为局域网 IPv4 地址（或 255.255.255.255）")
	}
	return net.JoinHostPort(addr.String(), portStr), nil
}

func sendWOLPacket(macStr, broadcast string) error {
	packet, err := buildWOLMagicPacket(macStr)
	if err != nil {
		return err
	}
	target, err := normalizeWOLBroadcast(broadcast)
	if err != nil {
		return err
	}
	conn, err := net.Dial("udp", target)
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write(packet)
	return err
}

func (a *Admin) wakeRoute(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg := a.store.Snapshot().Config
	var route Route
	found := false
	for _, item := range cfg.Routes {
		if item.ID == id {
			route = item
			found = true
			break
		}
	}
	if !found {
		apiError(w, 404, "未找到对应的反代路由")
		return
	}
	if strings.TrimSpace(route.WOLMAC) == "" {
		apiError(w, 400, "该反代路由未配置 WOL 网卡 MAC 地址")
		return
	}
	target, _ := normalizeWOLBroadcast(route.WOLBroadcast)
	if err := sendWOLPacket(route.WOLMAC, route.WOLBroadcast); err != nil {
		if a.logs != nil {
			a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: route.Name, OK: false, Message: err.Error()})
		}
		apiError(w, 500, "发送唤醒魔术包失败: "+err.Error())
		return
	}
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: route.Name, OK: true, Message: "已发送 WOL 魔术包至 " + route.WOLMAC + " (" + target + ")"})
	}
	jsonResponse(w, 200, map[string]any{
		"ok":        true,
		"route_id":  route.ID,
		"mac":       strings.TrimSpace(route.WOLMAC),
		"broadcast": target,
		"message":   "已发送局域网唤醒魔术包，正在等待主机上线",
	})
}

func generateAgentToken() string {
	return "gh_ag_" + strings.ToLower(rand.Text())
}

func normalizedWOLDeviceInput(d WOLDevice) WOLDevice {
	d.ID = strings.TrimSpace(d.ID)
	d.Name = strings.TrimSpace(d.Name)
	d.Icon = strings.TrimSpace(strings.ToLower(d.Icon))
	switch d.Icon {
	case "server", "desktop", "nas", "vm":
	default:
		d.Icon = "server"
	}
	d.MAC = normalizeWOLMAC(d.MAC)
	d.Broadcast = strings.TrimSpace(d.Broadcast)
	d.IP = strings.TrimSpace(d.IP)
	d.RouteID = strings.TrimSpace(d.RouteID)
	d.Notes = strings.TrimSpace(d.Notes)
	d.MonitorMode = strings.TrimSpace(strings.ToLower(d.MonitorMode))
	switch d.MonitorMode {
	case "agent", "probe":
	default:
		d.MonitorMode = "probe"
	}
	d.AgentToken = strings.TrimSpace(d.AgentToken)
	if d.ReportInterval == 0 {
		d.ReportInterval = 30
	}
	return d
}

func (a *Admin) listWOLDevices(w http.ResponseWriter, r *http.Request) {
	s := a.store.Snapshot()
	devices := s.Config.WOLDevices
	if devices == nil {
		devices = []WOLDevice{}
	}
	jsonResponse(w, 200, map[string]any{
		"devices":  devices,
		"revision": s.Revision,
	})
}

func (a *Admin) createWOLDevice(w http.ResponseWriter, r *http.Request) {
	var input WOLDevice
	if !decodeBody(w, r, &input) {
		return
	}
	device := normalizedWOLDeviceInput(input)
	if device.ID == "" {
		device.ID = "wol-" + rand.Text()
	}
	if device.AgentToken == "" {
		device.AgentToken = generateAgentToken()
	}

	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance != nil && a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请待重启完成后再修改设备")
		return
	}
	before := a.store.Snapshot()
	cfg, err := cloneConfig(before.Config)
	if err != nil {
		apiError(w, 500, "配置读取失败")
		return
	}
	cfg.WOLDevices = append(cfg.WOLDevices, device)
	if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, before.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	a.recordConfigSnapshot(before.Config, before.Revision, "新增 WOL 设备："+device.Name)
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "局域网唤醒", Target: device.Name, OK: true, Message: "已添加唤醒设备 " + device.MAC})
	}
	after := a.store.Snapshot()
	devices := after.Config.WOLDevices
	if devices == nil {
		devices = []WOLDevice{}
	}
	jsonResponse(w, 200, map[string]any{
		"device":   device,
		"devices":  devices,
		"revision": after.Revision,
	})
}

func (a *Admin) updateWOLDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var input WOLDevice
	if !decodeBody(w, r, &input) {
		return
	}
	device := normalizedWOLDeviceInput(input)
	device.ID = id

	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance != nil && a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请待重启完成后再修改设备")
		return
	}
	before := a.store.Snapshot()
	cfg, err := cloneConfig(before.Config)
	if err != nil {
		apiError(w, 500, "配置读取失败")
		return
	}
	idx := -1
	for i, item := range cfg.WOLDevices {
		if item.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		apiError(w, 404, "未找到对应的唤醒设备")
		return
	}
	if device.LastWokenAt == "" {
		device.LastWokenAt = cfg.WOLDevices[idx].LastWokenAt
	}
	if device.AgentToken == "" {
		device.AgentToken = cfg.WOLDevices[idx].AgentToken
	}
	if device.AgentToken == "" {
		device.AgentToken = generateAgentToken()
	}
	cfg.WOLDevices[idx] = device
	if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, before.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	a.recordConfigSnapshot(before.Config, before.Revision, "编辑 WOL 设备："+device.Name)
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "局域网唤醒", Target: device.Name, OK: true, Message: "已更新唤醒设备 " + device.MAC})
	}
	after := a.store.Snapshot()
	jsonResponse(w, 200, map[string]any{
		"device":   device,
		"devices":  after.Config.WOLDevices,
		"revision": after.Revision,
	})
}

func (a *Admin) deleteWOLDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance != nil && a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请待重启完成后再修改设备")
		return
	}
	before := a.store.Snapshot()
	cfg, err := cloneConfig(before.Config)
	if err != nil {
		apiError(w, 500, "配置读取失败")
		return
	}
	next := make([]WOLDevice, 0, len(cfg.WOLDevices))
	var removedName string
	for _, item := range cfg.WOLDevices {
		if item.ID == id {
			removedName = item.Name
			continue
		}
		next = append(next, item)
	}
	if removedName == "" {
		apiError(w, 404, "未找到对应的唤醒设备")
		return
	}
	cfg.WOLDevices = next
	if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, before.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	a.recordConfigSnapshot(before.Config, before.Revision, "删除 WOL 设备："+removedName)
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "局域网唤醒", Target: removedName, OK: true, Message: "已删除唤醒设备"})
	}
	after := a.store.Snapshot()
	devices := after.Config.WOLDevices
	if devices == nil {
		devices = []WOLDevice{}
	}
	jsonResponse(w, 200, map[string]any{
		"ok":       true,
		"devices":  devices,
		"revision": after.Revision,
	})
}

func (a *Admin) wakeWOLDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cfg := a.store.Snapshot().Config
	var device WOLDevice
	found := false
	for _, item := range cfg.WOLDevices {
		if item.ID == id {
			device = item
			found = true
			break
		}
	}
	if !found {
		apiError(w, 404, "未找到对应的唤醒设备")
		return
	}
	target, _ := normalizeWOLBroadcast(device.Broadcast)
	if err := sendWOLPacket(device.MAC, device.Broadcast); err != nil {
		if a.logs != nil {
			a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: device.Name, OK: false, Message: err.Error()})
		}
		apiError(w, 500, "发送唤醒魔术包失败: "+err.Error())
		return
	}
	wokenAt := time.Now().UTC().Format(time.RFC3339)
	a.updateMu.Lock()
	snap := a.store.Snapshot()
	if updatedCfg, err := cloneConfig(snap.Config); err == nil {
		for i := range updatedCfg.WOLDevices {
			if updatedCfg.WOLDevices[i].ID == id {
				updatedCfg.WOLDevices[i].LastWokenAt = wokenAt
				_ = a.store.UpdateAllCredentials(updatedCfg, nil, nil, nil, nil, nil, nil, nil, nil, snap.Revision)
				break
			}
		}
	}
	a.updateMu.Unlock()

	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "网络唤醒", Target: device.Name, OK: true, Message: "已发送 WOL 魔术包至 " + device.MAC + " (" + target + ")"})
	}
	jsonResponse(w, 200, map[string]any{
		"ok":            true,
		"id":            device.ID,
		"mac":           device.MAC,
		"broadcast":     target,
		"last_woken_at": wokenAt,
		"message":       "已发送局域网唤醒魔术包至 " + device.Name,
	})
}

func probeWOLDevice(ctx context.Context, d WOLDevice) wolDeviceStatus {
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	ipStr := strings.TrimSpace(d.IP)
	if ipStr == "" {
		return wolDeviceStatus{State: "unknown", CheckedAt: checkedAt}
	}
	ports := []int{22, 80, 443, 445, 3389, 8006}
	timeout := 1 * time.Second
	if d.ProbePort > 0 {
		ports = []int{d.ProbePort}
		timeout = 1500 * time.Millisecond
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type probeRes struct {
		port    int
		latency int64
	}
	hit := make(chan probeRes, len(ports))
	var wg sync.WaitGroup
	dialer := net.Dialer{Timeout: timeout}
	for _, p := range ports {
		wg.Add(1)
		go func(port int) {
			defer wg.Done()
			start := time.Now()
			conn, err := dialer.DialContext(probeCtx, "tcp", net.JoinHostPort(ipStr, strconv.Itoa(port)))
			if err == nil {
				_ = conn.Close()
				select {
				case hit <- probeRes{port: port, latency: max(1, time.Since(start).Milliseconds())}:
				default:
				}
			}
		}(p)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case res := <-hit:
		cancel()
		return wolDeviceStatus{State: "online", Port: res.port, LatencyMS: res.latency, CheckedAt: checkedAt}
	case <-done:
		select {
		case res := <-hit:
			return wolDeviceStatus{State: "online", Port: res.port, LatencyMS: res.latency, CheckedAt: checkedAt}
		default:
			return wolDeviceStatus{State: "offline", Port: d.ProbePort, CheckedAt: checkedAt}
		}
	case <-probeCtx.Done():
		return wolDeviceStatus{State: "offline", Port: d.ProbePort, CheckedAt: checkedAt}
	}
}

func (a *Admin) wolDeviceStatuses(w http.ResponseWriter, r *http.Request) {
	devices := a.store.Snapshot().Config.WOLDevices
	statuses := make(map[string]wolDeviceStatus, len(devices))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, dev := range devices {
		wg.Add(1)
		go func(d WOLDevice) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			st := probeWOLDevice(r.Context(), d)
			mu.Lock()
			statuses[d.ID] = st
			mu.Unlock()
		}(dev)
	}
	wg.Wait()
	if a.hostMonitor != nil {
		now := time.Now().UTC()
		for _, dev := range devices {
			if st, ok := statuses[dev.ID]; ok {
				a.hostMonitor.ObserveProbe(dev, st, now)
			}
		}
	}
	jsonResponse(w, 200, map[string]any{
		"statuses": statuses,
	})
}

func isValidLANNeighborIP(raw string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	return addr.Is4() && (addr.IsPrivate() || addr.IsLinkLocalUnicast())
}

func parseProcNetARP(raw string) []arpNeighbor {
	lines := strings.Split(raw, "\n")
	seen := map[string]bool{}
	var out []arpNeighbor
	for i, line := range lines {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		ip, flags, mac, iface := fields[0], fields[2], fields[3], fields[5]
		if flags == "0x0" || mac == "00:00:00:00:00:00" || !isValidLANNeighborIP(ip) {
			continue
		}
		if _, err := buildWOLMagicPacket(mac); err != nil {
			continue
		}
		normMAC := normalizeWOLMAC(mac)
		if seen[normMAC] {
			continue
		}
		seen[normMAC] = true
		out = append(out, arpNeighbor{IP: ip, MAC: normMAC, Interface: iface})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out
}

var darwinARPLineRe = regexp.MustCompile(`\((\d+\.\d+\.\d+\.\d+)\)\s+at\s+([0-9a-fA-F:]+)(?:\s+on\s+(\S+))?`)

func normalizeShortHexMAC(mac string) string {
	parts := strings.Split(strings.TrimSpace(mac), ":")
	if len(parts) != 6 {
		return mac
	}
	for i, p := range parts {
		if len(p) == 1 {
			parts[i] = "0" + p
		}
	}
	return strings.Join(parts, ":")
}

func parseARPCommandOutput(raw string) []arpNeighbor {
	seen := map[string]bool{}
	var out []arpNeighbor
	for _, line := range strings.Split(raw, "\n") {
		m := darwinARPLineRe.FindStringSubmatch(line)
		if len(m) < 3 {
			continue
		}
		ip, mac := m[1], normalizeShortHexMAC(m[2])
		iface := ""
		if len(m) > 3 {
			iface = m[3]
		}
		if !isValidLANNeighborIP(ip) {
			continue
		}
		if _, err := buildWOLMagicPacket(mac); err != nil {
			continue
		}
		normMAC := normalizeWOLMAC(mac)
		if normMAC == "FF:FF:FF:FF:FF:FF" || seen[normMAC] {
			continue
		}
		seen[normMAC] = true
		out = append(out, arpNeighbor{IP: ip, MAC: normMAC, Interface: iface})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out
}

func discoverARPNeighbors(ctx context.Context) []arpNeighbor {
	if data, err := os.ReadFile("/proc/net/arp"); err == nil {
		return parseProcNetARP(string(data))
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "arp", "-an").Output()
	if err != nil {
		return []arpNeighbor{}
	}
	res := parseARPCommandOutput(string(out))
	if res == nil {
		return []arpNeighbor{}
	}
	return res
}

func (a *Admin) listARPNeighbors(w http.ResponseWriter, r *http.Request) {
	neighbors := discoverARPNeighbors(r.Context())
	if neighbors == nil {
		neighbors = []arpNeighbor{}
	}
	jsonResponse(w, 200, map[string]any{
		"neighbors": neighbors,
	})
}
