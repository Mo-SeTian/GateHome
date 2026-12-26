package gateway

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type HostHistoryQuery struct {
	Range    string // 7d | 30d | month | year
	Year     int
	Month    int
	Date     string // YYYY-MM-DD optional single-day drilldown
	Source   string // all | wol | agent | probe | timeout
	Page      int
	PageSize  int
	ExportAll bool
}

type HostHistorySummary struct {
	OnlineSeconds      int64   `json:"online_seconds"`
	PrevOnlineSeconds  int64   `json:"prev_online_seconds"`
	OnlineDeltaPct     float64 `json:"online_delta_pct"`
	HasPrevCompare     bool    `json:"has_prev_compare"`
	ActiveDays         int     `json:"active_days"`
	TotalDays          int     `json:"total_days"`
	BootCount          int     `json:"boot_count"`
	PrevBootCount      int     `json:"prev_boot_count"`
	WOLBootCount       int     `json:"wol_boot_count"`
	LongestSessionSec  int64   `json:"longest_session_sec"`
	LongestSessionDate string  `json:"longest_session_date,omitempty"`
	LongestSessionVia  string  `json:"longest_session_via,omitempty"`
	AvgCPU             float64 `json:"avg_cpu"`
	MaxCPU             float64 `json:"max_cpu"`
	MaxGPU             float64 `json:"max_gpu"`
	HasMetrics         bool    `json:"has_metrics"`
}

type HostHistoryDailyItem struct {
	Date          string  `json:"date"`
	Dow           int     `json:"dow"`
	OnlineSeconds int64   `json:"online_seconds"`
	BootCount     int     `json:"boot_count"`
	WOLBoots      int     `json:"wol_boots"`
	AvgCPU        float64 `json:"avg_cpu,omitempty"`
	MaxCPU        float64 `json:"max_cpu,omitempty"`
	AvgGPU        float64 `json:"avg_gpu,omitempty"`
	IsToday       bool    `json:"is_today,omitempty"`
}

type HostHistoryMonthlyItem struct {
	Month         int   `json:"month"`
	OnlineSeconds int64 `json:"online_seconds"`
	BootCount     int   `json:"boot_count"`
	ActiveDays    int   `json:"active_days"`
}

type HostHistoryMetricPoint struct {
	TS        string  `json:"ts"`
	Label     string  `json:"label"`
	Online    bool    `json:"online"`
	CPU       float64 `json:"cpu,omitempty"`
	CPUMax    float64 `json:"cpu_max,omitempty"`
	GPU       float64 `json:"gpu,omitempty"`
	GPUMax    float64 `json:"gpu_max,omitempty"`
	RAM       float64 `json:"ram,omitempty"`
	RAMMax    float64 `json:"ram_max,omitempty"`
	CPUTempC  float64 `json:"cpu_temp_c,omitempty"`
	GPUTempC  float64 `json:"gpu_temp_c,omitempty"`
	GPUPowerW float64 `json:"gpu_power_w,omitempty"`
	RxMBps    float64 `json:"rx_mbps,omitempty"`
	TxMBps    float64 `json:"tx_mbps,omitempty"`
}

type HostHistoryMetrics struct {
	Granularity string                   `json:"granularity"`
	Points      []HostHistoryMetricPoint `json:"points"`
}

type HostDaySegment struct {
	SessionID    string `json:"session_id"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at,omitempty"`
	DurationSec  int64  `json:"duration_sec"`
	Source       string `json:"source"`
	Via          string `json:"via"`
	Running      bool   `json:"running"`
	StartMin     int    `json:"start_min"`
	EndMin       int    `json:"end_min"`
	ClippedStart bool   `json:"clipped_start"`
	ClippedEnd   bool   `json:"clipped_end"`
}

type HostHistorySessionItem struct {
	ID          string  `json:"id"`
	StartedAt   string  `json:"started_at"`
	EndedAt     string  `json:"ended_at,omitempty"`
	DurationSec int64   `json:"duration_sec"`
	Source      string  `json:"source"`
	Via         string  `json:"via"`
	Running     bool    `json:"running"`
	AvgCPU      float64 `json:"avg_cpu,omitempty"`
	MaxCPU      float64 `json:"max_cpu,omitempty"`
	MaxGPU      float64 `json:"max_gpu,omitempty"`
	MaxTempC    float64 `json:"max_temp_c,omitempty"`
	EstNetGB    float64 `json:"est_net_gb,omitempty"`
}

type HostHistorySessionsPage struct {
	Total    int                      `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"page_size"`
	Items    []HostHistorySessionItem `json:"items"`
}

type HostHistoryResponse struct {
	HostID         string                   `json:"host_id"`
	Range          string                   `json:"range"`
	Year           int                      `json:"year"`
	Month          int                      `json:"month"`
	SelectedDate   string                   `json:"selected_date"`
	DayTargetDate  string                   `json:"day_target_date"`
	DayStat        HostHistoryDailyItem     `json:"day_stat"`
	AvailableYears []int                    `json:"available_years"`
	Summary        HostHistorySummary       `json:"summary"`
	Daily          []HostHistoryDailyItem   `json:"daily"`
	Monthly        []HostHistoryMonthlyItem `json:"monthly,omitempty"`
	Metrics        HostHistoryMetrics       `json:"metrics"`
	DaySegments    []HostDaySegment         `json:"day_segments"`
	Sessions       HostHistorySessionsPage  `json:"sessions"`
}

func round1(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10) / 10
}

func appendMetricBucket(buckets []HostMetricBucket, s HostMetricSample, step time.Duration, maxLen int) []HostMetricBucket {
	slot := s.TS.UTC().Truncate(step)
	if n := len(buckets); n > 0 && buckets[n-1].TS.Equal(slot) {
		b := &buckets[n-1]
		prev := float64(b.Count)
		b.Count++
		next := float64(b.Count)
		b.CPU = (b.CPU*prev + s.CPU) / next
		if s.CPU > b.CPUMax {
			b.CPUMax = s.CPU
		}
		b.GPU = (b.GPU*prev + s.GPU) / next
		if s.GPU > b.GPUMax {
			b.GPUMax = s.GPU
		}
		b.RAM = (b.RAM*prev + s.RAM) / next
		if s.RAM > b.RAMMax {
			b.RAMMax = s.RAM
		}
		if s.CPUTempC > 0 {
			if b.CPUTempC == 0 {
				b.CPUTempC = s.CPUTempC
			} else {
				b.CPUTempC = (b.CPUTempC*prev + s.CPUTempC) / next
			}
		}
		if s.GPUTempC > 0 {
			if b.GPUTempC == 0 {
				b.GPUTempC = s.GPUTempC
			} else {
				b.GPUTempC = (b.GPUTempC*prev + s.GPUTempC) / next
			}
		}
		if s.GPUPowerW > 0 {
			if b.GPUPowerW == 0 {
				b.GPUPowerW = s.GPUPowerW
			} else {
				b.GPUPowerW = (b.GPUPowerW*prev + s.GPUPowerW) / next
			}
		}
		b.RxMBps = (b.RxMBps*prev + s.RxMBps) / next
		b.TxMBps = (b.TxMBps*prev + s.TxMBps) / next
		return buckets
	}
	buckets = append(buckets, HostMetricBucket{
		TS:        slot,
		Count:     1,
		CPU:       s.CPU,
		CPUMax:    s.CPU,
		GPU:       s.GPU,
		GPUMax:    s.GPU,
		RAM:       s.RAM,
		RAMMax:    s.RAM,
		CPUTempC:  s.CPUTempC,
		GPUTempC:  s.GPUTempC,
		GPUPowerW: s.GPUPowerW,
		RxMBps:    s.RxMBps,
		TxMBps:    s.TxMBps,
	})
	if len(buckets) > maxLen {
		buckets = buckets[len(buckets)-maxLen:]
	}
	return buckets
}

func recordMetricRollupsLocked(rec *hostMonitorRecord, sample HostMetricSample, deltaSec int64) {
	rec.Buckets5m = appendMetricBucket(rec.Buckets5m, sample, 5*time.Minute, hostMonitorMaxBuckets5m)
	rec.Buckets30m = appendMetricBucket(rec.Buckets30m, sample, 30*time.Minute, hostMonitorMaxBuckets30)
	rec.Buckets2h = appendMetricBucket(rec.Buckets2h, sample, 2*time.Hour, hostMonitorMaxBuckets2h)

	dayKey := sample.TS.Local().Format("2006-01-02")
	stat := rec.Daily[dayKey]
	stat.Date = dayKey
	stat.CPUSum += sample.CPU
	stat.GPUSum += sample.GPU
	stat.MetricCnt++
	if sample.CPU > stat.MaxCPU {
		stat.MaxCPU = sample.CPU
	}
	if sample.GPU > stat.MaxGPU {
		stat.MaxGPU = sample.GPU
	}
	rec.Daily[dayKey] = stat

	if len(rec.Sessions) > 0 && rec.Sessions[0].Running {
		sess := &rec.Sessions[0]
		prev := float64(sess.SampleCnt)
		sess.SampleCnt++
		sess.AvgCPU = (sess.AvgCPU*prev + sample.CPU) / float64(sess.SampleCnt)
		if sample.CPU > sess.MaxCPU {
			sess.MaxCPU = sample.CPU
		}
		if sample.GPU > sess.MaxGPU {
			sess.MaxGPU = sample.GPU
		}
		if sample.CPUTempC > sess.MaxTempC {
			sess.MaxTempC = sample.CPUTempC
		}
		if sample.GPUTempC > sess.MaxTempC {
			sess.MaxTempC = sample.GPUTempC
		}
		if deltaSec > 0 && (sample.RxMBps > 0 || sample.TxMBps > 0) {
			sess.EstNetGB += (sample.RxMBps + sample.TxMBps) * float64(deltaSec) / 1024.0
		}
	}
}

func inferSessionSource(s HostPowerSession) string {
	switch strings.ToLower(strings.TrimSpace(s.Source)) {
	case "wol", "agent", "probe", "timeout":
		return strings.ToLower(strings.TrimSpace(s.Source))
	}
	via := strings.ToLower(s.Via)
	if strings.Contains(via, "超时") {
		return "timeout"
	}
	if strings.Contains(via, "wol") || strings.Contains(via, "唤醒") {
		return "wol"
	}
	if strings.Contains(via, "tcp") || strings.Contains(via, "探活") {
		return "probe"
	}
	return "agent"
}

func sessionStableID(s HostPowerSession, idx int) string {
	if strings.TrimSpace(s.ID) != "" {
		return s.ID
	}
	return fmt.Sprintf("sess-%d-%d", s.StartedAt.Unix(), idx)
}

func normalizeHistoryQuery(q HostHistoryQuery, now time.Time) HostHistoryQuery {
	local := now.Local()
	switch strings.ToLower(strings.TrimSpace(q.Range)) {
	case "7d", "30d", "month", "year":
		q.Range = strings.ToLower(strings.TrimSpace(q.Range))
	default:
		q.Range = "30d"
	}
	if q.Year < 2020 || q.Year > local.Year()+1 {
		q.Year = local.Year()
	}
	if q.Month < 1 || q.Month > 12 {
		q.Month = int(local.Month())
	}
	q.Date = strings.TrimSpace(q.Date)
	if q.Date != "" {
		if _, err := time.ParseInLocation("2006-01-02", q.Date, local.Location()); err != nil {
			q.Date = ""
		}
	}
	switch strings.ToLower(strings.TrimSpace(q.Source)) {
	case "all", "wol", "agent", "probe", "timeout":
		q.Source = strings.ToLower(strings.TrimSpace(q.Source))
	default:
		q.Source = "all"
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.ExportAll {
		q.Page = 1
		q.PageSize = hostMonitorMaxSessions
	} else if q.PageSize < 1 || q.PageSize > 50 {
		q.PageSize = 10
	}
	return q
}

func historyPeriodDates(q HostHistoryQuery, now time.Time) (startLocal, endLocal, prevStart, prevEnd time.Time) {
	local := now.Local()
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	switch q.Range {
	case "7d":
		startLocal = today.AddDate(0, 0, -6)
		endLocal = today
		prevStart = startLocal.AddDate(0, 0, -7)
		prevEnd = startLocal.AddDate(0, 0, -1)
	case "month":
		startLocal = time.Date(q.Year, time.Month(q.Month), 1, 0, 0, 0, 0, local.Location())
		endLocal = startLocal.AddDate(0, 1, -1)
		prevStart = startLocal.AddDate(0, -1, 0)
		prevEnd = startLocal.AddDate(0, 0, -1)
	case "year":
		startLocal = time.Date(q.Year, time.January, 1, 0, 0, 0, 0, local.Location())
		endLocal = time.Date(q.Year, time.December, 31, 0, 0, 0, 0, local.Location())
		if q.Year == local.Year() && today.Before(endLocal) {
			endLocal = today
		}
		prevStart = startLocal.AddDate(-1, 0, 0)
		prevEnd = endLocal.AddDate(-1, 0, 0)
	default: // 30d
		startLocal = today.AddDate(0, 0, -29)
		endLocal = today
		prevStart = startLocal.AddDate(0, 0, -30)
		prevEnd = startLocal.AddDate(0, 0, -1)
	}
	return startLocal, endLocal, prevStart, prevEnd
}

func buildDailyItem(day time.Time, dailyMap map[string]HostDailyStat, todayKey string) HostHistoryDailyItem {
	key := day.Format("2006-01-02")
	item := HostHistoryDailyItem{
		Date:    key,
		Dow:     int(day.Weekday()),
		IsToday: key == todayKey,
	}
	if st, ok := dailyMap[key]; ok {
		item.OnlineSeconds = st.OnlineSeconds
		item.BootCount = st.BootCount
		item.WOLBoots = st.WOLBoots
		if st.MetricCnt > 0 {
			item.AvgCPU = round1(st.CPUSum / float64(st.MetricCnt))
			item.AvgGPU = round1(st.GPUSum / float64(st.MetricCnt))
		}
		item.MaxCPU = round1(st.MaxCPU)
	}
	return item
}

func buildMetricPointsFromBuckets(buckets []HostMetricBucket, winStart, winEnd time.Time, step time.Duration, labelFmt string) []HostHistoryMetricPoint {
	var inRange []HostMetricBucket
	for _, b := range buckets {
		if b.TS.Before(winStart) || b.TS.After(winEnd) {
			continue
		}
		inRange = append(inRange, b)
	}
	if len(inRange) == 0 {
		return []HostHistoryMetricPoint{}
	}
	points := make([]HostHistoryMetricPoint, 0, len(inRange)+8)
	gapThreshold := step * 3
	if gapThreshold < 5*time.Minute {
		gapThreshold = 5 * time.Minute
	}
	for i, b := range inRange {
		if i > 0 && b.TS.Sub(inRange[i-1].TS) > gapThreshold {
			midStart := inRange[i-1].TS.Add(step)
			midEnd := b.TS.Add(-step)
			points = append(points, HostHistoryMetricPoint{
				TS:     midStart.Format(time.RFC3339),
				Label:  midStart.Local().Format(labelFmt),
				Online: false,
			})
			if midEnd.After(midStart) {
				points = append(points, HostHistoryMetricPoint{
					TS:     midEnd.Format(time.RFC3339),
					Label:  midEnd.Local().Format(labelFmt),
					Online: false,
				})
			}
		}
		points = append(points, HostHistoryMetricPoint{
			TS:        b.TS.Format(time.RFC3339),
			Label:     b.TS.Local().Format(labelFmt),
			Online:    true,
			CPU:       round1(b.CPU),
			CPUMax:    round1(b.CPUMax),
			GPU:       round1(b.GPU),
			GPUMax:    round1(b.GPUMax),
			RAM:       round1(b.RAM),
			RAMMax:    round1(b.RAMMax),
			CPUTempC:  round1(b.CPUTempC),
			GPUTempC:  round1(b.GPUTempC),
			GPUPowerW: round1(b.GPUPowerW),
			RxMBps:    round1(b.RxMBps),
			TxMBps:    round1(b.TxMBps),
		})
	}
	return points
}

func buildMetricPointsFromSamples(samples []HostMetricSample, winStart, winEnd time.Time, labelFmt string) []HostHistoryMetricPoint {
	var inRange []HostMetricSample
	for _, s := range samples {
		if s.TS.Before(winStart) || s.TS.After(winEnd) {
			continue
		}
		inRange = append(inRange, s)
	}
	if len(inRange) == 0 {
		return []HostHistoryMetricPoint{}
	}
	points := make([]HostHistoryMetricPoint, 0, len(inRange)+4)
	for i, s := range inRange {
		if i > 0 && s.TS.Sub(inRange[i-1].TS) > 3*time.Minute {
			mid := inRange[i-1].TS.Add(time.Minute)
			points = append(points, HostHistoryMetricPoint{
				TS:     mid.Format(time.RFC3339),
				Label:  mid.Local().Format(labelFmt),
				Online: false,
			})
		}
		points = append(points, HostHistoryMetricPoint{
			TS:        s.TS.Format(time.RFC3339),
			Label:     s.TS.Local().Format(labelFmt),
			Online:    true,
			CPU:       round1(s.CPU),
			CPUMax:    round1(s.CPU),
			GPU:       round1(s.GPU),
			GPUMax:    round1(s.GPU),
			RAM:       round1(s.RAM),
			RAMMax:    round1(s.RAM),
			CPUTempC:  round1(s.CPUTempC),
			GPUTempC:  round1(s.GPUTempC),
			GPUPowerW: round1(s.GPUPowerW),
			RxMBps:    round1(s.RxMBps),
			TxMBps:    round1(s.TxMBps),
		})
	}
	return points
}

func buildDaySegments(sessions []HostPowerSession, targetDay time.Time, now time.Time) []HostDaySegment {
	dayStart := time.Date(targetDay.Year(), targetDay.Month(), targetDay.Day(), 0, 0, 0, 0, targetDay.Location())
	dayEnd := dayStart.Add(24 * time.Hour)
	nowLocal := now.Local()

	var segs []HostDaySegment
	for idx, s := range sessions {
		startLocal := s.StartedAt.Local()
		var endLocal time.Time
		if s.Running {
			endLocal = nowLocal
		} else if !s.EndedAt.IsZero() {
			endLocal = s.EndedAt.Local()
		} else {
			endLocal = startLocal.Add(time.Duration(s.DurationSec) * time.Second)
		}
		if endLocal.Before(startLocal) {
			endLocal = startLocal
		}
		if !endLocal.After(dayStart) || !startLocal.Before(dayEnd) {
			continue
		}
		clippedStart := startLocal.Before(dayStart)
		clippedEnd := endLocal.After(dayEnd)
		effStart := startLocal
		if clippedStart {
			effStart = dayStart
		}
		effEnd := endLocal
		if clippedEnd {
			effEnd = dayEnd
		}
		startMin := int(effStart.Sub(dayStart).Minutes())
		endMin := int(math.Ceil(effEnd.Sub(dayStart).Minutes()))
		if startMin < 0 {
			startMin = 0
		}
		if endMin > 1440 {
			endMin = 1440
		}
		if endMin <= startMin {
			endMin = min(1440, startMin+1)
		}
		dur := s.DurationSec
		if s.Running {
			live := int64(now.Sub(s.StartedAt).Seconds())
			if live > dur {
				dur = live
			}
		}
		endedStr := ""
		if !s.Running && !s.EndedAt.IsZero() {
			endedStr = s.EndedAt.Format(time.RFC3339)
		}
		segs = append(segs, HostDaySegment{
			SessionID:    sessionStableID(s, idx),
			StartedAt:    s.StartedAt.Format(time.RFC3339),
			EndedAt:      endedStr,
			DurationSec:  dur,
			Source:       inferSessionSource(s),
			Via:          s.Via,
			Running:      s.Running,
			StartMin:     startMin,
			EndMin:       endMin,
			ClippedStart: clippedStart,
			ClippedEnd:   clippedEnd,
		})
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].StartMin < segs[j].StartMin })
	if segs == nil {
		segs = []HostDaySegment{}
	}
	return segs
}

func (m *hostMonitorStore) BuildHistory(dev WOLDevice, rawQuery HostHistoryQuery, now time.Time) HostHistoryResponse {
	now = now.UTC()
	q := normalizeHistoryQuery(rawQuery, now)
	local := now.Local()
	todayKey := local.Format("2006-01-02")

	m.mu.Lock()
	m.reconcileTimeoutsLocked([]WOLDevice{dev}, now)
	rec := m.records[dev.ID]

	startLocal, endLocal, prevStart, prevEnd := historyPeriodDates(q, now)

	// Available years
	yearSet := map[int]bool{local.Year(): true, local.Year() - 1: true, q.Year: true}
	var dailyMap map[string]HostDailyStat
	if rec != nil && rec.Daily != nil {
		dailyMap = rec.Daily
		for k := range rec.Daily {
			if len(k) >= 4 {
				if y, err := strconv.Atoi(k[:4]); err == nil && y >= 2020 && y <= local.Year()+1 {
					yearSet[y] = true
				}
			}
		}
	}
	availYears := make([]int, 0, len(yearSet))
	for y := range yearSet {
		availYears = append(availYears, y)
	}
	sort.Ints(availYears)

	// Daily list & summary
	var dailyList []HostHistoryDailyItem
	var summary HostHistorySummary
	var cpuWeightedSum float64
	var cpuWeightedCnt int
	monthlyMap := make([]HostHistoryMonthlyItem, 12)
	for i := range monthlyMap {
		monthlyMap[i].Month = i + 1
	}

	for d := startLocal; !d.After(endLocal); d = d.AddDate(0, 0, 1) {
		item := buildDailyItem(d, dailyMap, todayKey)
		dailyList = append(dailyList, item)
		summary.TotalDays++
		summary.OnlineSeconds += item.OnlineSeconds
		summary.BootCount += item.BootCount
		summary.WOLBootCount += item.WOLBoots
		if item.OnlineSeconds > 0 {
			summary.ActiveDays++
		}
		if st, ok := dailyMap[item.Date]; ok && st.MetricCnt > 0 {
			cpuWeightedSum += st.CPUSum
			cpuWeightedCnt += st.MetricCnt
			if st.MaxCPU > summary.MaxCPU {
				summary.MaxCPU = round1(st.MaxCPU)
			}
			if st.MaxGPU > summary.MaxGPU {
				summary.MaxGPU = round1(st.MaxGPU)
			}
		}
		if q.Range == "year" {
			mi := int(d.Month()) - 1
			if mi >= 0 && mi < 12 {
				monthlyMap[mi].OnlineSeconds += item.OnlineSeconds
				monthlyMap[mi].BootCount += item.BootCount
				if item.OnlineSeconds > 0 {
					monthlyMap[mi].ActiveDays++
				}
			}
		}
	}
	if cpuWeightedCnt > 0 {
		summary.AvgCPU = round1(cpuWeightedSum / float64(cpuWeightedCnt))
		summary.HasMetrics = true
	}

	// Previous period summary for comparison
	for d := prevStart; !d.After(prevEnd); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		if st, ok := dailyMap[key]; ok {
			summary.PrevOnlineSeconds += st.OnlineSeconds
			summary.PrevBootCount += st.BootCount
		}
	}
	if summary.PrevOnlineSeconds > 0 {
		summary.HasPrevCompare = true
		summary.OnlineDeltaPct = round1(float64(summary.OnlineSeconds-summary.PrevOnlineSeconds) / float64(summary.PrevOnlineSeconds) * 100.0)
	}

	// Longest session in period + filtered sessions list
	var allSessions []HostPowerSession
	if rec != nil {
		allSessions = rec.Sessions
	}
	periodEndExcl := endLocal.AddDate(0, 0, 1)
	var filteredItems []HostHistorySessionItem
	var filterDayStart, filterDayEnd time.Time
	hasFilterDate := q.Date != ""
	if hasFilterDate {
		if parsed, err := time.ParseInLocation("2006-01-02", q.Date, local.Location()); err == nil {
			filterDayStart = parsed
			filterDayEnd = parsed.AddDate(0, 0, 1)
		} else {
			hasFilterDate = false
		}
	}

	for idx, s := range allSessions {
		dur := s.DurationSec
		if s.Running {
			if live := int64(now.Sub(s.StartedAt).Seconds()); live > dur {
				dur = live
			}
		}
		sStart := s.StartedAt.Local()
		sEnd := s.EndedAt.Local()
		if s.Running {
			sEnd = local
		} else if s.EndedAt.IsZero() {
			sEnd = sStart.Add(time.Duration(dur) * time.Second)
		}
		if sEnd.After(startLocal) && sStart.Before(periodEndExcl) {
			if dur > summary.LongestSessionSec {
				summary.LongestSessionSec = dur
				summary.LongestSessionDate = sStart.Format("2006-01-02")
				summary.LongestSessionVia = s.Via
			}
		}

		src := inferSessionSource(s)
		if q.Source != "all" && src != q.Source {
			continue
		}
		if hasFilterDate {
			if !sEnd.After(filterDayStart) || !sStart.Before(filterDayEnd) {
				continue
			}
		}
		endedStr := ""
		if !s.Running && !s.EndedAt.IsZero() {
			endedStr = s.EndedAt.Format(time.RFC3339)
		}
		filteredItems = append(filteredItems, HostHistorySessionItem{
			ID:          sessionStableID(s, idx),
			StartedAt:   s.StartedAt.Format(time.RFC3339),
			EndedAt:     endedStr,
			DurationSec: dur,
			Source:      src,
			Via:         s.Via,
			Running:     s.Running,
			AvgCPU:      round1(s.AvgCPU),
			MaxCPU:      round1(s.MaxCPU),
			MaxGPU:      round1(s.MaxGPU),
			MaxTempC:    round1(s.MaxTempC),
			EstNetGB:    round1(s.EstNetGB),
		})
	}

	totalSessions := len(filteredItems)
	startIdx := (q.Page - 1) * q.PageSize
	if startIdx > totalSessions {
		startIdx = totalSessions
	}
	endIdx := startIdx + q.PageSize
	if endIdx > totalSessions {
		endIdx = totalSessions
	}
	pageItems := filteredItems[startIdx:endIdx]
	if pageItems == nil {
		pageItems = []HostHistorySessionItem{}
	}

	// Target day for 24h Gantt strip
	targetDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	if hasFilterDate {
		targetDay = filterDayStart
	}
	targetDateKey := targetDay.Format("2006-01-02")
	dayStat := buildDailyItem(targetDay, dailyMap, todayKey)
	daySegments := buildDaySegments(allSessions, targetDay, now)

	// Metrics points for hardware replay chart
	metrics := HostHistoryMetrics{Granularity: "5m", Points: []HostHistoryMetricPoint{}}
	if rec != nil {
		if hasFilterDate {
			winStart := filterDayStart.UTC()
			winEnd := filterDayEnd.UTC()
			pts := buildMetricPointsFromBuckets(rec.Buckets5m, winStart, winEnd, 5*time.Minute, "15:04")
			gran := "5m"
			if len(pts) < 2 {
				if rawPts := buildMetricPointsFromSamples(rec.Samples, winStart, winEnd, "15:04"); len(rawPts) >= 2 {
					pts = rawPts
					gran = "raw"
				} else if b30 := buildMetricPointsFromBuckets(rec.Buckets30m, winStart, winEnd, 30*time.Minute, "15:04"); len(b30) >= 2 {
					pts = b30
					gran = "30m"
				} else if b2h := buildMetricPointsFromBuckets(rec.Buckets2h, winStart, winEnd, 2*time.Hour, "15:04"); len(b2h) >= 2 {
					pts = b2h
					gran = "2h"
				}
			}
			metrics = HostHistoryMetrics{Granularity: gran, Points: pts}
		} else {
			winStart := startLocal.UTC()
			winEnd := periodEndExcl.UTC()
			switch q.Range {
			case "7d":
				pts := buildMetricPointsFromBuckets(rec.Buckets30m, winStart, winEnd, 30*time.Minute, "01-02 15:04")
				gran := "30m"
				if len(pts) < 2 {
					if b5 := buildMetricPointsFromBuckets(rec.Buckets5m, winStart, winEnd, 5*time.Minute, "01-02 15:04"); len(b5) >= 2 {
						pts = b5
						gran = "5m"
					} else if rawPts := buildMetricPointsFromSamples(rec.Samples, winStart, winEnd, "01-02 15:04"); len(rawPts) >= 2 {
						pts = rawPts
						gran = "raw"
					}
				}
				metrics = HostHistoryMetrics{Granularity: gran, Points: pts}
			default:
				pts := buildMetricPointsFromBuckets(rec.Buckets2h, winStart, winEnd, 2*time.Hour, "01-02 15:04")
				gran := "2h"
				if len(pts) < 2 {
					if b30 := buildMetricPointsFromBuckets(rec.Buckets30m, winStart, winEnd, 30*time.Minute, "01-02 15:04"); len(b30) >= 2 {
						pts = b30
						gran = "30m"
					} else if rawPts := buildMetricPointsFromSamples(rec.Samples, winStart, winEnd, "01-02 15:04"); len(rawPts) >= 2 {
						pts = rawPts
						gran = "raw"
					}
				}
				metrics = HostHistoryMetrics{Granularity: gran, Points: pts}
			}
		}
		if !summary.HasMetrics && len(metrics.Points) > 0 {
			var sumCPU float64
			var cnt int
			for _, p := range metrics.Points {
				if !p.Online {
					continue
				}
				sumCPU += p.CPU
				cnt++
				if p.CPUMax > summary.MaxCPU {
					summary.MaxCPU = p.CPUMax
				}
				if p.GPUMax > summary.MaxGPU {
					summary.MaxGPU = p.GPUMax
				}
			}
			if cnt > 0 {
				summary.AvgCPU = round1(sumCPU / float64(cnt))
				summary.HasMetrics = true
			}
		}
	}

	m.mu.Unlock()

	resp := HostHistoryResponse{
		HostID:         dev.ID,
		Range:          q.Range,
		Year:           q.Year,
		Month:          q.Month,
		SelectedDate:   q.Date,
		DayTargetDate:  targetDateKey,
		DayStat:        dayStat,
		AvailableYears: availYears,
		Summary:        summary,
		Daily:          dailyList,
		Metrics:        metrics,
		DaySegments:    daySegments,
		Sessions: HostHistorySessionsPage{
			Total:    totalSessions,
			Page:     q.Page,
			PageSize: q.PageSize,
			Items:    pageItems,
		},
	}
	if q.Range == "year" {
		resp.Monthly = monthlyMap
	}
	return resp
}

func parseHostHistoryQuery(r *http.Request) HostHistoryQuery {
	q := r.URL.Query()
	year, _ := strconv.Atoi(strings.TrimSpace(q.Get("year")))
	month, _ := strconv.Atoi(strings.TrimSpace(q.Get("month")))
	page, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	pageSize, _ := strconv.Atoi(strings.TrimSpace(q.Get("page_size")))
	return HostHistoryQuery{
		Range:    q.Get("range"),
		Year:     year,
		Month:    month,
		Date:     q.Get("date"),
		Source:   q.Get("source"),
		Page:     page,
		PageSize: pageSize,
	}
}

func (a *Admin) findWOLDeviceByID(id string) (WOLDevice, bool) {
	for _, d := range a.store.Snapshot().Config.WOLDevices {
		if d.ID == id {
			return d, true
		}
	}
	return WOLDevice{}, false
}

func (a *Admin) wolHostHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dev, ok := a.findWOLDeviceByID(id)
	if !ok {
		apiError(w, 404, "未找到对应的局域网主机")
		return
	}
	if a.hostMonitor == nil {
		apiError(w, 500, "监控存储未初始化")
		return
	}
	resp := a.hostMonitor.BuildHistory(dev, parseHostHistoryQuery(r), time.Now().UTC())
	jsonResponse(w, 200, resp)
}

func safeCSVField(s string) string {
	trimmed := strings.TrimLeft(s, " \t")
	if len(trimmed) > 0 && (trimmed[0] == '=' || trimmed[0] == '+' || trimmed[0] == '-' || trimmed[0] == '@') {
		return "'" + s
	}
	return s
}

func safeFilenamePart(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "host"
	}
	return b.String()
}

func (a *Admin) wolHostHistoryExport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	dev, ok := a.findWOLDeviceByID(id)
	if !ok {
		apiError(w, 404, "未找到对应的局域网主机")
		return
	}
	if a.hostMonitor == nil {
		apiError(w, 500, "监控存储未初始化")
		return
	}
	q := parseHostHistoryQuery(r)
	q.ExportAll = true
	resp := a.hostMonitor.BuildHistory(dev, q, time.Now().UTC())

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM for Excel
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"类型", "日期/开始时间", "结束时间", "在线时长(秒)", "在线时长(小时)", "开机次数", "WOL唤醒次数", "来源", "说明", "平均CPU(%)", "峰值CPU(%)", "峰值GPU(%)"})
	for _, d := range resp.Daily {
		_ = cw.Write([]string{
			"每日汇总",
			d.Date,
			"",
			strconv.FormatInt(d.OnlineSeconds, 10),
			fmt.Sprintf("%.2f", float64(d.OnlineSeconds)/3600.0),
			strconv.Itoa(d.BootCount),
			strconv.Itoa(d.WOLBoots),
			"",
			"",
			fmt.Sprintf("%.1f", d.AvgCPU),
			fmt.Sprintf("%.1f", d.MaxCPU),
			fmt.Sprintf("%.1f", d.AvgGPU),
		})
	}
	for _, s := range resp.Sessions.Items {
		endTxt := s.EndedAt
		if s.Running {
			endTxt = "运行中"
		}
		_ = cw.Write([]string{
			"开关机记录",
			s.StartedAt,
			endTxt,
			strconv.FormatInt(s.DurationSec, 10),
			fmt.Sprintf("%.2f", float64(s.DurationSec)/3600.0),
			"",
			"",
			safeCSVField(s.Source),
			safeCSVField(s.Via),
			fmt.Sprintf("%.1f", s.AvgCPU),
			fmt.Sprintf("%.1f", s.MaxCPU),
			fmt.Sprintf("%.1f", s.MaxGPU),
		})
	}
	cw.Flush()

	filename := fmt.Sprintf("gatehome-host-%s-%s.csv", safeFilenamePart(dev.ID), resp.Range)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(200)
	_, _ = w.Write(buf.Bytes())
}
