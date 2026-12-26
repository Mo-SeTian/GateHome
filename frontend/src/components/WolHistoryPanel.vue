<template>
  <div class="history-workspace">
    <!-- Range Control Bar -->
    <SpotlightCard class="range-card">
      <div class="range-bar">
        <div class="range-left">
          <div class="segmented" role="group" aria-label="历史时间粒度">
            <button
              v-for="item in rangeOptions"
              :key="item.id"
              type="button"
              class="seg-btn"
              :class="{ active: range === item.id }"
              @click="setRange(item.id)"
            >
              {{ item.label }}
            </button>
          </div>

          <div v-if="range === 'month'" class="ym-ctrl" role="group" aria-label="选择统计年月">
            <button type="button" class="ym-btn" aria-label="上个月" @click="shiftMonth(-1)">‹</button>
            <select v-model.number="selectedYear" class="ym-select" aria-label="选择年份">
              <option v-for="y in availableYears" :key="y" :value="y">{{ y }}年</option>
            </select>
            <select v-model.number="selectedMonth" class="ym-select" aria-label="选择月份">
              <option v-for="m in 12" :key="m" :value="m">{{ m }}月</option>
            </select>
            <button type="button" class="ym-btn" aria-label="下个月" :disabled="isCurrentMonth" @click="shiftMonth(1)">›</button>
            <button type="button" class="ym-btn ym-today" @click="goCurrentMonth">本月</button>
          </div>

          <div v-else-if="range === 'year'" class="ym-ctrl" role="group" aria-label="选择统计年份">
            <select v-model.number="selectedYear" class="ym-select" aria-label="选择年份">
              <option v-for="y in availableYears" :key="y" :value="y">{{ y }} 全年</option>
            </select>
          </div>
        </div>

        <div class="range-right">
          <label class="toggle-chip">
            <input v-model="showCompare" type="checkbox" />
            <span>显示周期环比</span>
          </label>
          <a
            :href="exportURL"
            class="btn btn-secondary btn-sm"
            download
          >
            <Download :size="13" aria-hidden="true" />
            <span>导出 CSV</span>
          </a>
        </div>
      </div>
    </SpotlightCard>

    <p v-if="loadError" class="report-error" role="alert">{{ loadError }}</p>

    <!-- 5-Card Summary Strip -->
    <section class="summary-grid" aria-label="历史周期统计摘要">
      <SpotlightCard class="sum-card">
        <div class="sum-head">
          <span>{{ rangeTitle }}总在线</span>
          <span
            v-if="showCompare && summary.has_prev_compare"
            class="mono"
            :class="summary.online_delta_pct >= 0 ? 'delta-up' : 'delta-down'"
          >
            {{ summary.online_delta_pct >= 0 ? '↑' : '↓' }} {{ Math.abs(summary.online_delta_pct).toFixed(1) }}%
          </span>
        </div>
        <div class="sum-val mono">{{ formatHostHours(summary.online_seconds) }}</div>
        <div class="sum-sub">
          <span>{{ summary.active_days }} / {{ summary.total_days || daily.length }} 天有开机</span>
          <span class="mono">{{ activeDayPct }}% 活跃</span>
        </div>
      </SpotlightCard>

      <SpotlightCard class="sum-card">
        <div class="sum-head">
          <span>日均在线时长</span>
          <span v-if="showCompare && summary.has_prev_compare" class="mono muted-val">
            上期 {{ prevAvgHoursText }}
          </span>
        </div>
        <div class="sum-val mono">{{ avgHours.toFixed(1) }}h<span class="sum-unit"> / 天</span></div>
        <div class="sum-sub">
          <span>开机日均值</span>
          <span class="mono">{{ activeAvgHoursText }}</span>
        </div>
      </SpotlightCard>

      <SpotlightCard class="sum-card">
        <div class="sum-head">
          <span>累计开机次数</span>
          <span
            v-if="showCompare && summary.prev_boot_count > 0"
            class="mono"
            :class="bootDelta >= 0 ? 'delta-up' : 'delta-down'"
          >
            {{ bootDelta >= 0 ? `+${bootDelta}` : bootDelta }} 次
          </span>
        </div>
        <div class="sum-val mono">{{ summary.boot_count || 0 }}<span class="sum-unit"> 次</span></div>
        <div class="sum-sub">
          <span>WOL 远程唤醒</span>
          <span class="mono brand-text">{{ summary.wol_boot_count || 0 }} 次 ({{ wolPct }}%)</span>
        </div>
      </SpotlightCard>

      <SpotlightCard class="sum-card">
        <div class="sum-head">
          <span>最长单次运行</span>
          <span class="mono">{{ summary.longest_session_date ? summary.longest_session_date.slice(5) : '—' }}</span>
        </div>
        <div class="sum-val mono">{{ summary.longest_session_sec ? formatHostDuration(summary.longest_session_sec) : '—' }}</div>
        <div class="sum-sub">
          <span class="ellipsis-text">{{ summary.longest_session_via || '当前周期暂无会话' }}</span>
        </div>
      </SpotlightCard>

      <SpotlightCard class="sum-card">
        <div class="sum-head">
          <span>{{ hasAgentData ? '周期计算负载' : '状态探活质量' }}</span>
          <span class="mono">{{ hasAgentData ? 'Agent' : 'TCP' }}</span>
        </div>
        <div class="sum-val mono">
          <template v-if="hasAgentData">{{ summary.has_metrics ? `${summary.avg_cpu}%` : '—' }}</template>
          <template v-else>{{ telemetry.probe_latency_ms ? `${telemetry.probe_latency_ms} ms` : `${activeDayPct}%` }}</template>
        </div>
        <div class="sum-sub">
          <template v-if="hasAgentData">
            <span>CPU 均值 · 峰值</span>
            <span class="mono">{{ summary.has_metrics ? `${summary.max_cpu}%` : '待采样' }}</span>
          </template>
          <template v-else>
            <span>{{ device.ip || '仅 WOL 唤醒' }}</span>
            <span class="mono">{{ activeDayPct }}% 活跃</span>
          </template>
        </div>
      </SpotlightCard>
    </section>

    <!-- Online Pattern Card: Bar Chart OR Year Heatmap -->
    <SpotlightCard class="panel-card">
      <div class="sec-head">
        <div class="sec-title-wrap">
          <h3>{{ range === 'year' ? `${selectedYear} 全年在线热力图与月度分布` : `每日在线时长分布 · ${rangeTitle}` }}</h3>
          <template v-if="selectedDate">
            <span class="badge badge-brand mono">已下钻：{{ selectedDate }}</span>
            <button type="button" class="ym-btn ym-clear" @click="clearSelectedDate">取消单日锁定</button>
          </template>
          <span v-else class="sec-sub">点击任意日期柱子或热力格，下方自动联动回放当日详情</span>
        </div>
        <div v-if="range !== 'year'" class="bar-head-tools">
          <span v-if="avgHours > 0" class="avg-legend mono">
            <i class="avg-dash" aria-hidden="true"></i>
            <span>日均 {{ avgHours.toFixed(1) }}h</span>
          </span>
          <label class="toggle-chip compact-chip">
            <input v-model="showBootDots" type="checkbox" />
            <span>显示开机次数微点</span>
          </label>
        </div>
      </div>

      <!-- Bar Chart View -->
      <div v-if="range !== 'year'" class="bar-chart-box" @mouseleave="hideHoverTip">
        <div class="bar-yaxis mono" aria-hidden="true">
          <span v-for="tick in barYTicks" :key="tick">{{ tick }}</span>
        </div>
        <div class="bar-plot">
          <div class="bar-gridlines" aria-hidden="true">
            <span></span>
            <span></span>
            <span></span>
          </div>
          <div v-if="avgHours > 0" class="avg-line" :style="avgLineStyle" aria-hidden="true"></div>
          <div class="bar-chart" role="group" aria-label="按日在线时长柱状图">
            <button
              v-for="(bar, idx) in daily"
              :key="bar.date"
              type="button"
              class="bar-col"
              :class="{ sel: selectedDate === bar.date, 'user-sel': selectedDate === bar.date }"
              :aria-pressed="selectedDate === bar.date"
              :title="`${bar.date} · 在线 ${formatHostDuration(bar.online_seconds)} · 开机 ${bar.boot_count} 次`"
              @mouseenter="showDayTip($event, bar)"
              @mousemove="moveHoverTip($event)"
              @mouseleave="hideHoverTip"
              @click="toggleSelectDate(bar.date)"
            >
              <span class="bar-track">
                <span class="boot-dots" aria-hidden="true">
                  <template v-if="showBootDots && bar.boot_count > 0">
                    <span v-for="n in Math.min(3, bar.boot_count)" :key="n" class="boot-dot"></span>
                  </template>
                </span>
                <span class="bar-pill" :class="{ zero: bar.online_seconds <= 0 }" :style="{ height: barHeightPct(bar) }"></span>
              </span>
              <span class="bar-lbl mono">{{ barLabelText(bar, idx) }}</span>
            </button>
          </div>
        </div>
      </div>

      <!-- Year Heatmap View -->
      <div v-else class="year-wrap">
        <div class="month-mini-grid">
          <button
            v-for="m in monthlyItems"
            :key="m.month"
            type="button"
            class="month-mini-btn"
            :title="`点击进入 ${selectedYear} 年 ${m.month} 月柱状图`"
            @click="jumpToMonth(m.month)"
          >
            <span class="month-mini-lbl">{{ m.month }}月</span>
            <span class="month-mini-val mono">{{ Math.round((m.online_seconds || 0) / 3600) }}h</span>
            <span class="month-mini-bar">
              <span :style="{ width: `${Math.round(((m.online_seconds || 0) / maxMonthlySec) * 100)}%` }"></span>
            </span>
          </button>
        </div>

        <div class="heatmap-scroll" @mouseleave="hideHoverTip">
          <div class="heatmap-inner">
            <div class="heatmap-months" :style="heatmapGridCols">
              <span></span>
              <span v-for="(w, wi) in yearWeeks" :key="`hm-m-${wi}`" class="hm-month-lbl">{{ w.monthLabel }}</span>
            </div>
            <div class="heatmap-grid" :style="heatmapGridCols">
              <template v-for="rowIdx in 7" :key="`hm-row-${rowIdx}`">
                <span class="hm-wday">{{ (rowIdx - 1) % 2 === 1 ? weekDayChars[rowIdx - 1] : '' }}</span>
                <template v-for="(w, wi) in yearWeeks" :key="`hm-c-${rowIdx}-${wi}`">
                  <span v-if="w.cells[rowIdx - 1]?.empty" class="hm-spacer"></span>
                  <button
                    v-else
                    type="button"
                    class="hm-cell"
                    :class="[`hm-l${w.cells[rowIdx - 1].level}`, { selected: selectedDate === w.cells[rowIdx - 1].date }]"
                    :aria-label="`${w.cells[rowIdx - 1].date} 在线 ${formatHostDuration(w.cells[rowIdx - 1].online_seconds)}`"
                    @mouseenter="showDayTip($event, w.cells[rowIdx - 1])"
                    @mousemove="moveHoverTip($event)"
                    @mouseleave="hideHoverTip"
                    @click="toggleSelectDate(w.cells[rowIdx - 1].date)"
                  ></button>
                </template>
              </template>
            </div>
          </div>
          <div class="heatmap-legend">
            <span>提示：点击上方月份卡片可切入该月柱状图，点击任意热力格可下钻查看当日 24 小时时段轨</span>
            <span class="legend-scale">
              少
              <span class="hm-cell hm-l0 static"></span>
              <span class="hm-cell hm-l1 static"></span>
              <span class="hm-cell hm-l2 static"></span>
              <span class="hm-cell hm-l3 static"></span>
              <span class="hm-cell hm-l4 static"></span>
              多 (11h+)
            </span>
          </div>
        </div>
      </div>
    </SpotlightCard>

    <!-- Hardware Metric Replay Card (Agent only; graceful notice for probe mode) -->
    <SpotlightCard v-if="hasAgentData" class="panel-card">
      <div class="sec-head">
        <div class="sec-title-wrap">
          <h3>硬件负载历史回放</h3>
          <span class="badge badge-brand mono">{{ selectedDate ? `${selectedDate} 全天 (00:00–24:00)` : `${rangeTitle} 聚合走势` }}</span>
          <span class="badge badge-neutral mono">{{ granularityLabel }}</span>
        </div>
        <span class="sec-sub">斜纹区间代表离线断层 · 鼠标悬停可精准读数</span>
      </div>
      <HostMetricChart
        :points="metricPoints"
        :title-prefix="selectedDate || rangeTitle"
        :show-peak-band="metrics.granularity !== 'raw'"
        empty-text="当前时间窗口暂无足够的硬件采样记录（Windows 小软件持续上报后会自动归档 5m / 30m / 2h 历史曲线）。"
      />
    </SpotlightCard>

    <div v-else class="probe-notice">
      <span>当前主机使用无侵入 TCP 探活模式，已自动隐藏硬件负载曲线并保留完整的在线热力图、24 小时时段轨与开关机台账。</span>
      <button type="button" class="btn btn-secondary btn-sm" @click="$emit('open-agent', device)">部署 Windows 小软件</button>
    </div>

    <!-- 24h Day Gantt Strip + Filterable Paginated Sessions Ledger -->
    <SpotlightCard class="panel-card">
      <div class="sec-head">
        <div class="sec-title-wrap">
          <h3>开关机历史台账与 24 小时时段分布</h3>
          <span class="badge mono" :class="selectedDate ? 'badge-brand' : 'badge-neutral'">
            {{ selectedDate ? `${selectedDate.slice(5)} 当日 (${sessionsPage.total})` : `共 ${sessionsPage.total} 条` }}
          </span>
        </div>
        <button v-if="selectedDate" type="button" class="ym-btn ym-clear" @click="clearSelectedDate">查看全部</button>
      </div>

      <!-- 24h Gantt Strip -->
      <div class="gantt-box">
        <div class="gantt-head">
          <strong class="mono">{{ dayTargetDate }}{{ isTargetToday ? '（今日）' : '' }} · 24 小时在线时段轨</strong>
          <span class="sec-sub mono">
            累计在线 <strong>{{ formatHostDuration(dayStat.online_seconds) }}</strong> · 开机 <strong>{{ dayStat.boot_count || 0 }}</strong> 次
          </span>
        </div>
        <div class="gantt-track" role="img" :aria-label="`${dayTargetDate} 24 小时在线时段分布`">
          <button
            v-for="seg in daySegments"
            :key="seg.session_id + '-' + seg.start_min"
            type="button"
            class="gantt-seg"
            :class="{ wol: seg.source === 'wol', hl: hoveredSessionId === seg.session_id }"
            :style="ganttSegStyle(seg)"
            :title="`${formatHostShortTime(seg.started_at)} → ${seg.running ? '运行中' : formatHostShortTime(seg.ended_at)} (${formatHostDuration(seg.duration_sec)})`"
            @mouseenter="hoveredSessionId = seg.session_id"
            @mouseleave="hoveredSessionId = ''"
            @click="toggleExpandSession(seg.session_id)"
          >
            <span v-if="seg.clipped_start" class="gantt-edge">←</span>
            <span v-if="(seg.end_min - seg.start_min) >= 160" class="gantt-dur mono">{{ formatHostDuration(seg.duration_sec) }}</span>
            <span v-if="seg.clipped_end" class="gantt-edge">→</span>
          </button>
          <span v-if="!daySegments.length" class="gantt-empty">当日无在线时段记录</span>
        </div>
        <div class="gantt-ticks mono" aria-hidden="true">
          <span>00:00</span>
          <span>06:00</span>
          <span>12:00</span>
          <span>18:00</span>
          <span>24:00</span>
        </div>
        <div class="gantt-legend">
          <span><i class="lg-swatch lg-wol"></i>WOL 远程唤醒</span>
          <span><i class="lg-swatch lg-normal"></i>常规开机 / 探活在线</span>
          <span><i class="lg-swatch lg-off"></i>关机 / 离线时段</span>
        </div>
      </div>

      <!-- Source Filter Pills -->
      <div class="filter-row">
        <div class="pill-group" role="group" aria-label="开关机来源筛选">
          <button
            v-for="f in sourceFilters"
            :key="f.id"
            type="button"
            class="filter-pill"
            :class="{ active: sourceFilter === f.id }"
            @click="setSourceFilter(f.id)"
          >
            {{ f.label }}
          </button>
        </div>
        <span class="sec-sub">点击记录行可展开当次开机负载快照</span>
      </div>

      <!-- Ledger Items -->
      <div v-if="sessionsPage.items?.length" class="ledger">
        <div
          v-for="sess in sessionsPage.items"
          :key="sess.id"
          class="ledger-item"
          :class="{ hl: hoveredSessionId === sess.id }"
        >
          <button
            type="button"
            class="ledger-row"
            :aria-expanded="expandedSessionId === sess.id"
            @click="toggleExpandSession(sess.id)"
          >
            <span class="tl-dot" :class="{ on: sess.running }" aria-hidden="true"></span>
            <div class="ledger-main">
              <div class="tl-time mono">
                {{ formatHostShortTime(sess.started_at) }} → {{ sess.running ? '运行中' : formatHostShortTime(sess.ended_at) }}
              </div>
              <div class="tl-sub">
                <span class="badge" :class="sourceBadgeClass(sess.source)">{{ sourceLabel(sess.source) }}</span>
                <span>{{ sess.via }}</span>
              </div>
            </div>
            <span class="ledger-load mono">
              {{ sess.avg_cpu || sess.max_cpu ? `CPU 均 ${sess.avg_cpu}% · 峰 ${sess.max_cpu}%` : '' }}
            </span>
            <span class="tl-dur mono">{{ formatHostDuration(sess.duration_sec) }}</span>
            <span class="ledger-chevron" aria-hidden="true">{{ expandedSessionId === sess.id ? '▴' : '▾' }}</span>
          </button>
          <div v-if="expandedSessionId === sess.id" class="ledger-detail mono">
            <div class="ld-kv">
              <span class="ld-k">平均 / 峰值 CPU</span>
              <span class="ld-v">{{ sess.avg_cpu || sess.max_cpu ? `${sess.avg_cpu}% / ${sess.max_cpu}%` : '—' }}</span>
            </div>
            <div class="ld-kv">
              <span class="ld-k">GPU 峰值占用</span>
              <span class="ld-v">{{ sess.max_gpu ? `${sess.max_gpu}%` : '—' }}</span>
            </div>
            <div class="ld-kv">
              <span class="ld-k">最高硬件温度</span>
              <span class="ld-v">{{ sess.max_temp_c ? `${sess.max_temp_c} °C` : '—' }}</span>
            </div>
            <div class="ld-kv">
              <span class="ld-k">期间估算流量</span>
              <span class="ld-v">{{ sess.est_net_gb ? `${sess.est_net_gb} GB` : '—' }}</span>
            </div>
          </div>
        </div>
      </div>
      <div v-else class="empty-sessions">
        <p class="form-note">
          {{ selectedDate ? `${selectedDate} 暂无符合条件的开关机记录。` : '当前筛选条件下暂无开关机历史记录。' }}
        </p>
        <button v-if="selectedDate || sourceFilter !== 'all'" type="button" class="ym-btn" @click="resetSessionFilters">
          重置筛选条件
        </button>
      </div>

      <!-- Pagination -->
      <div v-if="sessionsPage.total > pageSize" class="pager">
        <span class="mono">第 {{ page }} / {{ totalPages }} 页 · 共 {{ sessionsPage.total }} 条</span>
        <div class="pager-actions">
          <button type="button" class="ym-btn" :disabled="page <= 1" @click="page -= 1">上一页</button>
          <button type="button" class="ym-btn" :disabled="page >= totalPages" @click="page += 1">下一页</button>
        </div>
      </div>

      <label class="notify-row toggle-row">
        <span>开机 / 关机离线时推送告警通知</span>
        <input
          type="checkbox"
          :checked="Boolean(device.notify_power)"
          :disabled="togglingNotify"
          @change="$emit('toggle-notify', $event.target.checked)"
        />
      </label>
    </SpotlightCard>

    <!-- Fixed Floating Tooltip teleported to body so ancestor transform never offsets viewport coordinates -->
    <Teleport to="body">
      <div
        v-if="hoverTip.visible && hoverTip.item"
        class="wol-day-tooltip"
        :style="{ left: `${hoverTip.x}px`, top: `${hoverTip.y}px` }"
        role="status"
      >
        <div class="wol-tt-head mono">
          <span>{{ hoverTip.item.date }}</span>
          <span>{{ weekDayLabel(hoverTip.item.dow) }}</span>
        </div>
        <div class="wol-tt-row">
          <span class="wol-tt-key">在线时长</span>
          <strong class="mono">{{ formatHostDuration(hoverTip.item.online_seconds) }}</strong>
        </div>
        <div class="wol-tt-row">
          <span class="wol-tt-key">开机次数</span>
          <strong class="mono">
            {{ hoverTip.item.boot_count }} 次{{ hoverTip.item.wol_boots ? ` (WOL ${hoverTip.item.wol_boots})` : '' }}
          </strong>
        </div>
        <div v-if="hoverTip.item.avg_cpu" class="wol-tt-row">
          <span class="wol-tt-key">均 CPU / GPU</span>
          <strong class="mono">{{ hoverTip.item.avg_cpu }}% / {{ hoverTip.item.avg_gpu || 0 }}%</strong>
        </div>
        <div class="wol-tt-hint">点击下钻查看当日 24h 时段与负载</div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { Download } from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import HostMetricChart from '@/components/HostMetricChart.vue'
import { adminApi } from '@/api/admin'
import {
  buildYearHeatmapMatrix,
  computeBarScaleMax,
  formatHostDuration,
  formatHostHours,
  formatHostShortTime,
  weekDayLabel
} from '@/api/wolHistory'

const props = defineProps({
  device: { type: Object, required: true },
  telemetry: { type: Object, default: () => ({}) },
  hasAgentData: { type: Boolean, default: false },
  togglingNotify: { type: Boolean, default: false },
  refreshSeq: { type: Number, default: 0 }
})

defineEmits(['toggle-notify', 'open-agent'])

const nowInit = new Date()
const range = ref('30d')
const selectedYear = ref(nowInit.getFullYear())
const selectedMonth = ref(nowInit.getMonth() + 1)
const selectedDate = ref('')
const showCompare = ref(true)
const showBootDots = ref(true)
const sourceFilter = ref('all')
const page = ref(1)
const pageSize = 10

const historyData = ref(null)
const loadError = ref('')
const expandedSessionId = ref('')
const hoveredSessionId = ref('')
let fetchCtrl = null

const rangeOptions = [
  { id: '7d', label: '近 7 天' },
  { id: '30d', label: '近 30 天' },
  { id: 'month', label: '按月浏览' },
  { id: 'year', label: '全年热力图' }
]

const sourceFilters = [
  { id: 'all', label: '全部记录' },
  { id: 'wol', label: 'WOL 唤醒' },
  { id: 'agent', label: 'Agent 自启' },
  { id: 'probe', label: 'TCP 探活' },
  { id: 'timeout', label: '超时离线' }
]

const weekDayChars = ['日', '一', '二', '三', '四', '五', '六']

const isCurrentMonth = computed(() => {
  const n = new Date()
  return selectedYear.value === n.getFullYear() && selectedMonth.value === n.getMonth() + 1
})

const availableYears = computed(() => {
  const list = historyData.value?.available_years
  if (Array.isArray(list) && list.length) return list
  const cur = new Date().getFullYear()
  return [cur - 1, cur]
})

const summary = computed(() => historyData.value?.summary || {})
const daily = computed(() => historyData.value?.daily || [])
const monthlyItems = computed(() => {
  if (Array.isArray(historyData.value?.monthly) && historyData.value.monthly.length === 12) {
    return historyData.value.monthly
  }
  return Array.from({ length: 12 }, (_, i) => ({ month: i + 1, online_seconds: 0, boot_count: 0, active_days: 0 }))
})
const maxMonthlySec = computed(() => Math.max(1, ...monthlyItems.value.map(m => Number(m.online_seconds) || 0)))
const metrics = computed(() => historyData.value?.metrics || { granularity: '5m', points: [] })
const metricPoints = computed(() => metrics.value.points || [])
const dayTargetDate = computed(() => historyData.value?.day_target_date || selectedDate.value || todayKey())
const dayStat = computed(() => historyData.value?.day_stat || { online_seconds: 0, boot_count: 0 })
const daySegments = computed(() => historyData.value?.day_segments || [])
const sessionsPage = computed(() => historyData.value?.sessions || { total: 0, page: 1, page_size: pageSize, items: [] })
const totalPages = computed(() => Math.max(1, Math.ceil((sessionsPage.value.total || 0) / pageSize)))

function todayKey() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

const isTargetToday = computed(() => dayTargetDate.value === todayKey())

const rangeTitle = computed(() => {
  if (range.value === '7d') return '近 7 天'
  if (range.value === '30d') return '近 30 天'
  if (range.value === 'month') return `${selectedYear.value} 年 ${selectedMonth.value} 月`
  return `${selectedYear.value} 全年`
})

const activeDayPct = computed(() => {
  const total = summary.value.total_days || daily.value.length || 1
  return Math.round(((summary.value.active_days || 0) / total) * 100)
})

const avgHours = computed(() => {
  const days = summary.value.total_days || daily.value.length || 1
  return ((summary.value.online_seconds || 0) / 3600) / days
})

const prevAvgHoursText = computed(() => {
  const days = summary.value.total_days || daily.value.length || 1
  const h = ((summary.value.prev_online_seconds || 0) / 3600) / days
  return `${h.toFixed(1)}h`
})

const activeAvgHoursText = computed(() => {
  const active = summary.value.active_days || 0
  if (!active) return '0.0h'
  return `${(((summary.value.online_seconds || 0) / 3600) / active).toFixed(1)}h`
})

const bootDelta = computed(() => (summary.value.boot_count || 0) - (summary.value.prev_boot_count || 0))
const wolPct = computed(() => {
  const total = summary.value.boot_count || 0
  if (!total) return 0
  return Math.round(((summary.value.wol_boot_count || 0) / total) * 100)
})

const barScaleMax = computed(() => computeBarScaleMax(daily.value))
const barYTicks = computed(() => {
  const max = barScaleMax.value
  const mid = max / 2
  const fmt = v => (Number.isInteger(v) ? `${v}h` : `${v.toFixed(1)}h`)
  return [fmt(max), fmt(mid), '0h']
})

const avgLineStyle = computed(() => {
  const pct = Math.min(96, Math.max(4, (avgHours.value / barScaleMax.value) * 100))
  return { bottom: `calc(18px + (100% - 18px) * ${(pct / 100).toFixed(3)})` }
})

const yearWeeks = computed(() => buildYearHeatmapMatrix(selectedYear.value, daily.value))
const heatmapGridCols = computed(() => ({
  gridTemplateColumns: `24px repeat(${yearWeeks.value.length}, 13px)`
}))

const granularityLabel = computed(() => {
  const g = metrics.value.granularity
  if (g === 'raw') return '原始心跳采样'
  if (g === '5m') return '5 分钟聚合 · 含峰值包络'
  if (g === '30m') return '30 分钟聚合 · 含峰值包络'
  return '2 小时聚合 · 含峰值包络'
})

const exportURL = computed(() => adminApi.wolHostHistoryExportURL(props.device.id, {
  range: range.value,
  year: selectedYear.value,
  month: selectedMonth.value,
  date: selectedDate.value,
  source: sourceFilter.value
}))

function barHeightPct(bar) {
  const hours = (Number(bar.online_seconds) || 0) / 3600
  if (hours <= 0) return '3%'
  const pct = Math.max(5, Math.min(100, (hours / barScaleMax.value) * 100))
  return `${pct.toFixed(1)}%`
}

function barLabelText(bar, idx) {
  const total = daily.value.length
  if (total <= 10) return bar.is_today ? '今日' : bar.date.slice(5)
  if (idx === 0 || idx === total - 1 || idx % 5 === 0) {
    return range.value === 'month' ? bar.date.slice(8) : (bar.is_today ? '今日' : bar.date.slice(5))
  }
  return ''
}

function ganttSegStyle(seg) {
  const left = (seg.start_min / 1440) * 100
  const width = Math.max(1.4, ((seg.end_min - seg.start_min) / 1440) * 100)
  return { left: `${left.toFixed(2)}%`, width: `${width.toFixed(2)}%` }
}

function sourceBadgeClass(src) {
  if (src === 'wol') return 'badge-brand'
  if (src === 'timeout') return 'badge-warn'
  if (src === 'probe') return 'badge-neutral'
  return 'badge-ok'
}

function sourceLabel(src) {
  if (src === 'wol') return 'WOL 唤醒'
  if (src === 'timeout') return '超时离线'
  if (src === 'probe') return 'TCP 探活'
  return 'Agent 自启'
}

function setRange(next) {
  range.value = next
  if (next === 'year') selectedDate.value = ''
  page.value = 1
}

function shiftMonth(delta) {
  selectedDate.value = ''
  page.value = 1
  let m = selectedMonth.value + delta
  let y = selectedYear.value
  if (m < 1) { m = 12; y -= 1 }
  if (m > 12) { m = 1; y += 1 }
  selectedYear.value = y
  selectedMonth.value = m
}

function goCurrentMonth() {
  const n = new Date()
  selectedYear.value = n.getFullYear()
  selectedMonth.value = n.getMonth() + 1
  selectedDate.value = ''
  page.value = 1
}

function jumpToMonth(m) {
  range.value = 'month'
  selectedMonth.value = m
  selectedDate.value = ''
  page.value = 1
}

function toggleSelectDate(date) {
  if (!date) return
  selectedDate.value = selectedDate.value === date ? '' : date
  page.value = 1
  hideHoverTip()
}

function clearSelectedDate() {
  selectedDate.value = ''
  page.value = 1
}

function setSourceFilter(src) {
  sourceFilter.value = src
  page.value = 1
}

function resetSessionFilters() {
  selectedDate.value = ''
  sourceFilter.value = 'all'
  page.value = 1
}

function toggleExpandSession(id) {
  expandedSessionId.value = expandedSessionId.value === id ? '' : id
}

// Floating tooltip positioning
const hoverTip = reactive({ visible: false, item: null, x: 0, y: 0 })

function positionTip(e) {
  const pad = 12
  const w = 196
  const h = 118
  let x = e.clientX + 14
  let y = e.clientY + 14
  if (x + w > window.innerWidth - pad) x = e.clientX - w - 14
  if (y + h > window.innerHeight - pad) y = e.clientY - h - 14
  if (x < pad) x = pad
  if (y < pad) y = pad
  hoverTip.x = Math.round(x)
  hoverTip.y = Math.round(y)
}

function showDayTip(e, item) {
  hoverTip.item = item
  hoverTip.visible = true
  positionTip(e)
}

function moveHoverTip(e) {
  if (hoverTip.visible) positionTip(e)
}

function hideHoverTip() {
  hoverTip.visible = false
}

async function fetchHistory() {
  if (!props.device?.id) return
  if (fetchCtrl) fetchCtrl.abort()
  fetchCtrl = new AbortController()
  loadError.value = ''
  try {
    historyData.value = await adminApi.wolHostHistory(
      props.device.id,
      {
        range: range.value,
        year: selectedYear.value,
        month: selectedMonth.value,
        date: selectedDate.value,
        source: sourceFilter.value,
        page: page.value,
        page_size: pageSize
      },
      fetchCtrl.signal
    )
  } catch (err) {
    if (err?.name === 'AbortError' || err?.status === 401) return
    loadError.value = err?.message || '加载历史数据失败'
  }
}

watch(
  () => props.device?.id,
  () => {
    selectedDate.value = ''
    sourceFilter.value = 'all'
    page.value = 1
    expandedSessionId.value = ''
  }
)

watch(
  [() => props.device?.id, range, selectedYear, selectedMonth, selectedDate, sourceFilter, page, () => props.refreshSeq],
  () => {
    fetchHistory()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  if (fetchCtrl) fetchCtrl.abort()
})
</script>

<style scoped>
.history-workspace {
  display: grid;
  gap: 14px;
  min-width: 0;
}
.history-workspace > * { min-width: 0; }
.range-card :deep(.card-inner) { padding: 12px 16px; }
.range-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px 14px;
}
.range-left, .range-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.segmented {
  display: inline-flex;
  flex-wrap: wrap;
  padding: 3px;
  border-radius: 10px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  gap: 3px;
  max-width: 100%;
}
.seg-btn {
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
.seg-btn:hover { color: var(--ink); }
.seg-btn.active {
  background: var(--brand);
  color: #fff;
}

.ym-ctrl {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}
.ym-btn, .ym-select {
  width: auto !important;
  min-width: 0 !important;
  min-height: 28px !important;
  height: 28px !important;
  border-radius: 7px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}
.ym-btn { padding: 0 8px; display: inline-flex; align-items: center; justify-content: center; }
.ym-btn:disabled { opacity: 0.42; cursor: not-allowed; }
.ym-select { padding: 0 22px 0 8px !important; line-height: 26px !important; font-family: var(--mono); }
.ym-today { color: var(--brand-light); background: rgba(99, 102, 241, 0.12); border-color: rgba(99, 102, 241, 0.35); }
.ym-clear { height: 24px !important; min-height: 24px !important; font-size: 11px; padding: 0 8px; }

.toggle-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 30px;
  padding: 0 10px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12px;
  cursor: pointer;
  user-select: none;
}
.toggle-chip input { accent-color: var(--brand); margin: 0; }
.compact-chip { min-height: 26px; font-size: 11.5px; }

/* Summary Strip */
.summary-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
}
.sum-card :deep(.card-inner) {
  display: grid;
  gap: 4px;
  padding: 13px 15px;
}
.sum-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 11.5px;
  color: var(--muted);
}
.sum-val {
  font-size: 20px;
  font-weight: 700;
  color: var(--ink);
  letter-spacing: -0.02em;
}
.sum-unit { font-size: 12px; font-weight: 500; color: var(--muted); }
.sum-sub {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 11px;
  color: var(--muted);
  min-width: 0;
}
.ellipsis-text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.delta-up { color: var(--ok); font-weight: 650; }
.delta-down { color: var(--warn); font-weight: 650; }
.brand-text { color: var(--brand-light); }
.muted-val { color: var(--muted); }

/* Panels */
.panel-card :deep(.card-inner) {
  padding: 16px 18px;
  display: grid;
  gap: 12px;
  min-width: 0;
}
.sec-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.sec-title-wrap {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.sec-head h3 { margin: 0; font-size: 14.5px; color: var(--ink); }
.sec-sub { font-size: 12px; color: var(--muted); }

/* Bar Chart */
.bar-chart-box {
  display: grid;
  grid-template-columns: 36px minmax(0, 1fr);
  gap: 6px;
  height: 192px;
  padding: 12px 10px 8px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  min-width: 0;
}
.bar-yaxis {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: flex-end;
  padding-bottom: 18px;
  font-size: 10px;
  color: var(--muted);
  user-select: none;
}
.bar-plot {
  position: relative;
  min-width: 0;
  height: 100%;
  overflow-x: auto;
  overflow-y: hidden;
}
.bar-gridlines {
  position: absolute;
  inset: 0 0 18px 0;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  pointer-events: none;
}
.bar-gridlines span { border-top: 1px dashed var(--line); width: 100%; }
.avg-line {
  position: absolute;
  left: 0;
  right: 0;
  border-top: 1.5px dashed rgba(129, 140, 248, 0.72);
  pointer-events: none;
  z-index: 2;
}
.bar-head-tools {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.avg-legend {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 26px;
  padding: 0 9px;
  border-radius: 8px;
  background: rgba(99, 102, 241, 0.12);
  border: 1px solid rgba(99, 102, 241, 0.30);
  color: var(--brand-light);
  font-size: 11.5px;
  white-space: nowrap;
}
.avg-dash {
  width: 14px;
  border-top: 1.5px dashed var(--brand-light);
  display: inline-block;
}
.bar-chart {
  position: relative;
  z-index: 3;
  display: flex;
  align-items: flex-end;
  gap: 3px;
  height: 100%;
  min-width: 100%;
  padding: 0 4px;
}
.bar-col {
  flex: 1;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}
.bar-track {
  width: 100%;
  max-width: 20px;
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  gap: 3px;
}
.boot-dots { display: flex; gap: 2px; height: 4px; align-items: center; }
.boot-dot { width: 4px; height: 4px; border-radius: 50%; background: var(--brand-cyan); opacity: 0.85; }
.bar-pill {
  display: block;
  width: 100%;
  border-radius: 4px 4px 1.5px 1.5px;
  background: var(--brand-gradient);
  opacity: 0.74;
  transition: height 0.2s ease, opacity 0.15s ease, box-shadow 0.15s ease;
}
.bar-pill.zero { background: var(--line); opacity: 0.55; }
.bar-col:hover .bar-pill { opacity: 0.96; }
.bar-col.sel .bar-pill, .bar-col.user-sel .bar-pill {
  opacity: 1;
  box-shadow: 0 0 0 1.5px rgba(99, 102, 241, 0.8);
}
.bar-lbl { font-size: 9.5px; color: var(--muted); height: 14px; line-height: 14px; white-space: nowrap; flex-shrink: 0; }
.bar-col.user-sel .bar-lbl { color: var(--brand-light); font-weight: 700; }

/* Year Heatmap */
.year-wrap { display: grid; gap: 12px; min-width: 0; }
.month-mini-grid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  gap: 6px;
}
.month-mini-btn {
  padding: 6px 4px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  cursor: pointer;
  display: grid;
  gap: 3px;
  text-align: center;
  font: inherit;
}
.month-mini-btn:hover { border-color: var(--brand); }
.month-mini-lbl { font-size: 10.5px; color: var(--muted); }
.month-mini-val { font-size: 11px; font-weight: 700; }
.month-mini-bar { height: 4px; border-radius: 99px; background: var(--line); overflow: hidden; }
.month-mini-bar > span { display: block; height: 100%; background: var(--brand-gradient); border-radius: 99px; }

.heatmap-scroll {
  overflow-x: auto;
  max-width: 100%;
  padding: 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.heatmap-inner { width: max-content; }
.heatmap-months, .heatmap-grid {
  display: grid;
  gap: 3px;
  align-items: center;
}
.heatmap-months { margin-bottom: 5px; font-size: 10px; color: var(--muted); }
.hm-month-lbl { white-space: nowrap; }
.hm-wday { font-size: 10px; color: var(--muted); text-align: right; padding-right: 4px; }
.hm-spacer { width: 13px; height: 13px; }
.hm-cell {
  width: 13px;
  height: 13px;
  padding: 0;
  border-radius: 3px;
  border: 1px solid transparent;
  cursor: pointer;
}
.hm-cell.static { cursor: default; display: inline-block; }
.hm-cell:not(.static):hover { border-color: var(--ink); transform: scale(1.18); }
.hm-cell.selected { border-color: #fff; box-shadow: 0 0 0 1.5px var(--brand); }
.hm-l0 { background: var(--heat-0); }
.hm-l1 { background: var(--heat-1); }
.hm-l2 { background: var(--heat-2); }
.hm-l3 { background: var(--heat-3); }
.hm-l4 { background: var(--heat-4); }

.heatmap-legend {
  margin-top: 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 11px;
  color: var(--muted);
}
.legend-scale { display: inline-flex; align-items: center; gap: 4px; }

/* Probe Notice */
.probe-notice {
  padding: 12px 15px;
  border-radius: var(--radius-sm);
  border: 1px dashed rgba(99, 102, 241, 0.35);
  background: rgba(99, 102, 241, 0.06);
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 12.5px;
  color: var(--ink-secondary);
}

/* 24h Gantt */
.gantt-box {
  padding: 12px 14px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: grid;
  gap: 8px;
}
.gantt-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px 10px;
  font-size: 12px;
  color: var(--ink);
}
.gantt-track {
  position: relative;
  height: 28px;
  border-radius: 7px;
  background: rgba(148, 163, 184, 0.14);
  border: 1px solid var(--line);
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
}
.gantt-seg {
  position: absolute;
  top: 3px;
  bottom: 3px;
  border: 0;
  border-radius: 5px;
  background: linear-gradient(90deg, #10b981, #06b6d4);
  color: #fff;
  font-size: 10px;
  font-weight: 700;
  padding: 0 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 3px;
  cursor: pointer;
  overflow: hidden;
}
.gantt-seg.wol { background: linear-gradient(90deg, #6366f1, #06b6d4); }
.gantt-seg:hover, .gantt-seg.hl { filter: brightness(1.14); box-shadow: 0 0 0 1.5px #fff; z-index: 2; }
.gantt-empty { font-size: 11px; color: var(--muted); }
.gantt-ticks { display: flex; justify-content: space-between; font-size: 10px; color: var(--muted); }
.gantt-legend { display: flex; flex-wrap: wrap; gap: 10px; font-size: 11px; color: var(--muted); }
.gantt-legend span { display: inline-flex; align-items: center; gap: 5px; }
.lg-swatch { width: 10px; height: 10px; border-radius: 3px; display: inline-block; }
.lg-wol { background: linear-gradient(90deg, #6366f1, #06b6d4); }
.lg-normal { background: linear-gradient(90deg, #10b981, #06b6d4); }
.lg-off { background: rgba(148, 163, 184, 0.25); }

/* Ledger */
.filter-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.pill-group { display: flex; flex-wrap: wrap; gap: 6px; }
.filter-pill {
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
.filter-pill.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: var(--brand);
  color: var(--brand-light);
}
.ledger { display: grid; gap: 8px; }
.ledger-item {
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  overflow: hidden;
}
.ledger-item.hl, .ledger-item:hover { border-color: var(--card-border-hover); }
.ledger-row {
  width: 100%;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  padding: 9px 12px;
  cursor: pointer;
  display: grid;
  grid-template-columns: 10px minmax(0, 1fr) auto auto auto;
  align-items: center;
  gap: 10px;
}
.ledger-main { min-width: 0; }
.tl-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--faint); }
.tl-dot.on { background: var(--ok); box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22); }
.tl-time { font-weight: 600; font-size: 12px; color: var(--ink); }
.tl-sub { font-size: 11px; color: var(--muted); margin-top: 2px; display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.ledger-load { font-size: 11px; color: var(--muted); white-space: nowrap; }
.tl-dur { font-weight: 650; font-size: 12px; color: var(--brand-light); white-space: nowrap; }
.ledger-chevron { font-size: 11px; color: var(--muted); }
.ledger-detail {
  padding: 9px 12px 11px 30px;
  border-top: 1px dashed var(--line);
  background: rgba(99, 102, 241, 0.04);
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  font-size: 11.5px;
}
.ld-kv { display: grid; gap: 2px; }
.ld-k { font-size: 10.5px; color: var(--muted); }
.ld-v { font-weight: 650; color: var(--ink); }

.empty-sessions { display: grid; gap: 8px; justify-items: start; }
.pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 12px;
  color: var(--muted);
}
.pager-actions { display: flex; gap: 6px; }

.notify-row {
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 12.5px;
  color: var(--ink-secondary);
}

.mono { font-family: var(--mono); font-variant-numeric: tabular-nums; }

@media (max-width: 1120px) {
  .summary-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 720px) {
  .summary-grid, .ledger-detail { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .month-mini-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .ledger-row { grid-template-columns: 10px minmax(0, 1fr) auto; }
  .ledger-load, .ledger-chevron { display: none; }
}
@media (max-width: 420px) {
  .summary-grid { grid-template-columns: minmax(0, 1fr); }
  .month-mini-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
</style>

<style>
.wol-day-tooltip {
  position: fixed;
  z-index: 9999;
  pointer-events: none;
  min-width: 180px;
  padding: 9px 11px;
  border-radius: 10px;
  background: var(--popover-bg);
  border: 1px solid var(--card-border-hover);
  box-shadow: var(--shadow-card);
  color: var(--ink);
  font-size: 11.5px;
  line-height: 1.45;
}
.wol-day-tooltip .mono {
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
}
.wol-tt-head {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  font-weight: 700;
  color: var(--ink);
  margin-bottom: 4px;
}
.wol-tt-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin-top: 2px;
  color: var(--ink-secondary);
}
.wol-tt-key { color: var(--muted); }
.wol-tt-hint {
  margin-top: 5px;
  padding-top: 4px;
  border-top: 1px solid var(--line);
  font-size: 10.5px;
  color: var(--brand-light);
}
body.theme-light .wol-tt-hint { color: #4f46e5; }
</style>
