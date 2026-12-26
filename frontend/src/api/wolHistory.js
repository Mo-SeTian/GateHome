export function formatHostDuration(sec) {
  const s = Math.max(0, Math.floor(Number(sec) || 0))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (h >= 24) {
    const d = Math.floor(h / 24)
    return `${d}天 ${String(h % 24).padStart(2, '0')}h`
  }
  if (h > 0) return `${h}h ${String(m).padStart(2, '0')}m`
  if (m > 0) return `${m}m`
  return s > 0 ? `${s}s` : '0m'
}

export function formatHostHours(sec) {
  return `${((Number(sec) || 0) / 3600).toFixed(1)}h`
}

export function formatHostShortTime(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso)
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  const hh = String(d.getHours()).padStart(2, '0')
  const mi = String(d.getMinutes()).padStart(2, '0')
  return `${mm}-${dd} ${hh}:${mi}`
}

export function weekDayLabel(dow) {
  return ['周日', '周一', '周二', '周三', '周四', '周五', '周六'][Number(dow)] || ''
}

export function computeBarScaleMax(dailyList) {
  let maxHours = 0
  for (const b of dailyList || []) {
    const h = (Number(b?.online_seconds) || 0) / 3600
    if (h > maxHours) maxHours = h
  }
  if (maxHours <= 1) return 1
  if (maxHours <= 2) return 2
  if (maxHours <= 4) return 4
  if (maxHours <= 8) return 8
  if (maxHours <= 12) return 12
  if (maxHours <= 16) return 16
  return 24
}

export function heatLevelForSeconds(sec) {
  const h = (Number(sec) || 0) / 3600
  if (h <= 0) return 0
  if (h < 2.5) return 1
  if (h < 6) return 2
  if (h < 11) return 3
  return 4
}

export function buildYearHeatmapMatrix(year, dailyList) {
  const byDate = new Map()
  for (const item of dailyList || []) {
    if (item?.date) byDate.set(item.date, item)
  }
  const jan1 = new Date(year, 0, 1)
  const startSunday = new Date(jan1)
  startSunday.setDate(jan1.getDate() - jan1.getDay())
  const dec31 = new Date(year, 11, 31)

  const weeks = []
  let lastMonth = -1
  const cursor = new Date(startSunday)
  while (cursor <= dec31 && weeks.length < 54) {
    const weekMonth = cursor.getFullYear() === year ? cursor.getMonth() + 1 : (weeks.length === 0 ? 1 : -1)
    let monthLabel = ''
    if (weekMonth > 0 && weekMonth !== lastMonth) {
      monthLabel = `${weekMonth}月`
      lastMonth = weekMonth
    }
    const cells = []
    for (let r = 0; r < 7; r++) {
      const d = new Date(cursor)
      d.setDate(cursor.getDate() + r)
      if (d.getFullYear() !== year) {
        cells.push({ empty: true, key: `empty-${weeks.length}-${r}` })
        continue
      }
      const dateKey = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
      const stat = byDate.get(dateKey)
      const sec = Number(stat?.online_seconds || 0)
      cells.push({
        empty: false,
        key: dateKey,
        date: dateKey,
        dow: d.getDay(),
        online_seconds: sec,
        boot_count: Number(stat?.boot_count || 0),
        wol_boots: Number(stat?.wol_boots || 0),
        level: heatLevelForSeconds(sec)
      })
    }
    weeks.push({ monthLabel, cells })
    cursor.setDate(cursor.getDate() + 7)
  }
  return weeks
}

export function normalizeLiveSamples(samples) {
  const list = Array.isArray(samples) ? samples : []
  return list.map(s => {
    const d = new Date(s.ts)
    const label = Number.isNaN(d.getTime())
      ? ''
      : `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
    return {
      ts: s.ts,
      label,
      online: true,
      cpu: Number(s.cpu) || 0,
      cpu_max: Number(s.cpu) || 0,
      gpu: Number(s.gpu) || 0,
      gpu_max: Number(s.gpu) || 0,
      ram: Number(s.ram) || 0,
      ram_max: Number(s.ram) || 0,
      cpu_temp_c: Number(s.cpu_temp_c) || 0,
      gpu_temp_c: Number(s.gpu_temp_c) || 0,
      gpu_power_w: Number(s.gpu_power_w) || 0,
      rx_mbps: Number(s.rx_mbps) || 0,
      tx_mbps: Number(s.tx_mbps) || 0
    }
  })
}

export function computeMetricStats(points, key) {
  const vals = []
  for (const p of points || []) {
    if (!p?.online) continue
    const v = Number(p[key])
    if (Number.isFinite(v)) vals.push(v)
  }
  if (!vals.length) return { count: 0, min: 0, avg: 0, max: 0 }
  let min = vals[0]
  let max = vals[0]
  let sum = 0
  for (const v of vals) {
    if (v < min) min = v
    if (v > max) max = v
    sum += v
  }
  return {
    count: vals.length,
    min: Math.round(min * 10) / 10,
    avg: Math.round((sum / vals.length) * 10) / 10,
    max: Math.round(max * 10) / 10
  }
}

export function buildMetricSegments(points, key, peakKey, scale, maxVal, xOf, yOf) {
  const groups = []
  let current = []
  for (let i = 0; i < (points || []).length; i++) {
    const p = points[i]
    if (p?.online) {
      const val = (Number(p[key]) || 0) * scale
      const peak = peakKey ? (Number(p[peakKey]) || Number(p[key]) || 0) * scale : null
      current.push({ i, v: Math.min(maxVal, Math.max(0, val)), peak: peak === null ? null : Math.min(maxVal, Math.max(0, peak)) })
    } else if (current.length) {
      groups.push(current)
      current = []
    }
  }
  if (current.length) groups.push(current)

  return groups.map(seg => {
    const line = seg.map((pt, idx) => `${idx === 0 ? 'M' : 'L'} ${xOf(pt.i).toFixed(1)} ${yOf(pt.v).toFixed(1)}`).join(' ')
    let band = ''
    if (peakKey && seg.length >= 2 && seg.some(pt => pt.peak !== null && pt.peak > pt.v + 0.1)) {
      const top = seg.map(pt => `${xOf(pt.i).toFixed(1)},${yOf(pt.peak).toFixed(1)}`).join(' L ')
      const bot = [...seg].reverse().map(pt => `${xOf(pt.i).toFixed(1)},${yOf(pt.v).toFixed(1)}`).join(' L ')
      band = `M ${top} L ${bot} Z`
    }
    return { line, band, single: seg.length === 1 ? { x: xOf(seg[0].i), y: yOf(seg[0].v) } : null }
  })
}
