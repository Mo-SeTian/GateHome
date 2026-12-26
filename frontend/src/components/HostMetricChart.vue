<template>
  <div class="metric-chart-root">
    <div class="metric-top-row">
      <div v-if="showModeTabs" class="metric-mode-tabs" role="tablist" aria-label="硬件指标维度">
        <button
          v-for="tab in modeTabs"
          :key="tab.id"
          type="button"
          role="tab"
          class="metric-mode-btn"
          :class="{ active: mode === tab.id }"
          :aria-selected="mode === tab.id"
          @click="mode = tab.id"
        >
          {{ tab.label }}
        </button>
      </div>
      <div class="series-pills">
        <button
          v-for="s in activeConfig.series"
          :key="s.key"
          type="button"
          class="series-pill"
          :class="{ off: !visible[s.key] }"
          @click="visible[s.key] = !visible[s.key]"
        >
          <span class="dot-sm" :style="{ background: s.color }"></span>
          <span>{{ s.label }}</span>
        </button>
      </div>
    </div>

    <div v-if="points.length >= 2" class="svg-shell" @mouseleave="clearHover">
      <div class="chart-stage">
        <div class="y-axis-html mono" :style="{ height: compact ? '142px' : '188px' }" aria-hidden="true">
          <span v-for="(tick, idx) in yGridTicks" :key="idx">{{ tick.label }}</span>
        </div>
        <div class="svg-col">
          <svg
            ref="svgRef"
            class="metric-svg"
            :style="{ height: compact ? '142px' : '188px' }"
            :viewBox="`0 0 ${W} ${H}`"
            preserveAspectRatio="none"
            role="img"
            :aria-label="ariaLabel"
            @mousemove="onPointerMove"
            @touchmove.passive="onTouchMove"
            @touchend="clearHover"
          >
            <defs>
              <pattern :id="patternId" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
                <line x1="0" y1="0" x2="0" y2="8" stroke="rgba(148,163,184,0.22)" stroke-width="2" />
              </pattern>
            </defs>

            <!-- Y grid lines -->
            <line
              v-for="(tick, idx) in yGridTicks"
              :key="idx"
              :x1="PAD_L"
              :y1="tick.y"
              :x2="W - PAD_R"
              :y2="tick.y"
              class="grid-line"
              vector-effect="non-scaling-stroke"
            />

            <!-- Offline gaps -->
            <rect
              v-for="(gap, idx) in offlineSpans"
              :key="`gap-${idx}`"
              :x="gap.x"
              :y="PAD_T"
              :width="gap.w"
              :height="plotH"
              :fill="`url(#${patternId})`"
              rx="3"
            />

            <!-- Series peak envelopes & polylines -->
            <g v-for="s in renderedSeries" :key="s.key">
              <template v-for="(seg, idx) in s.segments" :key="`${s.key}-${idx}`">
                <path v-if="seg.band && showPeakBand" :d="seg.band" :fill="s.color" opacity="0.14" />
                <path
                  v-if="seg.line && !seg.single"
                  :d="seg.line"
                  fill="none"
                  :stroke="s.color"
                  stroke-width="2.2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  vector-effect="non-scaling-stroke"
                />
                <circle v-if="seg.single" :cx="seg.single.x" :cy="seg.single.y" r="3" :fill="s.color" />
              </template>
            </g>

            <!-- Hover crosshair & dots -->
            <g v-if="hoverIdx !== null && hoverPoint">
              <line
                :x1="xOf(hoverIdx)"
                :y1="PAD_T"
                :x2="xOf(hoverIdx)"
                :y2="PAD_T + plotH"
                class="crosshair-line"
                vector-effect="non-scaling-stroke"
              />
              <template v-if="hoverPoint.online">
                <circle
                  v-for="dot in hoverDots"
                  :key="dot.key"
                  :cx="dot.x"
                  :cy="dot.y"
                  r="4"
                  :fill="dot.color"
                  stroke="#ffffff"
                  stroke-width="1.5"
                  vector-effect="non-scaling-stroke"
                />
              </template>
            </g>
          </svg>

          <div class="x-axis-html mono" aria-hidden="true">
            <span
              v-for="(xt, idx) in xTicks"
              :key="`xt-${idx}`"
              :class="{ 'hide-xs': idx === 1 || idx === 3 }"
            >
              {{ xt.label }}
            </span>
          </div>
        </div>
      </div>

      <!-- Floating Hover Readout -->
      <div
        v-if="hoverIdx !== null && hoverPoint"
        class="hover-tooltip"
        :style="tooltipStyle"
      >
        <div class="tt-head mono">
          <span>{{ hoverTitle }}</span>
          <span v-if="!hoverPoint.online" class="badge badge-warn">离线时段</span>
        </div>
        <template v-if="hoverPoint.online">
          <div v-for="row in hoverRows" :key="row.key" class="tt-row">
            <span class="tt-key">
              <span class="dot-sm" :style="{ background: row.color }"></span>
              <span>{{ row.label }}</span>
            </span>
            <span class="mono tt-val">
              {{ row.value }}{{ row.unit }}
              <span v-if="row.peakText" class="tt-peak">{{ row.peakText }}</span>
            </span>
          </div>
        </template>
        <div v-else class="tt-offline">该时段主机已关机或未上报心跳</div>
      </div>
    </div>

    <p v-else class="form-note empty-chart-note">
      {{ emptyText || `当前窗口已记录 ${points.length} 个采样点，积累 2 个以上点后自动绘制交互曲线。` }}
    </p>

    <div v-if="points.length >= 2 && statChips.length" class="metric-stats-row">
      <div v-for="chip in statChips" :key="chip.key" class="stat-chip mono">
        <span class="dot-sm" :style="{ background: chip.color }"></span>
        <span>{{ chip.label }}</span>
        <span>均 <strong>{{ chip.avg }}{{ chip.unit }}</strong></span>
        <span>峰 <strong>{{ chip.max }}{{ chip.unit }}</strong></span>
        <span>低 <strong>{{ chip.min }}{{ chip.unit }}</strong></span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, reactive, ref, useId } from 'vue'
import { buildMetricSegments, computeMetricStats } from '@/api/wolHistory'

const props = defineProps({
  points: { type: Array, default: () => [] },
  titlePrefix: { type: String, default: '' },
  compact: { type: Boolean, default: false },
  showModeTabs: { type: Boolean, default: true },
  showPeakBand: { type: Boolean, default: true },
  emptyText: { type: String, default: '' },
  ariaLabel: { type: String, default: '主机硬件负载趋势图' }
})

const patternId = `wol-offline-${useId()}`
const W = 800
const H = 180
const PAD_L = 4
const PAD_R = 4
const PAD_T = 8
const PAD_B = 8
const plotW = W - PAD_L - PAD_R
const plotH = H - PAD_T - PAD_B

const mode = ref('compute')
const modeTabs = [
  { id: 'compute', label: '计算负载' },
  { id: 'thermal', label: '温度与功耗' },
  { id: 'network', label: '网络吞吐' }
]

const visible = reactive({
  cpu: true,
  gpu: true,
  ram: true,
  cpu_temp_c: true,
  gpu_temp_c: true,
  gpu_power_w: true,
  rx_mbps: true,
  tx_mbps: true
})

const activeConfig = computed(() => {
  if (mode.value === 'thermal') {
    const maxPower = Math.max(
      120,
      ...props.points.filter(p => p?.online).map(p => Number(p.gpu_power_w) || 0)
    )
    const powerScale = 100 / Math.max(120, maxPower)
    return {
      maxVal: 120,
      yTicks: ['120', '60', '0'],
      series: [
        { key: 'cpu_temp_c', label: 'CPU 温度', unit: '°C', color: '#6366f1', scale: 1 },
        { key: 'gpu_temp_c', label: 'GPU 温度', unit: '°C', color: '#f97316', scale: 1 },
        { key: 'gpu_power_w', label: 'GPU 功耗', unit: 'W', color: '#10b981', scale: powerScale }
      ]
    }
  }
  if (mode.value === 'network') {
    let maxNet = 10
    for (const p of props.points) {
      if (!p?.online) continue
      maxNet = Math.max(maxNet, Number(p.rx_mbps) || 0, Number(p.tx_mbps) || 0)
    }
    const ceilNet = maxNet <= 10 ? 10 : maxNet <= 50 ? 50 : maxNet <= 100 ? 100 : Math.ceil(maxNet / 50) * 50
    return {
      maxVal: ceilNet,
      yTicks: [`${ceilNet}`, `${ceilNet / 2}`, '0'],
      series: [
        { key: 'rx_mbps', label: '下行 Rx', unit: ' MB/s', color: '#06b6d4', scale: 1 },
        { key: 'tx_mbps', label: '上行 Tx', unit: ' MB/s', color: '#a855f7', scale: 1 }
      ]
    }
  }
  return {
    maxVal: 100,
    yTicks: ['100%', '50%', '0%'],
    series: [
      { key: 'cpu', peakKey: 'cpu_max', label: 'CPU', unit: '%', color: '#6366f1', scale: 1 },
      { key: 'gpu', peakKey: 'gpu_max', label: 'GPU', unit: '%', color: '#f97316', scale: 1 },
      { key: 'ram', peakKey: 'ram_max', label: '内存', unit: '%', color: '#10b981', scale: 1 }
    ]
  }
})

function xOf(idx) {
  const n = props.points.length
  if (n <= 1) return PAD_L
  return PAD_L + (idx / (n - 1)) * plotW
}

function yOf(val) {
  const maxVal = activeConfig.value.maxVal || 100
  const clamped = Math.min(maxVal, Math.max(0, Number(val) || 0))
  return PAD_T + plotH - (clamped / maxVal) * plotH
}

const yGridTicks = computed(() => {
  const labels = activeConfig.value.yTicks
  return [0, 0.5, 1].map((r, i) => ({
    y: PAD_T + r * plotH,
    label: labels[i]
  }))
})

const xTicks = computed(() => {
  const list = props.points
  if (list.length < 2) return []
  return [0, 0.25, 0.5, 0.75, 1].map(r => {
    const idx = Math.round(r * (list.length - 1))
    return {
      x: xOf(idx),
      anchor: r === 0 ? 'start' : r === 1 ? 'end' : 'middle',
      label: list[idx]?.label || ''
    }
  })
})

const offlineSpans = computed(() => {
  const spans = []
  let start = -1
  const list = props.points
  for (let i = 0; i < list.length; i++) {
    if (!list[i]?.online && start === -1) start = i
    if ((list[i]?.online || i === list.length - 1) && start !== -1) {
      const end = list[i]?.online ? i - 1 : i
      const x1 = xOf(start)
      const x2 = xOf(end)
      spans.push({ x: x1, w: Math.max(8, x2 - x1) })
      start = -1
    }
  }
  return spans
})

const renderedSeries = computed(() =>
  activeConfig.value.series
    .filter(s => visible[s.key])
    .map(s => ({
      ...s,
      segments: buildMetricSegments(
        props.points,
        s.key,
        props.showPeakBand ? s.peakKey : null,
        s.scale,
        activeConfig.value.maxVal,
        xOf,
        yOf
      )
    }))
)

const statChips = computed(() =>
  activeConfig.value.series
    .filter(s => visible[s.key])
    .map(s => {
      const st = computeMetricStats(props.points, s.key)
      return { ...s, ...st }
    })
)

const svgRef = ref(null)
const hoverIdx = ref(null)
const hoverPctX = ref(0.5)

function updateHoverFromClientX(clientX) {
  const el = svgRef.value
  if (!el || props.points.length < 2) return
  const rect = el.getBoundingClientRect()
  if (!rect.width) return
  const relX = ((clientX - rect.left) / rect.width) * W
  const clamped = Math.max(PAD_L, Math.min(W - PAD_R, relX))
  const ratio = (clamped - PAD_L) / plotW
  hoverIdx.value = Math.round(ratio * (props.points.length - 1))
  hoverPctX.value = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width))
}

function onPointerMove(e) {
  updateHoverFromClientX(e.clientX)
}

function onTouchMove(e) {
  if (e.touches?.[0]) updateHoverFromClientX(e.touches[0].clientX)
}

function clearHover() {
  hoverIdx.value = null
}

const hoverPoint = computed(() => (hoverIdx.value === null ? null : props.points[hoverIdx.value] || null))

const hoverTitle = computed(() => {
  const p = hoverPoint.value
  if (!p) return ''
  return props.titlePrefix ? `${props.titlePrefix} · ${p.label}` : (p.label || p.ts || '')
})

const hoverDots = computed(() => {
  const p = hoverPoint.value
  if (!p?.online || hoverIdx.value === null) return []
  const x = xOf(hoverIdx.value)
  return activeConfig.value.series
    .filter(s => visible[s.key])
    .map(s => ({
      key: s.key,
      color: s.color,
      x,
      y: yOf((Number(p[s.key]) || 0) * s.scale)
    }))
})

const hoverRows = computed(() => {
  const p = hoverPoint.value
  if (!p?.online) return []
  return activeConfig.value.series
    .filter(s => visible[s.key])
    .map(s => {
      const val = Number(p[s.key]) || 0
      const peak = s.peakKey ? Number(p[s.peakKey]) || 0 : 0
      const peakText = props.showPeakBand && s.peakKey && peak > val + 0.2 ? `(峰 ${peak.toFixed(1)}${s.unit})` : ''
      return {
        key: s.key,
        label: s.label,
        color: s.color,
        unit: s.unit,
        value: val.toFixed(1),
        peakText
      }
    })
})

const tooltipStyle = computed(() => {
  const flipLeft = hoverPctX.value > 0.62
  return flipLeft
    ? { right: `${Math.max(12, Math.round((1 - hoverPctX.value) * 100) + 3)}%`, left: 'auto' }
    : { left: `${Math.max(10, Math.round(hoverPctX.value * 100) + 3)}%`, right: 'auto' }
})
</script>

<style scoped>
.metric-chart-root {
  display: grid;
  gap: 10px;
  min-width: 0;
}
.metric-top-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.metric-mode-tabs {
  display: inline-flex;
  padding: 3px;
  border-radius: 10px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  gap: 3px;
}
.metric-mode-btn {
  padding: 5px 11px;
  border-radius: 7px;
  border: 0;
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}
.metric-mode-btn:hover { color: var(--ink); }
.metric-mode-btn.active {
  background: var(--brand);
  color: #fff;
}
.series-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.series-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font: inherit;
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
}
.series-pill.off { opacity: 0.38; }
.dot-sm { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; }

.svg-shell {
  position: relative;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  padding: 10px 12px 8px 8px;
  overflow: hidden;
  min-width: 0;
}
.chart-stage {
  display: grid;
  grid-template-columns: 38px minmax(0, 1fr);
  gap: 8px;
  align-items: start;
}
.y-axis-html {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: flex-end;
  padding: 2px 0;
  font-size: 10.5px;
  line-height: 1;
  color: var(--muted);
  user-select: none;
}
.svg-col {
  display: grid;
  gap: 6px;
  min-width: 0;
}
.x-axis-html {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 10.5px;
  color: var(--muted);
  user-select: none;
}
.x-axis-html span { white-space: nowrap; }
.metric-svg {
  width: 100%;
  display: block;
  cursor: crosshair;
  touch-action: pan-y;
}
.grid-line {
  stroke: var(--line);
  stroke-dasharray: 4 4;
  stroke-width: 1;
}
@media (max-width: 560px) {
  .x-axis-html .hide-xs { display: none; }
}
.crosshair-line {
  stroke: var(--brand-light);
  stroke-width: 1.25;
  stroke-dasharray: 3 3;
}

.hover-tooltip {
  position: absolute;
  top: 10px;
  z-index: 6;
  pointer-events: none;
  min-width: 168px;
  max-width: 240px;
  padding: 8px 10px;
  border-radius: 10px;
  background: var(--popover-bg);
  border: 1px solid var(--card-border-hover);
  box-shadow: var(--shadow-card);
  font-size: 11.5px;
}
.tt-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-weight: 700;
  color: var(--ink);
  margin-bottom: 5px;
}
.tt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 2px;
  color: var(--ink-secondary);
}
.tt-key {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
}
.tt-val { font-weight: 650; color: var(--ink); }
.tt-peak { font-weight: 400; color: var(--muted); margin-left: 3px; }
.tt-offline { color: var(--muted); font-size: 11px; }

.metric-stats-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.stat-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 4px 10px;
  border-radius: 8px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  font-size: 11.5px;
  color: var(--muted);
}
.stat-chip strong { color: var(--ink); font-weight: 650; }
.empty-chart-note { margin: 4px 0; }
.mono { font-family: var(--mono); font-variant-numeric: tabular-nums; }
</style>
