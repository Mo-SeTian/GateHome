import assert from 'node:assert/strict'
import test from 'node:test'
import {
  buildMetricSegments,
  buildYearHeatmapMatrix,
  computeBarScaleMax,
  computeMetricStats,
  formatHostDuration,
  heatLevelForSeconds,
  normalizeLiveSamples
} from './wolHistory.js'

test('formatHostDuration handles seconds, minutes, hours and multi-day durations', () => {
  assert.equal(formatHostDuration(0), '0m')
  assert.equal(formatHostDuration(45), '45s')
  assert.equal(formatHostDuration(600), '10m')
  assert.equal(formatHostDuration(3660), '1h 01m')
  assert.equal(formatHostDuration(90000), '1天 01h')
})

test('computeBarScaleMax adapts cleanly to peak daily hours', () => {
  assert.equal(computeBarScaleMax([{ online_seconds: 1800 }]), 1)
  assert.equal(computeBarScaleMax([{ online_seconds: 5400 }]), 2)
  assert.equal(computeBarScaleMax([{ online_seconds: 3 * 3600 }]), 4)
  assert.equal(computeBarScaleMax([{ online_seconds: 6.5 * 3600 }]), 8)
  assert.equal(computeBarScaleMax([{ online_seconds: 10 * 3600 }]), 12)
  assert.equal(computeBarScaleMax([{ online_seconds: 15 * 3600 }]), 16)
  assert.equal(computeBarScaleMax([{ online_seconds: 22 * 3600 }]), 24)
})

test('buildYearHeatmapMatrix generates complete year cells with expected heat levels', () => {
  assert.equal(heatLevelForSeconds(0), 0)
  assert.equal(heatLevelForSeconds(3600), 1)
  assert.equal(heatLevelForSeconds(4 * 3600), 2)
  assert.equal(heatLevelForSeconds(8 * 3600), 3)
  assert.equal(heatLevelForSeconds(13 * 3600), 4)

  const weeks = buildYearHeatmapMatrix(2026, [
    { date: '2026-01-01', online_seconds: 4 * 3600, boot_count: 1, wol_boots: 1 },
    { date: '2026-12-26', online_seconds: 12 * 3600, boot_count: 2, wol_boots: 1 }
  ])
  assert.ok(weeks.length >= 52 && weeks.length <= 54)
  const cells = weeks.flatMap(w => w.cells).filter(c => !c.empty)
  assert.equal(cells.length, 365)
  assert.equal(cells.find(c => c.date === '2026-01-01')?.level, 2)
  assert.equal(cells.find(c => c.date === '2026-12-26')?.level, 4)
})

test('buildMetricSegments splits offline gaps and builds peak envelope bands', () => {
  const points = [
    { online: true, cpu: 20, cpu_max: 45 },
    { online: true, cpu: 30, cpu_max: 60 },
    { online: false },
    { online: true, cpu: 50, cpu_max: 50 },
    { online: true, cpu: 40, cpu_max: 70 }
  ]
  const segs = buildMetricSegments(points, 'cpu', 'cpu_max', 1, 100, i => i * 10, v => 100 - v)
  assert.equal(segs.length, 2)
  assert.ok(segs[0].line.startsWith('M 0.0 80.0 L 10.0 70.0'))
  assert.ok(segs[0].band.includes('Z'))
  assert.ok(segs[1].line.startsWith('M 30.0 50.0 L 40.0 60.0'))

  const stats = computeMetricStats(points, 'cpu')
  assert.deepEqual(stats, { count: 4, min: 20, avg: 35, max: 50 })

  const live = normalizeLiveSamples([{ ts: '2026-12-26T10:05:00Z', cpu: 25.5, gpu: 10, ram: 60, rx_mbps: 12.4, tx_mbps: 1.5 }])
  assert.equal(live.length, 1)
  assert.equal(live[0].online, true)
  assert.equal(live[0].rx_mbps, 12.4)
})
