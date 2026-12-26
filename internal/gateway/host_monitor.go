package gateway

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	hostMonitorHistoryFile  = "host-monitor-history.json"
	hostMonitorMaxSamples   = 360
	hostMonitorMaxSessions  = 2000
	hostMonitorDailyDays    = 365 * 5
	hostMonitorFlushGap     = 30 * time.Second
	hostMonitorMaxBuckets5m = 7 * 24 * 12   // 7 days @ 5m
	hostMonitorMaxBuckets30 = 30 * 24 * 2   // 30 days @ 30m
	hostMonitorMaxBuckets2h = 180 * 12      // 180 days @ 2h
)

type HostCPUStats struct {
	Model   string  `json:"model,omitempty"`
	Cores   int     `json:"cores,omitempty"`
	Threads int     `json:"threads,omitempty"`
	Usage   float64 `json:"usage"`
	FreqGHz float64 `json:"freq_ghz,omitempty"`
	TempC   float64 `json:"temp_c,omitempty"`
}

type HostGPUStats struct {
	Model       string  `json:"model,omitempty"`
	Usage       float64 `json:"usage"`
	VRAMUsedGB  float64 `json:"vram_used_gb,omitempty"`
	VRAMTotalGB float64 `json:"vram_total_gb,omitempty"`
	TempC       float64 `json:"temp_c,omitempty"`
	PowerW      float64 `json:"power_w,omitempty"`
}

type HostRAMStats struct {
	UsedGB  float64 `json:"used_gb"`
	TotalGB float64 `json:"total_gb"`
	Usage   float64 `json:"usage"`
	Spec    string  `json:"spec,omitempty"`
}

type HostDiskStats struct {
	Label   string  `json:"label"`
	Mount   string  `json:"mount,omitempty"`
	UsedGB  float64 `json:"used_gb"`
	TotalGB float64 `json:"total_gb"`
	Usage   float64 `json:"usage"`
}

type HostNetStats struct {
	RxMBps float64 `json:"rx_mbps"`
	TxMBps float64 `json:"tx_mbps"`
}

type HostMetricSample struct {
	TS        time.Time `json:"ts"`
	CPU       float64   `json:"cpu"`
	GPU       float64   `json:"gpu"`
	RAM       float64   `json:"ram"`
	CPUTempC  float64   `json:"cpu_temp_c,omitempty"`
	GPUTempC  float64   `json:"gpu_temp_c,omitempty"`
	GPUPowerW float64   `json:"gpu_power_w,omitempty"`
	RxMBps    float64   `json:"rx_mbps"`
	TxMBps    float64   `json:"tx_mbps"`
}

type HostMetricBucket struct {
	TS        time.Time `json:"ts"`
	Count     int       `json:"count"`
	CPU       float64   `json:"cpu"`
	CPUMax    float64   `json:"cpu_max"`
	GPU       float64   `json:"gpu"`
	GPUMax    float64   `json:"gpu_max"`
	RAM       float64   `json:"ram"`
	RAMMax    float64   `json:"ram_max"`
	CPUTempC  float64   `json:"cpu_temp_c,omitempty"`
	GPUTempC  float64   `json:"gpu_temp_c,omitempty"`
	GPUPowerW float64   `json:"gpu_power_w,omitempty"`
	RxMBps    float64   `json:"rx_mbps"`
	TxMBps    float64   `json:"tx_mbps"`
}

type HostPowerSession struct {
	ID          string    `json:"id,omitempty"`
	StartedAt   time.Time `json:"started_at"`
	EndedAt     time.Time `json:"ended_at,omitempty"`
	DurationSec int64     `json:"duration_sec"`
	Source      string    `json:"source,omitempty"` // wol | agent | probe | timeout
	Via         string    `json:"via"`
	Running     bool      `json:"running"`
	SampleCnt   int       `json:"sample_cnt,omitempty"`
	AvgCPU      float64   `json:"avg_cpu,omitempty"`
	MaxCPU      float64   `json:"max_cpu,omitempty"`
	MaxGPU      float64   `json:"max_gpu,omitempty"`
	MaxTempC    float64   `json:"max_temp_c,omitempty"`
	EstNetGB    float64   `json:"est_net_gb,omitempty"`
}

type HostDailyStat struct {
	Date          string  `json:"date"`
	OnlineSeconds int64   `json:"online_seconds"`
	BootCount     int     `json:"boot_count"`
	WOLBoots      int     `json:"wol_boots,omitempty"`
	CPUSum        float64 `json:"cpu_sum,omitempty"`
	GPUSum        float64 `json:"gpu_sum,omitempty"`
	MetricCnt     int     `json:"metric_cnt,omitempty"`
	MaxCPU        float64 `json:"max_cpu,omitempty"`
	MaxGPU        float64 `json:"max_gpu,omitempty"`
}

type HostAgentReport struct {
	Event         string          `json:"event,omitempty"`
	Hostname      string          `json:"hostname,omitempty"`
	OS            string          `json:"os,omitempty"`
	AgentVersion  string          `json:"agent_version,omitempty"`
	IP            string          `json:"ip,omitempty"`
	MAC           string          `json:"mac,omitempty"`
	BootTime      string          `json:"boot_time,omitempty"`
	UptimeSeconds int64           `json:"uptime_seconds,omitempty"`
	CPU           HostCPUStats    `json:"cpu"`
	GPU           HostGPUStats    `json:"gpu"`
	RAM           HostRAMStats    `json:"ram"`
	Disks         []HostDiskStats `json:"disks,omitempty"`
	Net           HostNetStats    `json:"net"`
}

type hostMonitorRecord struct {
	Online         bool                     `json:"online"`
	State          string                   `json:"state"`
	Source         string                   `json:"source,omitempty"`
	LastSeen       time.Time                `json:"last_seen,omitempty"`
	ProbeLatencyMS int64                    `json:"probe_latency_ms,omitempty"`
	ProbePort      int                      `json:"probe_port,omitempty"`
	Hostname       string                   `json:"hostname,omitempty"`
	OS             string                   `json:"os,omitempty"`
	AgentVersion   string                   `json:"agent_version,omitempty"`
	ReportedIP     string                   `json:"reported_ip,omitempty"`
	BootTime       time.Time                `json:"boot_time,omitempty"`
	UptimeSeconds  int64                    `json:"uptime_seconds,omitempty"`
	CPU            HostCPUStats             `json:"cpu"`
	GPU            HostGPUStats             `json:"gpu"`
	RAM            HostRAMStats             `json:"ram"`
	Disks          []HostDiskStats          `json:"disks,omitempty"`
	Net            HostNetStats             `json:"net"`
	Samples        []HostMetricSample       `json:"samples,omitempty"`
	Buckets5m      []HostMetricBucket       `json:"buckets_5m,omitempty"`
	Buckets30m     []HostMetricBucket       `json:"buckets_30m,omitempty"`
	Buckets2h      []HostMetricBucket       `json:"buckets_2h,omitempty"`
	Sessions       []HostPowerSession       `json:"sessions,omitempty"`
	Daily          map[string]HostDailyStat `json:"daily,omitempty"`
}

type HostDailyBar struct {
	Date          string  `json:"date"`
	Label         string  `json:"label"`
	OnlineSeconds int64   `json:"online_seconds"`
	Hours         float64 `json:"hours"`
	BootCount     int     `json:"boot_count"`
}

type HostTelemetryView struct {
	HostID         string             `json:"host_id"`
	Online         bool               `json:"online"`
	State          string             `json:"state"` // online | offline | unknown
	Source         string             `json:"source"`
	LastSeen       string             `json:"last_seen,omitempty"`
	HeartbeatAgo   int64              `json:"heartbeat_ago_sec"`
	ProbeLatencyMS int64              `json:"probe_latency_ms,omitempty"`
	ProbePort      int                `json:"probe_port,omitempty"`
	Hostname       string             `json:"hostname,omitempty"`
	OS             string             `json:"os,omitempty"`
	AgentVersion   string             `json:"agent_version,omitempty"`
	ReportedIP     string             `json:"reported_ip,omitempty"`
	BootTime       string             `json:"boot_time,omitempty"`
	UptimeSeconds  int64              `json:"uptime_seconds"`
	TodayOnlineSec int64              `json:"today_online_sec"`
	TodayBoots     int                `json:"today_boots"`
	WeekOnlineSec  int64              `json:"week_online_sec"`
	WeekBoots      int                `json:"week_boots"`
	Bars7d         []HostDailyBar           `json:"bars_7d"`
	Bars30d        []HostDailyBar           `json:"bars_30d"`
	Daily          map[string]HostDailyStat `json:"daily,omitempty"`
	CPU            HostCPUStats             `json:"cpu"`
	GPU            HostGPUStats       `json:"gpu"`
	RAM            HostRAMStats       `json:"ram"`
	Disks          []HostDiskStats    `json:"disks"`
	Net            HostNetStats       `json:"net"`
	Samples        []HostMetricSample `json:"samples"`
	Sessions       []HostPowerSession `json:"sessions"`
}

type hostMonitorStore struct {
	mu        sync.Mutex
	store     *Store
	records   map[string]*hostMonitorRecord
	loaded    bool
	dirty     bool
	lastFlush time.Time
}

type hostPowerTransition struct {
	Device WOLDevice
	Online bool
	Reason string
	At     time.Time
}

func newHostMonitorStore(store *Store) *hostMonitorStore {
	return &hostMonitorStore{
		store:   store,
		records: map[string]*hostMonitorRecord{},
	}
}

func hostAgentTimeout(dev WOLDevice) time.Duration {
	interval := dev.ReportInterval
	if interval <= 0 {
		interval = 30
	}
	timeout := time.Duration(interval*3) * time.Second
	if timeout < 90*time.Second {
		timeout = 90 * time.Second
	}
	return timeout
}

func (m *hostMonitorStore) loadLocked() {
	if m.loaded {
		return
	}
	m.loaded = true
	if m.store == nil {
		return
	}
	f, err := os.Open(m.store.paths.file(hostMonitorHistoryFile))
	if err != nil {
		return
	}
	defer f.Close()
	var saved map[string]*hostMonitorRecord
	if json.NewDecoder(io.LimitReader(f, 24<<20)).Decode(&saved) == nil && saved != nil {
		for k, rec := range saved {
			if rec == nil {
				continue
			}
			if rec.Daily == nil {
				rec.Daily = map[string]HostDailyStat{}
			}
			m.records[k] = rec
		}
	}
}

func (m *hostMonitorStore) getOrCreateLocked(id string) *hostMonitorRecord {
	m.loadLocked()
	rec, ok := m.records[id]
	if !ok || rec == nil {
		rec = &hostMonitorRecord{
			State: "unknown",
			Daily: map[string]HostDailyStat{},
		}
		m.records[id] = rec
	}
	if rec.Daily == nil {
		rec.Daily = map[string]HostDailyStat{}
	}
	return rec
}

func (m *hostMonitorStore) flushIfNeeded(force bool, validIDs map[string]bool, now time.Time) {
	if m.store == nil {
		return
	}
	m.mu.Lock()
	if !m.dirty || (!force && !m.lastFlush.IsZero() && now.Sub(m.lastFlush) < hostMonitorFlushGap) {
		m.mu.Unlock()
		return
	}
	if len(validIDs) > 0 {
		for id := range m.records {
			if !validIDs[id] {
				delete(m.records, id)
			}
		}
	}
	raw, err := json.Marshal(m.records)
	if err == nil {
		m.dirty = false
		m.lastFlush = now
	}
	m.mu.Unlock()
	if err != nil {
		return
	}
	if err := atomicWrite(m.store.paths.file(hostMonitorHistoryFile), raw); err != nil {
		m.mu.Lock()
		m.dirty = true
		m.mu.Unlock()
	}
}

func pruneHostDailyLocked(rec *hostMonitorRecord, now time.Time) {
	if len(rec.Daily) == 0 {
		return
	}
	cutoff := now.Local().AddDate(0, 0, -hostMonitorDailyDays).Format("2006-01-02")
	for day := range rec.Daily {
		if day < cutoff {
			delete(rec.Daily, day)
		}
	}
}

func parseAgentBootTime(rep HostAgentReport, now time.Time) time.Time {
	if s := strings.TrimSpace(rep.BootTime); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			if !t.After(now.Add(2*time.Minute)) && now.Sub(t) < 365*24*time.Hour {
				return t.UTC()
			}
		}
	}
	if rep.UptimeSeconds > 0 && rep.UptimeSeconds < 365*86400 {
		return now.Add(-time.Duration(rep.UptimeSeconds) * time.Second).UTC()
	}
	return now.UTC()
}

func resolveWakeAttribution(dev WOLDevice, bootAt time.Time) string {
	if s := strings.TrimSpace(dev.LastWokenAt); s != "" {
		if woken, err := time.Parse(time.RFC3339, s); err == nil {
			diff := bootAt.Sub(woken)
			if diff >= -90*time.Second && diff <= 6*time.Minute {
				return "经 GateHome WOL 唤醒开机"
			}
		}
	}
	return "Windows 小软件 · 开机自动汇报"
}

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func addDailyOnlineSecondsLocked(rec *hostMonitorRecord, now time.Time, deltaSec int64, newBoot bool, isWOL bool) {
	dayKey := now.Local().Format("2006-01-02")
	stat := rec.Daily[dayKey]
	stat.Date = dayKey
	if deltaSec > 0 {
		stat.OnlineSeconds += deltaSec
		if stat.OnlineSeconds > 86400 {
			stat.OnlineSeconds = 86400
		}
	}
	if newBoot {
		stat.BootCount++
		if isWOL {
			stat.WOLBoots++
		}
	}
	rec.Daily[dayKey] = stat
	pruneHostDailyLocked(rec, now)
}

func (m *hostMonitorStore) reconcileTimeoutsLocked(devices []WOLDevice, now time.Time) []hostPowerTransition {
	m.loadLocked()
	var transitions []hostPowerTransition
	for _, dev := range devices {
		rec, ok := m.records[dev.ID]
		if !ok || rec == nil {
			continue
		}
		if rec.Online && rec.Source == "agent" && !rec.LastSeen.IsZero() && now.Sub(rec.LastSeen) > hostAgentTimeout(dev) {
			rec.Online = false
			rec.State = "offline"
			if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
				endedAt := rec.LastSeen
				rec.Sessions[0].Running = false
				rec.Sessions[0].EndedAt = endedAt
				if rec.Sessions[0].Source == "" || rec.Sessions[0].Source == "agent" {
					rec.Sessions[0].Source = "timeout"
				}
				if dur := int64(endedAt.Sub(rec.Sessions[0].StartedAt).Seconds()); dur > rec.Sessions[0].DurationSec {
					rec.Sessions[0].DurationSec = dur
				}
			}
			m.dirty = true
			transitions = append(transitions, hostPowerTransition{
				Device: dev,
				Online: false,
				Reason: "汇报超时离线（已关机或休眠）",
				At:     now,
			})
		}
	}
	return transitions
}

func (m *hostMonitorStore) RecordAgentOffline(dev WOLDevice, now time.Time) bool {
	now = now.UTC()
	m.mu.Lock()
	m.loadLocked()
	rec := m.records[dev.ID]
	if rec == nil || !rec.Online {
		m.mu.Unlock()
		return false
	}
	if !rec.LastSeen.IsZero() && now.After(rec.LastSeen) {
		delta := now.Sub(rec.LastSeen)
		maxDelta := hostAgentTimeout(dev)
		if delta > maxDelta {
			delta = maxDelta
		}
		addDailyOnlineSecondsLocked(rec, now, int64(delta.Seconds()), false, false)
	}
	if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
		rec.Sessions[0].Running = false
		rec.Sessions[0].EndedAt = now
		if dur := int64(now.Sub(rec.Sessions[0].StartedAt).Seconds()); dur > rec.Sessions[0].DurationSec {
			rec.Sessions[0].DurationSec = dur
		}
	}
	rec.Online = false
	rec.State = "offline"
	rec.LastSeen = now
	m.dirty = true
	m.mu.Unlock()

	m.flushIfNeeded(true, nil, now)
	return true
}

func (m *hostMonitorStore) RecordAgentReport(dev WOLDevice, rep HostAgentReport, now time.Time) (powerChanged bool, becameOnline bool) {
	now = now.UTC()
	m.mu.Lock()
	m.reconcileTimeoutsLocked([]WOLDevice{dev}, now)
	rec := m.getOrCreateLocked(dev.ID)

	bootAt := parseAgentBootTime(rep, now)
	wasOnline := rec.Online && rec.Source == "agent"
	newBoot := !wasOnline || len(rec.Sessions) == 0 || !rec.Sessions[0].Running
	if !newBoot && !rec.BootTime.IsZero() {
		diff := bootAt.Sub(rec.BootTime)
		if diff < 0 {
			diff = -diff
		}
		if diff > 90*time.Second {
			newBoot = true
			if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
				endedAt := rec.LastSeen
				if endedAt.IsZero() {
					endedAt = now
				}
				rec.Sessions[0].Running = false
				rec.Sessions[0].EndedAt = endedAt
				if dur := int64(endedAt.Sub(rec.Sessions[0].StartedAt).Seconds()); dur > rec.Sessions[0].DurationSec {
					rec.Sessions[0].DurationSec = dur
				}
			}
		}
	}

	fastStartupResume := newBoot && len(rec.Sessions) > 0 && !rec.Sessions[0].Running && !rec.Sessions[0].EndedAt.IsZero() && !bootAt.After(rec.Sessions[0].EndedAt)

	var deltaSec int64
	if wasOnline && !newBoot && !rec.LastSeen.IsZero() && now.After(rec.LastSeen) {
		delta := now.Sub(rec.LastSeen)
		maxDelta := hostAgentTimeout(dev)
		if delta > maxDelta {
			delta = maxDelta
		}
		deltaSec = int64(delta.Seconds())
	} else if newBoot && !fastStartupResume {
		if rep.UptimeSeconds > 0 && rep.UptimeSeconds <= 180 {
			deltaSec = rep.UptimeSeconds
		}
	}

	isWOLBoot := false
	if newBoot {
		var sessionStart time.Time
		var dur int64
		var via string
		if fastStartupResume {
			sessionStart = now
			dur = 0
			via = resolveWakeAttribution(dev, now)
		} else {
			sessionStart = bootAt
			dur = rep.UptimeSeconds
			if dur <= 0 {
				dur = int64(now.Sub(bootAt).Seconds())
			}
			if dur < 0 {
				dur = 0
			}
			via = resolveWakeAttribution(dev, bootAt)
		}
		src := "agent"
		if strings.Contains(via, "WOL") {
			src = "wol"
			isWOLBoot = true
		}
		session := HostPowerSession{
			ID:          "sess-" + rand.Text(),
			StartedAt:   sessionStart,
			DurationSec: dur,
			Source:      src,
			Via:         via,
			Running:     true,
		}
		rec.Sessions = append([]HostPowerSession{session}, rec.Sessions...)
		if len(rec.Sessions) > hostMonitorMaxSessions {
			rec.Sessions = rec.Sessions[:hostMonitorMaxSessions]
		}
	} else if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
		dur := int64(now.Sub(rec.Sessions[0].StartedAt).Seconds())
		if dur > rec.Sessions[0].DurationSec {
			rec.Sessions[0].DurationSec = dur
		}
	}

	addDailyOnlineSecondsLocked(rec, now, deltaSec, newBoot, isWOLBoot)

	ramUsage := clampPercent(rep.RAM.Usage)
	if ramUsage == 0 && rep.RAM.TotalGB > 0 && rep.RAM.UsedGB > 0 {
		ramUsage = clampPercent(rep.RAM.UsedGB / rep.RAM.TotalGB * 100)
	}
	rep.RAM.Usage = ramUsage
	rep.CPU.Usage = clampPercent(rep.CPU.Usage)
	rep.GPU.Usage = clampPercent(rep.GPU.Usage)

	rec.Online = true
	rec.State = "online"
	rec.Source = "agent"
	rec.LastSeen = now
	if h := strings.TrimSpace(rep.Hostname); h != "" {
		rec.Hostname = h
	}
	if o := strings.TrimSpace(rep.OS); o != "" {
		rec.OS = o
	}
	if v := strings.TrimSpace(rep.AgentVersion); v != "" {
		rec.AgentVersion = v
	}
	if ip := strings.TrimSpace(rep.IP); ip != "" {
		rec.ReportedIP = ip
	}
	rec.BootTime = bootAt
	if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
		rec.UptimeSeconds = rec.Sessions[0].DurationSec
	} else if rep.UptimeSeconds > 0 {
		rec.UptimeSeconds = rep.UptimeSeconds
	} else {
		rec.UptimeSeconds = int64(now.Sub(bootAt).Seconds())
	}
	rec.CPU = rep.CPU
	rec.GPU = rep.GPU
	rec.RAM = rep.RAM
	if rep.Disks != nil {
		rec.Disks = slices.Clone(rep.Disks)
	}
	rec.Net = rep.Net

	sample := HostMetricSample{
		TS:        now,
		CPU:       rep.CPU.Usage,
		GPU:       rep.GPU.Usage,
		RAM:       rep.RAM.Usage,
		CPUTempC:  rep.CPU.TempC,
		GPUTempC:  rep.GPU.TempC,
		GPUPowerW: rep.GPU.PowerW,
		RxMBps:    rep.Net.RxMBps,
		TxMBps:    rep.Net.TxMBps,
	}
	rec.Samples = append(rec.Samples, sample)
	if len(rec.Samples) > hostMonitorMaxSamples {
		rec.Samples = rec.Samples[len(rec.Samples)-hostMonitorMaxSamples:]
	}
	recordMetricRollupsLocked(rec, sample, deltaSec)

	powerChanged = !wasOnline
	becameOnline = !wasOnline
	m.dirty = true
	m.mu.Unlock()

	m.flushIfNeeded(powerChanged, nil, now)
	return powerChanged, becameOnline
}

func (m *hostMonitorStore) ObserveProbe(dev WOLDevice, st wolDeviceStatus, now time.Time) *hostPowerTransition {
	now = now.UTC()
	m.mu.Lock()
	rec := m.getOrCreateLocked(dev.ID)

	// Do not override active agent telemetry with simple TCP probe state.
	if rec.Source == "agent" && !rec.LastSeen.IsZero() && now.Sub(rec.LastSeen) <= hostAgentTimeout(dev) {
		rec.ProbeLatencyMS = st.LatencyMS
		rec.ProbePort = st.Port
		m.mu.Unlock()
		return nil
	}

	wasOnline := rec.Online
	rec.ProbeLatencyMS = st.LatencyMS
	rec.ProbePort = st.Port

	var transition *hostPowerTransition
	switch st.State {
	case "online":
		var deltaSec int64
		if wasOnline && !rec.LastSeen.IsZero() && now.After(rec.LastSeen) {
			delta := now.Sub(rec.LastSeen)
			if delta > 180*time.Second {
				delta = 180 * time.Second
			}
			deltaSec = int64(delta.Seconds())
		}
		newSession := !wasOnline || len(rec.Sessions) == 0 || !rec.Sessions[0].Running
		isWOLProbe := false
		if newSession {
			via := "TCP 端口探活上线"
			src := "probe"
			if s := strings.TrimSpace(dev.LastWokenAt); s != "" {
				if woken, err := time.Parse(time.RFC3339, s); err == nil && now.Sub(woken) <= 6*time.Minute && now.Sub(woken) >= -30*time.Second {
					via = "经 GateHome WOL 唤醒上线"
					src = "wol"
					isWOLProbe = true
				}
			}
			rec.Sessions = append([]HostPowerSession{{
				ID:          "sess-" + rand.Text(),
				StartedAt:   now,
				DurationSec: 0,
				Source:      src,
				Via:         via,
				Running:     true,
			}}, rec.Sessions...)
			if len(rec.Sessions) > hostMonitorMaxSessions {
				rec.Sessions = rec.Sessions[:hostMonitorMaxSessions]
			}
			rec.BootTime = now
			transition = &hostPowerTransition{Device: dev, Online: true, Reason: via, At: now}
		} else if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
			rec.Sessions[0].DurationSec = int64(now.Sub(rec.Sessions[0].StartedAt).Seconds())
		}
		addDailyOnlineSecondsLocked(rec, now, deltaSec, newSession, isWOLProbe)
		rec.Online = true
		rec.State = "online"
		rec.Source = "probe"
		rec.LastSeen = now
		rec.UptimeSeconds = rec.Sessions[0].DurationSec
		m.dirty = true
	case "offline":
		if wasOnline {
			rec.Online = false
			if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
				ended := rec.LastSeen
				if ended.IsZero() {
					ended = now
				}
				rec.Sessions[0].Running = false
				rec.Sessions[0].EndedAt = ended
				if dur := int64(ended.Sub(rec.Sessions[0].StartedAt).Seconds()); dur > rec.Sessions[0].DurationSec {
					rec.Sessions[0].DurationSec = dur
				}
			}
			transition = &hostPowerTransition{Device: dev, Online: false, Reason: "探活离线", At: now}
			m.dirty = true
		}
		rec.State = "offline"
		if rec.Source == "" {
			rec.Source = "probe"
		}
	default:
		if !wasOnline {
			rec.State = "unknown"
		}
	}
	m.mu.Unlock()
	return transition
}

func (m *hostMonitorStore) BuildTelemetry(devices []WOLDevice, now time.Time) (map[string]HostTelemetryView, []hostPowerTransition) {
	now = now.UTC()
	m.mu.Lock()
	transitions := m.reconcileTimeoutsLocked(devices, now)
	out := make(map[string]HostTelemetryView, len(devices))
	todayLocal := now.Local()
	todayKey := todayLocal.Format("2006-01-02")

	for _, dev := range devices {
		rec := m.records[dev.ID]
		view := HostTelemetryView{
			HostID:       dev.ID,
			State:        "unknown",
			Source:       dev.MonitorMode,
			HeartbeatAgo: -1,
			Disks:        []HostDiskStats{},
			Samples:      []HostMetricSample{},
			Sessions:     []HostPowerSession{},
		}
		if view.Source == "" {
			view.Source = "probe"
		}
		if dev.IP != "" && rec == nil {
			view.State = "offline"
		}

		if rec != nil {
			view.Online = rec.Online
			view.State = rec.State
			if view.State == "" {
				if rec.Online {
					view.State = "online"
				} else if dev.IP != "" {
					view.State = "offline"
				} else {
					view.State = "unknown"
				}
			}
			if rec.Source != "" {
				view.Source = rec.Source
			}
			if !rec.LastSeen.IsZero() {
				view.LastSeen = rec.LastSeen.Format(time.RFC3339)
				ago := int64(now.Sub(rec.LastSeen).Seconds())
				if ago < 0 {
					ago = 0
				}
				view.HeartbeatAgo = ago
			}
			view.ProbeLatencyMS = rec.ProbeLatencyMS
			view.ProbePort = rec.ProbePort
			view.Hostname = rec.Hostname
			view.OS = rec.OS
			view.AgentVersion = rec.AgentVersion
			view.ReportedIP = rec.ReportedIP
			if !rec.BootTime.IsZero() {
				view.BootTime = rec.BootTime.Format(time.RFC3339)
			}
			if rec.Online {
				view.UptimeSeconds = rec.UptimeSeconds
				if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
					view.BootTime = rec.Sessions[0].StartedAt.Format(time.RFC3339)
					liveDur := int64(now.Sub(rec.Sessions[0].StartedAt).Seconds())
					if liveDur < 0 {
						liveDur = 0
					}
					if rec.Sessions[0].DurationSec > liveDur {
						liveDur = rec.Sessions[0].DurationSec
					}
					view.UptimeSeconds = liveDur
				}
			}
			view.CPU = rec.CPU
			view.GPU = rec.GPU
			view.RAM = rec.RAM
			if rec.Disks != nil {
				view.Disks = slices.Clone(rec.Disks)
			}
			view.Net = rec.Net

			sampleStart := 0
			if len(rec.Samples) > 48 {
				sampleStart = len(rec.Samples) - 48
			}
			view.Samples = slices.Clone(rec.Samples[sampleStart:])

			sessEnd := len(rec.Sessions)
			if sessEnd > 100 {
				sessEnd = 100
			}
			view.Sessions = slices.Clone(rec.Sessions[:sessEnd])
			if view.Online && len(view.Sessions) > 0 && view.Sessions[0].Running {
				view.Sessions[0].DurationSec = view.UptimeSeconds
			}

			if len(rec.Daily) > 0 {
				dailyCopy := make(map[string]HostDailyStat, len(rec.Daily))
				for k, ds := range rec.Daily {
					dailyCopy[k] = ds
				}
				view.Daily = dailyCopy
			}
			if ds, ok := rec.Daily[todayKey]; ok {
				view.TodayOnlineSec = ds.OnlineSeconds
				view.TodayBoots = ds.BootCount
			}
		}

		bars30 := make([]HostDailyBar, 30)
		for i := 29; i >= 0; i-- {
			d := todayLocal.AddDate(0, 0, -i)
			key := d.Format("2006-01-02")
			label := d.Format("01-02")
			if i == 0 {
				label = "今日"
			}
			var sec int64
			var boots int
			if rec != nil {
				if ds, ok := rec.Daily[key]; ok {
					sec = ds.OnlineSeconds
					boots = ds.BootCount
				}
			}
			bar := HostDailyBar{
				Date:          key,
				Label:         label,
				OnlineSeconds: sec,
				Hours:         float64(int((float64(sec)/3600.0)*10+0.5)) / 10.0,
				BootCount:     boots,
			}
			bars30[29-i] = bar
			if i < 7 {
				view.WeekOnlineSec += sec
				view.WeekBoots += boots
			}
		}
		view.Bars30d = bars30
		view.Bars7d = bars30[23:]
		out[dev.ID] = view
	}

	valid := make(map[string]bool, len(devices))
	for _, dev := range devices {
		valid[dev.ID] = true
	}
	m.mu.Unlock()

	m.flushIfNeeded(len(transitions) > 0, valid, now)
	return out, transitions
}

func extractAgentToken(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			return strings.TrimSpace(auth[7:])
		}
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Agent-Token")); tok != "" {
		return tok
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func matchWOLDeviceByToken(devices []WOLDevice, token string) (WOLDevice, bool) {
	if token == "" {
		return WOLDevice{}, false
	}
	tb := []byte(token)
	var matched WOLDevice
	found := false
	for _, d := range devices {
		if d.AgentToken == "" {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(d.AgentToken), tb) == 1 {
			matched = d
			found = true
		}
	}
	return matched, found
}

func (a *Admin) emitHostPowerTransitions(transitions []hostPowerTransition) {
	for _, tr := range transitions {
		if a.logs != nil {
			statusLabel := "离线"
			if tr.Online {
				statusLabel = "上线"
			}
			a.logs.Add(LogEntry{
				Category: "admin",
				Action:   "主机状态变更",
				Target:   tr.Device.Name,
				OK:       true,
				Message:  fmt.Sprintf("%s（%s）", statusLabel, tr.Reason),
			})
		}
		if tr.Device.NotifyPower {
			verb := "已关机 / 离线"
			if tr.Online {
				verb = "已开机上线"
			}
			a.emitIncidentAlert(
				fmt.Sprintf("wol-power:%s:%v", tr.Device.ID, tr.Online),
				"host",
				tr.Device.Name,
				fmt.Sprintf("局域网主机「%s」%s（%s）", tr.Device.Name, verb, tr.Reason),
				tr.At,
			)
		}
	}
}

func (a *Admin) agentReport(w http.ResponseWriter, r *http.Request) {
	token := extractAgentToken(r)
	if token == "" {
		apiError(w, 401, "缺少 Agent 身份令牌")
		return
	}
	devices := a.store.Snapshot().Config.WOLDevices
	dev, ok := matchWOLDeviceByToken(devices, token)
	if !ok {
		apiError(w, 401, "Agent 身份令牌无效")
		return
	}
	var rep HostAgentReport
	if !decodeBodyLarge(w, r, &rep, 64<<10) {
		return
	}
	if a.hostMonitor == nil {
		apiError(w, 500, "监控存储未初始化")
		return
	}
	now := time.Now().UTC()
	interval := dev.ReportInterval
	if interval <= 0 {
		interval = 30
	}
	if strings.EqualFold(strings.TrimSpace(rep.Event), "offline") {
		if a.hostMonitor.RecordAgentOffline(dev, now) {
			a.emitHostPowerTransitions([]hostPowerTransition{{
				Device: dev,
				Online: false,
				Reason: "Windows 关机或休眠主动离线",
				At:     now,
			}})
		}
		jsonResponse(w, 200, map[string]any{
			"ok":       true,
			"host_id":  dev.ID,
			"interval": interval,
		})
		return
	}
	powerChanged, becameOnline := a.hostMonitor.RecordAgentReport(dev, rep, now)
	if powerChanged && becameOnline {
		a.emitHostPowerTransitions([]hostPowerTransition{{
			Device: dev,
			Online: true,
			Reason: "Windows 小软件上线汇报",
			At:     now,
		}})
	}
	jsonResponse(w, 200, map[string]any{
		"ok":       true,
		"host_id":  dev.ID,
		"interval": interval,
	})
}

func (a *Admin) wolHostsTelemetry(w http.ResponseWriter, r *http.Request) {
	devices := a.store.Snapshot().Config.WOLDevices
	if a.hostMonitor == nil {
		jsonResponse(w, 200, map[string]any{"hosts": map[string]HostTelemetryView{}, "server_time": time.Now().UTC()})
		return
	}
	now := time.Now().UTC()

	// Probe devices that do not currently have a fresh agent heartbeat.
	var probeTargets []WOLDevice
	a.hostMonitor.mu.Lock()
	for _, dev := range devices {
		if dev.IP == "" {
			continue
		}
		rec := a.hostMonitor.records[dev.ID]
		if rec != nil && rec.Source == "agent" && !rec.LastSeen.IsZero() && now.Sub(rec.LastSeen) <= hostAgentTimeout(dev) {
			continue
		}
		probeTargets = append(probeTargets, dev)
	}
	a.hostMonitor.mu.Unlock()

	if len(probeTargets) > 0 {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		var transitions []hostPowerTransition
		var trMu sync.Mutex
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		for _, dev := range probeTargets {
			wg.Add(1)
			go func(d WOLDevice) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				st := probeWOLDevice(ctx, d)
				if tr := a.hostMonitor.ObserveProbe(d, st, time.Now().UTC()); tr != nil {
					trMu.Lock()
					transitions = append(transitions, *tr)
					trMu.Unlock()
				}
			}(dev)
		}
		wg.Wait()
		cancel()
		if len(transitions) > 0 {
			a.emitHostPowerTransitions(transitions)
		}
	}

	views, timeoutTransitions := a.hostMonitor.BuildTelemetry(devices, time.Now().UTC())
	if len(timeoutTransitions) > 0 {
		a.emitHostPowerTransitions(timeoutTransitions)
	}
	jsonResponse(w, 200, map[string]any{
		"hosts":       views,
		"server_time": time.Now().UTC(),
	})
}

func (a *Admin) rotateWOLAgentToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	if a.maintenance != nil && a.maintenance.Busy() {
		apiError(w, 409, "维护操作执行中，请稍后再试")
		return
	}
	before := a.store.Snapshot()
	cfg, err := cloneConfig(before.Config)
	if err != nil {
		apiError(w, 500, "配置读取失败")
		return
	}
	idx := -1
	for i, d := range cfg.WOLDevices {
		if d.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		apiError(w, 404, "未找到对应的主机设备")
		return
	}
	newToken := "gh_ag_" + strings.ToLower(rand.Text())
	cfg.WOLDevices[idx].AgentToken = newToken
	if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, before.Revision); err != nil {
		apiError(w, 400, err.Error())
		return
	}
	if a.logs != nil {
		a.logs.Add(LogEntry{Category: "admin", Action: "重置 Agent 令牌", Target: cfg.WOLDevices[idx].Name, OK: true, Message: "已签发新的 Windows 小软件通讯密钥"})
	}
	after := a.store.Snapshot()
	jsonResponse(w, 200, map[string]any{
		"id":          id,
		"agent_token": newToken,
		"devices":     after.Config.WOLDevices,
		"revision":    after.Revision,
	})
}

func sanitizeInstallServerURL(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("server"))
	if raw == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
			scheme = "https"
		}
		raw = scheme + "://" + r.Host
	}
	raw = strings.TrimRight(raw, "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("上报地址格式无效，须为 http:// 或 https:// URL")
	}
	if strings.ContainsAny(raw, "'\"\r\n`$;|&<>") {
		return "", fmt.Errorf("上报地址包含非法字符")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func (a *Admin) ensureWOLDeviceToken(id string) (WOLDevice, error) {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	snap := a.store.Snapshot()
	for _, d := range snap.Config.WOLDevices {
		if d.ID == id {
			if d.AgentToken != "" {
				return d, nil
			}
			cfg, err := cloneConfig(snap.Config)
			if err != nil {
				return WOLDevice{}, err
			}
			for i := range cfg.WOLDevices {
				if cfg.WOLDevices[i].ID == id {
					cfg.WOLDevices[i].AgentToken = generateAgentToken()
					if err := a.store.UpdateAllCredentials(cfg, nil, nil, nil, nil, nil, nil, nil, nil, snap.Revision); err != nil {
						return WOLDevice{}, err
					}
					return cfg.WOLDevices[i], nil
				}
			}
		}
	}
	return WOLDevice{}, os.ErrNotExist
}

func buildWindowsAgentInstallPS1(serverURL string, dev WOLDevice) string {
	interval := dev.ReportInterval
	if interval <= 0 {
		interval = 30
	}
	psQuote := func(s string) string {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return fmt.Sprintf(`# GateHome Windows 小软件自动安装与开机自启脚本
$ErrorActionPreference = 'Stop'

$ServerUrl = %s
$AgentToken = %s
$IntervalSeconds = %d
$AgentDir = Join-Path $env:LOCALAPPDATA 'GateHomeAgent'
$ExePath = Join-Path $AgentDir 'gatehome-agent.exe'
$ConfigPath = Join-Path $AgentDir 'agent.json'

New-Item -ItemType Directory -Force -Path $AgentDir | Out-Null

if (Test-Path '.\gatehome-agent-windows-amd64.exe') {
    Copy-Item '.\gatehome-agent-windows-amd64.exe' $ExePath -Force
} elseif (Test-Path '.\gatehome-agent.exe') {
    Copy-Item '.\gatehome-agent.exe' $ExePath -Force
} else {
    $DownloadUrl = "$ServerUrl/api/agent/download?token=$([uri]::EscapeDataString($AgentToken))"
    Write-Host "正在从 GateHome 下载 gatehome-agent.exe ..."
    Invoke-WebRequest -Uri $DownloadUrl -OutFile $ExePath -UseBasicParsing
}

$ConfigJson = @{
    server = $ServerUrl
    token = $AgentToken
    interval_seconds = $IntervalSeconds
} | ConvertTo-Json -Depth 3

$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($ConfigPath, $ConfigJson, $Utf8NoBom)

# 停止旧进程后注册开机自启并立即后台启动
Get-Process -Name 'gatehome-agent' -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
& $ExePath -config $ConfigPath -install
Start-Process -FilePath $ExePath -ArgumentList @('-config', $ConfigPath) -WindowStyle Hidden

Write-Host "GateHome Windows 小软件已安装并设置开机自启：$AgentDir" -ForegroundColor Green
`, psQuote(serverURL), psQuote(dev.AgentToken), interval)
}

func (a *Admin) wolAgentInstallScript(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dev, err := a.ensureWOLDeviceToken(id)
	if err != nil {
		if os.IsNotExist(err) {
			apiError(w, 404, "未找到对应的主机设备")
			return
		}
		apiError(w, 500, "生成安装脚本失败: "+err.Error())
		return
	}
	serverURL, err := sanitizeInstallServerURL(r)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	script := buildWindowsAgentInstallPS1(serverURL, dev)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="install-gatehome-agent.ps1"`)
	w.WriteHeader(200)
	_, _ = w.Write([]byte(script))
}

func (a *Admin) agentTokenInstallScript(w http.ResponseWriter, r *http.Request) {
	token := extractAgentToken(r)
	if token == "" {
		apiError(w, 401, "缺少 Agent 身份令牌")
		return
	}
	dev, ok := matchWOLDeviceByToken(a.store.Snapshot().Config.WOLDevices, token)
	if !ok {
		apiError(w, 401, "Agent 身份令牌无效")
		return
	}
	serverURL, err := sanitizeInstallServerURL(r)
	if err != nil {
		apiError(w, 400, err.Error())
		return
	}
	script := buildWindowsAgentInstallPS1(serverURL, dev)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(script))
}

var windowsAgentReleaseBase = "https://github.com/Mo-SeTian/GateHome/releases"

func (a *Admin) findWindowsAgentBinaryPath() (string, bool) {
	const binName = "gatehome-agent-windows-amd64.exe"
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, binName),
			filepath.Join(exeDir, "dist", binName),
		)
	}
	candidates = append(candidates,
		filepath.Join("dist", binName),
		binName,
	)
	if a.store != nil {
		candidates = append(candidates, a.store.paths.file(binName))
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

func (a *Admin) fetchWindowsAgentURL(ctx context.Context, client *http.Client, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "GateHome/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const maxAgentBytes = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAgentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxAgentBytes {
		return nil, fmt.Errorf("Agent 文件体积超过限制")
	}
	if len(raw) < 2 || raw[0] != 'M' || raw[1] != 'Z' {
		return nil, fmt.Errorf("下载内容不是有效的 Windows 可执行文件")
	}
	return raw, nil
}

func (a *Admin) ensureWindowsAgentBinary(ctx context.Context) (string, error) {
	if p, ok := a.findWindowsAgentBinaryPath(); ok {
		return p, nil
	}
	a.agentDownloadMu.Lock()
	defer a.agentDownloadMu.Unlock()
	if p, ok := a.findWindowsAgentBinaryPath(); ok {
		return p, nil
	}
	if a.store == nil {
		return "", fmt.Errorf("存储未初始化，无法缓存 Windows Agent")
	}
	const binName = "gatehome-agent-windows-amd64.exe"
	base := strings.TrimRight(windowsAgentReleaseBase, "/")
	candidates := []string{}
	if Version != "" && Version != "dev" {
		verTag := strings.TrimPrefix(Version, "v")
		candidates = append(candidates, fmt.Sprintf("%s/download/v%s/%s", base, verTag, binName))
	}
	candidates = append(candidates, fmt.Sprintf("%s/latest/download/%s", base, binName))

	var client *http.Client
	if strings.HasPrefix(base, "http://127.0.0.1") || strings.HasPrefix(base, "http://localhost") {
		client = &http.Client{Timeout: 30 * time.Second}
	} else {
		client = onlineUpdateClient(a.store.Snapshot())
		client.Timeout = 2 * time.Minute
	}

	dlCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var lastErr error
	for _, targetURL := range candidates {
		raw, err := a.fetchWindowsAgentURL(dlCtx, client, targetURL)
		if err != nil {
			lastErr = err
			continue
		}
		dest := a.store.paths.file(binName)
		if err := atomicWrite(dest, raw); err != nil {
			return "", err
		}
		if a.logs != nil {
			a.logs.Add(LogEntry{Category: "admin", Action: "缓存 Windows Agent", Target: binName, OK: true, Message: "已自动拉取并缓存 " + targetURL})
		}
		return dest, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("未找到可用下载地址")
	}
	return "", lastErr
}

func (a *Admin) serveAgentBinary(w http.ResponseWriter, r *http.Request) {
	binPath, err := a.ensureWindowsAgentBinary(r.Context())
	if err != nil {
		apiError(w, 404, "当前服务端未携带 Windows Agent，且从发布源自动拉取失败："+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="gatehome-agent-windows-amd64.exe"`)
	http.ServeFile(w, r, binPath)
}

func (a *Admin) downloadWOLAgentBinary(w http.ResponseWriter, r *http.Request) {
	a.serveAgentBinary(w, r)
}

func (a *Admin) agentTokenDownloadBinary(w http.ResponseWriter, r *http.Request) {
	token := extractAgentToken(r)
	if token == "" {
		apiError(w, 401, "缺少 Agent 身份令牌")
		return
	}
	devices := a.store.Snapshot().Config.WOLDevices
	if _, ok := matchWOLDeviceByToken(devices, token); !ok {
		apiError(w, 401, "Agent 身份令牌无效")
		return
	}
	a.serveAgentBinary(w, r)
}
