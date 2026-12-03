<template>
  <div class="mihomo-analytics">
    <!-- Toolbar -->
    <div class="analytics-toolbar">
      <div class="range-group" role="group" aria-label="统计时间范围">
        <button
          v-for="item in ranges"
          :key="item.id"
          type="button"
          class="range-btn"
          :class="{ active: range === item.id }"
          @click="setRange(item.id)"
        >
          {{ item.label }}
        </button>
      </div>
      <div class="toolbar-right">
        <span class="collector-pill" :class="{ live: collectorRunning }">
          <span class="collector-dot" :class="{ live: collectorRunning }" />
          {{ collectorRunning ? '后台 2s 差量采集运行中' : '等待内核启动采集' }}
          <template v-if="data?.collector?.db_bytes"> · {{ formatBytes(data.collector.db_bytes) }}</template>
        </span>
        <span v-if="lastUpdatedLabel" class="muted-meta">最近采集 {{ lastUpdatedLabel }}</span>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="fetchAnalytics(false)">
          <RefreshCw :size="13" :class="{ spin: loading }" /> 刷新数据
        </button>
        <button
          v-if="!confirmClear"
          type="button"
          class="btn btn-danger btn-sm"
          :disabled="clearing || !hasData"
          @click="confirmClear = true"
        >
          <Trash2 :size="13" /> 清空历史
        </button>
        <template v-else>
          <button type="button" class="btn btn-danger btn-sm" :disabled="clearing" @click="clearHistory">
            {{ clearing ? '清空中…' : '确认清空' }}
          </button>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="clearing" @click="confirmClear = false">
            取消
          </button>
        </template>
      </div>
    </div>

    <p v-if="error" class="report-error" role="alert">{{ error }}</p>

    <!-- 4 KPI Cards -->
    <div class="kpi-grid">
      <SpotlightCard class="kpi-card">
        <div class="kpi-top"><span>下行总流量</span><span class="mono">↓ RX</span></div>
        <div class="kpi-val mono">{{ formatBytes(summary.download_total) }}</div>
        <div class="kpi-sub">
          峰值速率 <strong>{{ formatRate(summary.peak_rx_rate) }}</strong>
        </div>
      </SpotlightCard>
      <SpotlightCard class="kpi-card">
        <div class="kpi-top"><span>上行总流量</span><span class="mono">↑ TX</span></div>
        <div class="kpi-val mono">{{ formatBytes(summary.upload_total) }}</div>
        <div class="kpi-sub">
          占总流量 <strong>{{ uploadPercentText }}</strong> · 峰值 {{ formatRate(summary.peak_tx_rate) }}
        </div>
      </SpotlightCard>
      <SpotlightCard class="kpi-card">
        <div class="kpi-top"><span>累计连接数</span><span class="mono">∞</span></div>
        <div class="kpi-val mono">{{ formatInt(summary.connections) }}</div>
        <div class="kpi-sub">
          活跃 <strong>{{ formatInt(summary.active_connections) }}</strong> · 涉及
          <strong>{{ formatInt(summary.unique_domains) }}</strong> 个域名
        </div>
      </SpotlightCard>
      <SpotlightCard class="kpi-card">
        <div class="kpi-top"><span>代理 / 直连分流比</span><span class="mono">⇄</span></div>
        <div class="kpi-val mono">
          {{ proxyPctText }} <span class="kpi-unit">代理</span>
        </div>
        <div class="split-bar" aria-hidden="true">
          <div class="split-proxy" :style="{ width: `${Math.min(100, Math.max(0, summary.proxy_ratio || 0))}%` }" />
          <div class="split-direct" :style="{ width: `${Math.max(0, 100 - Math.min(100, Math.max(0, summary.proxy_ratio || 0)))}%` }" />
        </div>
        <div class="kpi-sub">
          代理 <strong>{{ formatBytes(summary.proxy_bytes) }}</strong> · 直连 <strong>{{ formatBytes(summary.direct_bytes) }}</strong>
        </div>
      </SpotlightCard>
    </div>

    <!-- Complete Rule Chain Flow Section -->
    <SpotlightCard class="flow-card">
      <div class="card-head">
        <div class="card-title-wrap">
          <h2><Workflow :size="17" class="brand-icon" aria-hidden="true" /> 规则链路流转（Rule Chain Flow）</h2>
          <p>基于 Mihomo /connections 的 chains[] 多跳路由链实时聚合：点击任意规则高亮对应完整路径并同步过滤下方明细</p>
        </div>
        <label class="zero-toggle">
          <input v-model="includeZero" type="checkbox" @change="onToggleZero" />
          <span>显示未触发（0 流量）规则</span>
        </label>
      </div>

      <div class="flow-rule-bar">
        <div class="rule-pills" role="group" aria-label="链路规则筛选">
          <button
            type="button"
            class="rule-filter-pill"
            :class="{ active: !selectedRule }"
            @click="selectRule('')"
          >
            <span>全部链路</span>
            <span class="pill-stat">{{ activeRuleCount }} 条活跃</span>
          </button>
          <button
            v-for="item in chainRules"
            :key="item.key"
            type="button"
            class="rule-filter-pill"
            :class="{ active: selectedRule === item.key, 'zero-rule': item.is_zero }"
            :title="item.path_text"
            @click="selectRule(selectedRule === item.key ? '' : item.key)"
          >
            <span>{{ item.label }}</span>
            <span class="pill-stat">{{ item.is_zero ? '0 B' : formatBytes(item.total) }}</span>
          </button>
        </div>
      </div>

      <div class="flow-meta-bar">
        <div class="flow-legend">
          <span class="legend-item"><span class="legend-dot dot-rule" />规则 / 策略跳转</span>
          <span class="legend-item"><span class="legend-dot dot-group" />嵌套策略组</span>
          <span class="legend-item"><span class="legend-dot dot-proxy" />代理节点出口</span>
          <span class="legend-item"><span class="legend-dot dot-direct" />DIRECT 直连</span>
        </div>
        <div class="flow-active-summary">
          {{ activeChainSummary }}
        </div>
      </div>

      <div v-if="flowLayout.nodes.length" class="flow-canvas-scroll">
        <div
          class="flow-stage-sizer"
          :style="{ width: `${Math.round(flowLayout.width * flowScale)}px`, height: `${Math.round(flowLayout.height * flowScale)}px` }"
        >
          <div
            class="flow-stage"
            :style="{ width: `${flowLayout.width}px`, height: `${flowLayout.height}px`, transform: `scale(${flowScale})` }"
          >
            <div class="flow-col-headers">
              <div
                v-for="col in flowLayout.headers"
                :key="col.layer"
                class="flow-col-tag"
                :style="{ left: `${col.x}px` }"
              >
                {{ col.title }}
              </div>
            </div>

            <svg
              class="flow-svg"
              :width="flowLayout.width"
              :height="flowLayout.height"
              :viewBox="`0 0 ${flowLayout.width} ${flowLayout.height}`"
            >
              <g
                v-for="edge in flowLayout.edges"
                :key="edge.id"
                :style="{ opacity: edge.opacity }"
              >
                <path v-if="edge.is_zero" class="flow-edge-zero" :d="edge.d" />
                <template v-else>
                  <path class="flow-edge-track" :stroke="edge.trackColor" :d="edge.d" />
                  <path class="flow-edge-flow" :stroke="edge.flowColor" :d="edge.d" />
                </template>
              </g>
            </svg>

            <div
              v-for="node in flowLayout.nodes"
              :key="node.id"
              class="chain-node"
              :class="[`type-${node.type}`, node.stateClass]"
              :style="{ left: `${node.x}px`, top: `${node.y}px` }"
              :title="node.title"
              @click="onNodeClick(node)"
            >
              <span v-if="node.layer > 0" class="node-port in" />
              <span v-if="node.layer < flowLayout.maxLayer" class="node-port out" />
              <div class="node-top">
                <span class="node-badge" :class="`badge-${node.type}`">{{ nodeTypeLabel(node.type) }}</span>
                <span class="node-title">{{ node.title }}</span>
              </div>
              <div class="node-stats">
                <span class="node-rx-tx">
                  <span>↓ <strong>{{ formatBytes(node.download) }}</strong></span>
                  <span>↑ {{ formatBytes(node.upload) }}</span>
                </span>
                <span>{{ formatInt(node.connections) }} 连接</span>
              </div>
            </div>
          </div>
        </div>

        <div class="canvas-controls">
          <button type="button" class="canvas-ctrl-btn" title="缩小画布" @click="zoomFlow(-0.1)">－</button>
          <button type="button" class="canvas-ctrl-btn" @click="flowScale = 1">{{ Math.round(flowScale * 100) }}%</button>
          <button type="button" class="canvas-ctrl-btn" title="放大画布" @click="zoomFlow(0.1)">＋</button>
          <button type="button" class="canvas-ctrl-btn" @click="resetFlow">适应视图</button>
        </div>
      </div>

      <div v-else class="flow-empty">
        <Workflow :size="24" class="empty-icon" aria-hidden="true" />
        <p>{{ status?.running ? '当前时间窗口暂无已采样的分流链路数据，产生代理请求后将自动绘制拓扑。' : '启动 Mihomo 内核并产生流量后，将在此自动绘制规则链路流转拓扑。' }}</p>
      </div>
    </SpotlightCard>

    <!-- Trend Chart & Outbound Donut Row -->
    <div class="charts-grid">
      <SpotlightCard class="chart-card">
        <div class="card-head">
          <div class="card-title-wrap">
            <h2>{{ trendTitle }}</h2>
            <p>历史流量按分钟/15 分钟持久化到本地磁盘，重启 GateHome 不丢失</p>
          </div>
          <div class="legend">
            <span class="legend-item"><span class="legend-dot dot-rule" />下行 RX</span>
            <span class="legend-item"><span class="legend-dot dot-cyan" />上行 TX</span>
          </div>
        </div>
        <div class="svg-box">
          <svg viewBox="0 0 720 205" width="100%" height="205" preserveAspectRatio="none" role="img" aria-label="Mihomo 历史流量趋势图">
            <defs>
              <linearGradient id="mhRxGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stop-color="#6366f1" stop-opacity="0.32" />
                <stop offset="100%" stop-color="#6366f1" stop-opacity="0.01" />
              </linearGradient>
              <linearGradient id="mhTxGrad" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stop-color="#06b6d4" stop-opacity="0.22" />
                <stop offset="100%" stop-color="#06b6d4" stop-opacity="0.0" />
              </linearGradient>
            </defs>
            <g stroke="currentColor" stroke-opacity="0.08" stroke-width="1">
              <line v-for="y in trendChart.gridY" :key="y" x1="56" :y1="y" x2="706" :y2="y" />
            </g>
            <g fill="currentColor" fill-opacity="0.55" font-size="10" font-family="var(--mono)">
              <text v-for="tick in trendChart.yLabels" :key="tick.y" x="4" :y="tick.y + 4">{{ tick.text }}</text>
              <text v-for="xt in trendChart.xLabels" :key="xt.x" :x="xt.x" y="196" text-anchor="middle">{{ xt.text }}</text>
            </g>
            <path v-if="trendChart.rxArea" :d="trendChart.rxArea" fill="url(#mhRxGrad)" />
            <path v-if="trendChart.rxLine" :d="trendChart.rxLine" fill="none" stroke="#6366f1" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" />
            <path v-if="trendChart.txArea" :d="trendChart.txArea" fill="url(#mhTxGrad)" />
            <path v-if="trendChart.txLine" :d="trendChart.txLine" fill="none" stroke="#06b6d4" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </div>
      </SpotlightCard>

      <SpotlightCard class="chart-card">
        <div class="card-head">
          <div class="card-title-wrap">
            <h2>代理节点出站占比</h2>
            <p>按最终出口节点 / DIRECT 统计</p>
          </div>
          <span class="chip-pill mono">共 {{ outbounds.length }} 个出口</span>
        </div>
        <div v-if="outbounds.length" class="donut-layout">
          <div class="donut-wrap">
            <svg viewBox="0 0 156 156" width="156" height="156" role="img" aria-label="代理节点出站环形图">
              <circle cx="78" cy="78" r="56" fill="none" stroke="rgba(148,163,184,0.16)" stroke-width="18" />
              <circle
                v-for="seg in donutSegments"
                :key="seg.name"
                cx="78"
                cy="78"
                r="56"
                fill="none"
                :stroke="seg.color"
                stroke-width="18"
                :stroke-dasharray="`${seg.len} 352`"
                :stroke-dashoffset="seg.offset"
                transform="rotate(-90 78 78)"
              />
            </svg>
            <div class="donut-center">
              <strong class="mono">{{ formatBytes(summary.total_bytes) }}</strong>
              <span>{{ activeRangeLabel }}</span>
            </div>
          </div>
          <div class="node-bars">
            <div v-for="item in topOutbounds" :key="item.name" class="node-bar-row">
              <div class="node-bar-meta">
                <span class="node-name"><span class="legend-dot" :style="{ background: item.color }" />{{ item.name }}</span>
                <span class="node-val mono">{{ formatBytes(item.total) }} ({{ item.ratio.toFixed(1) }}%)</span>
              </div>
              <div class="progress-track">
                <div class="progress-fill" :style="{ width: `${Math.max(4, item.barPct)}%`, background: item.color }" />
              </div>
            </div>
          </div>
        </div>
        <p v-else class="report-empty">当前窗口暂无出站节点流量。</p>
      </SpotlightCard>
    </div>

    <!-- Multi-Dimension Drilldown Card -->
    <SpotlightCard class="drill-card">
      <div class="card-head">
        <div class="card-title-wrap">
          <h2>多维度流量明细排行</h2>
          <p>按域名、分流规则、目标地区（离线 GeoIP 库）、来源设备及目标 IP 聚合，点击上方规则可同步过滤</p>
        </div>
      </div>

      <div class="drill-controls">
        <div class="dim-tabs" role="tablist" aria-label="流量明细统计维度">
          <button
            v-for="dim in dimensions"
            :key="dim.id"
            type="button"
            role="tab"
            :aria-selected="activeDim === dim.id"
            class="dim-tab"
            :class="{ active: activeDim === dim.id }"
            @click="activeDim = dim.id"
          >
            {{ dim.label }}
          </button>
        </div>
        <div class="search-sort">
          <button
            v-if="selectedRule"
            type="button"
            class="focus-chip"
            @click="selectRule('')"
          >
            链路聚焦：{{ selectedRule }} ×
          </button>
          <input
            v-model.trim="searchQuery"
            class="form-input search-input"
            type="search"
            aria-label="筛选流量明细"
            placeholder="筛选域名、IP、规则或节点…"
          />
          <select v-model="sortBy" class="form-input sort-select" aria-label="排序方式">
            <option value="total">按总流量降序</option>
            <option value="down">按下行 RX 降序</option>
            <option value="conns">按连接数降序</option>
          </select>
        </div>
      </div>

      <ReportTableScroll v-if="filteredRows.length" class="analytics-table-wrap">
        <table class="report-table analytics-table">
          <thead>
            <tr>
              <th>#</th>
              <th>{{ activeDimensionMeta.colLabel }}</th>
              <th>出口节点</th>
              <th>命中规则</th>
              <th>下行 RX</th>
              <th>上行 TX</th>
              <th>流量占比</th>
              <th>连接数</th>
              <th>最近活跃</th>
              <th v-if="canQuickRule">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in filteredRows" :key="`${activeDim}-${idx}-${row.name}-${row.rule_key}-${row.proxy}`">
              <td class="mono rank-num nowrap-cell">{{ String(idx + 1).padStart(2, '0') }}</td>
              <td class="domain-cell">
                <div class="entity-main mono">{{ row.name }}</div>
                <div v-if="row.sub" class="entity-sub">{{ row.sub }}</div>
              </td>
              <td class="nowrap-cell">
                <span class="proxy-pill" :class="{ direct: row.is_direct }">{{ row.proxy || 'DIRECT' }}</span>
              </td>
              <td class="nowrap-cell">
                <span class="rule-pill mono">{{ row.rule || 'MATCH' }}</span>
              </td>
              <td class="mono nowrap-cell">{{ formatBytes(row.download) }}</td>
              <td class="mono nowrap-cell">{{ formatBytes(row.upload) }}</td>
              <td class="nowrap-cell">
                <div class="share-cell">
                  <div class="share-bar"><div class="share-fill" :style="{ width: `${Math.max(4, row.share || 0)}%` }" /></div>
                  <span class="mono share-pct">{{ formatRowPct(row.total) }}</span>
                </div>
              </td>
              <td class="mono nowrap-cell">{{ formatInt(row.connections) }}</td>
              <td class="muted-meta nowrap-cell">{{ formatRelativeUnix(row.last_seen) }}</td>
              <td v-if="canQuickRule" class="nowrap-cell">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm quick-rule-btn"
                  :aria-label="`将 ${row.name} 加入自定义分流`"
                  @click="openQuickRule(row)"
                >
                  <Plus :size="13" aria-hidden="true" /> 分流
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </ReportTableScroll>
      <p v-else class="report-empty">
        {{ selectedRule || searchQuery ? '当前筛选条件下没有匹配的流量明细记录。' : '当前时间窗口暂无流量明细。' }}
      </p>
    </SpotlightCard>

    <dialog ref="quickRuleDialog" class="modal-dialog quick-rule-dialog" aria-labelledby="analytics-quick-rule-title">
      <template v-if="quickStep === 'edit'">
        <div class="modal-header">
          <div class="modal-title-row">
            <h2 id="analytics-quick-rule-title" class="modal-title">快速加入自定义分流</h2>
            <span class="badge badge-brand">插入顶部优先</span>
          </div>
          <button type="button" class="close-modal-btn" aria-label="关闭" @click="quickRuleDialog?.close()">
            <X :size="18" />
          </button>
        </div>
        <form id="analytics-quick-rule-form" class="modal-body quick-rule-body" @submit.prevent="submitQuickRule">
          <p v-if="quickError" class="report-error" role="alert">{{ quickError }}</p>
          <div class="quick-context-row">
            <strong class="mono">{{ quickSourceRow?.name }}</strong>
            <span class="badge badge-neutral">当前：{{ quickSourceRow?.rule || 'MATCH' }} → {{ quickSourceRow?.proxy || 'DIRECT' }}</span>
          </div>
          <div v-if="candidateChips.length" class="quick-field">
            <span>匹配粒度快捷选择</span>
            <div class="quick-chips-row">
              <button
                v-for="chip in candidateChips"
                :key="chip.key"
                type="button"
                class="chip-btn"
                :class="{ active: activeChipKey === chip.key }"
                @click="applyCandidateChip(chip)"
              >
                {{ chip.label }}
              </button>
            </div>
          </div>
          <div class="quick-form-grid">
            <label class="quick-field">
              <span>规则类型</span>
              <select v-model="quickForm.type" name="analytics_quick_rule_type" class="form-input">
                <option value="DOMAIN-SUFFIX">DOMAIN-SUFFIX（域名后缀）</option>
                <option value="DOMAIN">DOMAIN（精确域名）</option>
                <option value="DOMAIN-KEYWORD">DOMAIN-KEYWORD（关键字）</option>
                <option value="IP-CIDR">IP-CIDR（目标 IP 段）</option>
                <option value="IP-CIDR6">IP-CIDR6（IPv6 目标段）</option>
              </select>
            </label>
            <label class="quick-field">
              <span>目标策略组</span>
              <select v-model="quickForm.target" name="analytics_quick_rule_target" class="form-input" required>
                <option v-for="t in resolvedTargetOptions" :key="t" :value="t">{{ t }}</option>
              </select>
            </label>
          </div>
          <label class="quick-field">
            <span>匹配值</span>
            <input
              v-model.trim="quickForm.value"
              name="analytics_quick_rule_value"
              class="form-input mono"
              required
              @input="activeChipKey = ''"
            />
          </label>
          <label class="quick-field">
            <span>备注（可选）</span>
            <input v-model.trim="quickForm.comment" name="analytics_quick_rule_comment" class="form-input" maxlength="256" />
          </label>
          <label v-if="supportsNoResolve" class="toggle-row">
            <span>跳过 DNS 解析 (no-resolve)</span>
            <input v-model="quickForm.no_resolve" name="analytics_quick_rule_no_resolve" type="checkbox" />
          </label>
          <div class="rule-preview-box">
            <span class="rule-preview-label">将写入自定义分流配置</span>
            <code class="mono">{{ liveRulePreview }}</code>
          </div>
        </form>
        <footer class="modal-footer">
          <button type="button" class="btn btn-secondary" :disabled="submittingQuickRule" @click="quickRuleDialog?.close()">取消</button>
          <button type="submit" form="analytics-quick-rule-form" class="btn btn-primary" :disabled="submittingQuickRule">
            {{ submittingQuickRule ? '保存中…' : '加入自定义分流' }}
          </button>
        </footer>
      </template>
      <template v-else>
        <div class="modal-header">
          <h2 id="analytics-quick-rule-title" class="modal-title">已写入自定义分流</h2>
          <button type="button" class="close-modal-btn" aria-label="关闭" @click="quickRuleDialog?.close()">
            <X :size="18" />
          </button>
        </div>
        <div class="modal-body quick-rule-body">
          <p class="form-note">规则 <code class="mono">{{ savedQuickPreview }}</code> 已置顶写入，当前内核正在运行，建议立即热重载使其生效。</p>
        </div>
        <footer class="modal-footer">
          <button type="button" class="btn btn-secondary" :disabled="reloadingQuick" @click="quickRuleDialog?.close()">稍后手动重载</button>
          <button type="button" class="btn btn-primary" :disabled="reloadingQuick" @click="reloadAfterQuickRule">
            {{ reloadingQuick ? '重载中…' : '立即热重载生效' }}
          </button>
        </footer>
      </template>
    </dialog>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { Plus, RefreshCw, Trash2, Workflow, X } from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import ReportTableScroll from '@/components/ReportTableScroll.vue'
import { adminApi } from '@/api/admin'
import { formatBytes } from '@/api/reports'
import { deriveConnectionRuleCandidates, formatMihomoRulePreview } from '@/composables/mihomoRuleHelper'
import { useToast } from '@/composables/useToast'

const props = defineProps({
  status: { type: Object, default: null },
  active: { type: Boolean, default: false },
  targetOptions: { type: Array, default: () => [] }
})
const emit = defineEmits(['updated'])

const toast = useToast()

const ranges = [
  { id: '30m', label: '30 分钟', trendDesc: '过去 30 分钟 · 按 1 分钟聚合' },
  { id: '1h', label: '1 小时', trendDesc: '过去 1 小时 · 按 1 分钟聚合' },
  { id: '24h', label: '24 小时', trendDesc: '过去 24 小时 · 按 15 分钟聚合' },
  { id: '7d', label: '7 天', trendDesc: '过去 7 天 · 按 1 小时聚合' }
]

const dimensions = [
  { id: 'domains', label: '域名排行', colLabel: '域名 / 主机' },
  { id: 'rules', label: '分流规则', colLabel: '命中规则' },
  { id: 'regions', label: '目标地区', colLabel: '目标国家 / 地区（GeoIP）' },
  { id: 'clients', label: '来源设备', colLabel: '局域网来源设备 IP' },
  { id: 'ips', label: '目标 IP', colLabel: '目标 IP / 归属地区' }
]

const palette = ['#6366f1', '#10b981', '#06b6d4', '#8b5cf6', '#f59e0b', '#ec4899']

const range = ref('24h')
const selectedRule = ref('')
const includeZero = ref(false)
const activeDim = ref('domains')
const searchQuery = ref('')
const sortBy = ref('total')
const flowScale = ref(1)

const data = ref(null)
const loading = ref(false)
const clearing = ref(false)
const confirmClear = ref(false)
const error = ref('')

let activeRequest = null
let pollTimer = null

const collectorRunning = computed(() => Boolean(props.status?.running ?? data.value?.collector?.running))
const summary = computed(() => data.value?.summary ?? {
  upload_total: 0,
  download_total: 0,
  total_bytes: 0,
  proxy_bytes: 0,
  direct_bytes: 0,
  proxy_ratio: 0,
  connections: 0,
  active_connections: 0,
  unique_domains: 0,
  active_rules: 0,
  peak_rx_rate: 0,
  peak_tx_rate: 0
})

const hasData = computed(() => Number(summary.value.total_bytes || 0) > 0 || Number(summary.value.connections || 0) > 0)
const activeRangeMeta = computed(() => ranges.find(r => r.id === range.value) || ranges[2])
const activeRangeLabel = computed(() => activeRangeMeta.value.label)
const trendTitle = computed(() => `流量趋势（${activeRangeMeta.value.trendDesc}）`)
const uploadPercentText = computed(() => {
  const total = Number(summary.value.total_bytes || 0)
  if (!total) return '0.0%'
  return `${((Number(summary.value.upload_total || 0) * 100) / total).toFixed(1)}%`
})
const proxyPctText = computed(() => `${Number(summary.value.proxy_ratio || 0).toFixed(1)}%`)

const lastUpdatedLabel = computed(() => {
  const ts = data.value?.collector?.last_collected_at
  if (!ts) return ''
  const ms = Date.parse(ts)
  if (!Number.isFinite(ms)) return ''
  return new Date(ms).toLocaleTimeString('zh-CN', { hour12: false })
})

const chainRules = computed(() => data.value?.chain_flow?.rules ?? [])
const activeRuleCount = computed(() => chainRules.value.filter(r => !r.is_zero).length)
const activeChainSummary = computed(() => {
  if (!selectedRule.value) {
    return `显示 ${activeRuleCount.value} 条活跃规则完整拓扑 · 共 ${formatInt(summary.value.connections)} 连接`
  }
  const hit = chainRules.value.find(r => r.key === selectedRule.value)
  if (!hit) return `当前聚焦：${selectedRule.value}`
  if (hit.is_zero) return `当前高亮：${hit.path_text}`
  return `当前高亮：${hit.path_text} · ${formatBytes(hit.total)} · ${formatInt(hit.connections)} 连接`
})

const flowLayout = computed(() => {
  const flow = data.value?.chain_flow
  if (!flow || !Array.isArray(flow.nodes) || !flow.nodes.length) {
    return { width: 960, height: 320, maxLayer: 2, headers: [], nodes: [], edges: [] }
  }
  const maxLayer = Math.max(2, Number(flow.max_layer || 2))
  const nodeW = 228
  const nodeH = 76
  const colGap = 54
  const padX = 24
  const rowPitch = 90
  const headerY = 48

  const byLayer = new Map()
  for (let l = 0; l <= maxLayer; l++) byLayer.set(l, [])
  for (const n of flow.nodes) {
    const layer = Math.min(maxLayer, Math.max(0, Number(n.layer || 0)))
    byLayer.get(layer).push(n)
  }

  let maxRows = 1
  for (const list of byLayer.values()) {
    if (list.length > maxRows) maxRows = list.length
  }

  const width = padX * 2 + (maxLayer + 1) * nodeW + maxLayer * colGap
  const height = Math.max(360, headerY + maxRows * rowPitch + 54)
  const colX = layer => padX + layer * (nodeW + colGap)

  const headers = []
  for (let l = 0; l <= maxLayer; l++) {
    let title = `Layer ${l}`
    if (l === 0) title = 'Layer 0 · 命中分流规则'
    else if (l === maxLayer) title = `Layer ${l} · 最终出口节点`
    else if (l === 1) title = 'Layer 1 · 一级策略组'
    else title = `Layer ${l} · 嵌套策略组`
    headers.push({ layer: l, x: colX(l), title })
  }

  const ruleFilter = selectedRule.value
  const positionedNodes = []
  const nodePosMap = new Map()

  for (let l = 0; l <= maxLayer; l++) {
    const list = byLayer.get(l) || []
    const totalColHeight = list.length * rowPitch
    const tallestHeight = maxRows * rowPitch
    const yOffset = list.length < maxRows ? Math.max(0, (tallestHeight - totalColHeight) / 2) : 0
    list.forEach((n, idx) => {
      const x = colX(l)
      const y = headerY + yOffset + idx * rowPitch
      const matchesRule = !ruleFilter
        ? true
        : (n.rule_key === ruleFilter || (Array.isArray(n.rules) && n.rules.includes(ruleFilter)))
      const stateClass = ruleFilter ? (matchesRule ? 'highlighted' : 'dimmed') : ''
      const item = { ...n, layer: l, x, y, stateClass }
      positionedNodes.push(item)
      nodePosMap.set(n.id, item)
    })
  }

  const edges = (flow.links || []).map(link => {
    const src = nodePosMap.get(link.source)
    const dst = nodePosMap.get(link.target)
    if (!src || !dst) return null
    const x1 = src.x + nodeW
    const y1 = src.y + nodeH / 2
    const x2 = dst.x
    const y2 = dst.y + nodeH / 2
    const dx = (x2 - x1) * 0.48
    const d = `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`
    const isHit = !ruleFilter || (Array.isArray(link.rules) && link.rules.includes(ruleFilter))
    const opacity = !ruleFilter ? 0.92 : (isHit ? 1 : 0.14)
    const flowColor = link.kind === 'direct' ? '#fb923c' : link.kind === 'proxy' ? '#34d399' : '#818cf8'
    const trackColor = link.kind === 'direct'
      ? 'rgba(251, 146, 60, 0.20)'
      : link.kind === 'proxy'
        ? 'rgba(52, 211, 153, 0.22)'
        : 'rgba(129, 140, 248, 0.22)'
    return { ...link, d, opacity, flowColor, trackColor }
  }).filter(Boolean)

  return { width, height, maxLayer, headers, nodes: positionedNodes, edges }
})

const outbounds = computed(() => data.value?.outbounds ?? [])
const topOutbounds = computed(() => {
  const list = outbounds.value
  const top = list.slice(0, 5)
  const rest = list.slice(5)
  const mapped = top.map((item, i) => ({
    ...item,
    color: item.is_direct ? '#10b981' : palette[i % palette.length]
  }))
  if (rest.length) {
    const total = rest.reduce((acc, r) => acc + Number(r.total || 0), 0)
    const ratio = rest.reduce((acc, r) => acc + Number(r.ratio || 0), 0)
    mapped.push({ name: `其他 (${rest.length})`, total, ratio, color: '#94a3b8' })
  }
  const maxTotal = mapped.reduce((m, item) => Math.max(m, Number(item.total || 0)), 0)
  return mapped.map(item => ({ ...item, barPct: maxTotal ? (Number(item.total || 0) * 100) / maxTotal : 0 }))
})

const donutSegments = computed(() => {
  const circ = 2 * Math.PI * 56
  let offset = 0
  return topOutbounds.value.map(item => {
    const len = Math.max(0, (Number(item.ratio || 0) / 100) * circ)
    const seg = { name: item.name, color: item.color, len: len.toFixed(2), offset: (-offset).toFixed(2) }
    offset += len
    return seg
  })
})

const trendChart = computed(() => {
  const pts = data.value?.trend ?? []
  const left = 56
  const right = 706
  const top = 18
  const bottom = 176
  const plotW = right - left
  const plotH = bottom - top

  let maxVal = 0
  for (const p of pts) {
    maxVal = Math.max(maxVal, Number(p.download || 0), Number(p.upload || 0))
  }
  if (maxVal <= 0) maxVal = 1024

  const gridY = [top, top + plotH * 0.25, top + plotH * 0.5, top + plotH * 0.75, bottom]
  const yLabels = [
    { y: top, text: formatBytes(maxVal) },
    { y: top + plotH * 0.5, text: formatBytes(maxVal * 0.5) },
    { y: bottom, text: '0 B' }
  ]

  if (!pts.length) {
    return { gridY, yLabels, xLabels: [], rxLine: '', rxArea: '', txLine: '', txArea: '' }
  }

  const coords = (key) => pts.map((p, i) => {
    const x = pts.length === 1 ? left : left + (i * plotW) / (pts.length - 1)
    const v = Math.max(0, Number(p[key] || 0))
    const y = bottom - (v / maxVal) * plotH
    return [Number(x.toFixed(1)), Number(y.toFixed(1))]
  })

  const buildPath = (list) => list.map(([x, y], i) => `${i === 0 ? 'M' : 'L'}${x},${y}`).join(' ')
  const rxPts = coords('download')
  const txPts = coords('upload')
  const rxLine = buildPath(rxPts)
  const txLine = buildPath(txPts)
  const rxArea = `${rxLine} L${rxPts[rxPts.length - 1][0]},${bottom} L${rxPts[0][0]},${bottom} Z`
  const txArea = `${txLine} L${txPts[txPts.length - 1][0]},${bottom} L${txPts[0][0]},${bottom} Z`

  const xLabels = []
  const tickCount = Math.min(5, pts.length)
  for (let i = 0; i < tickCount; i++) {
    const idx = tickCount === 1 ? 0 : Math.round((i * (pts.length - 1)) / (tickCount - 1))
    const x = pts.length === 1 ? left : left + (idx * plotW) / (pts.length - 1)
    xLabels.push({ x: Number(x.toFixed(1)), text: i === tickCount - 1 ? '现在' : (pts[idx].label || '') })
  }

  return { gridY, yLabels, xLabels, rxLine, rxArea, txLine, txArea }
})

const activeDimensionMeta = computed(() => dimensions.find(d => d.id === activeDim.value) || dimensions[0])
const currentRows = computed(() => {
  if (!data.value) return []
  return data.value[activeDim.value] ?? []
})
const filteredRows = computed(() => {
  const kw = searchQuery.value.toLowerCase()
  const rows = currentRows.value.filter(r => {
    if (!kw) return true
    return [r.name, r.sub, r.proxy, r.rule].some(v => String(v || '').toLowerCase().includes(kw))
  })
  return rows.slice().sort((a, b) => {
    if (sortBy.value === 'down') return Number(b.download || 0) - Number(a.download || 0)
    if (sortBy.value === 'conns') return Number(b.connections || 0) - Number(a.connections || 0)
    return Number(b.total || 0) - Number(a.total || 0)
  })
})

function nodeTypeLabel(type) {
  switch (type) {
    case 'rule': return '规则'
    case 'group': return '策略组'
    case 'proxy': return '出口'
    case 'direct': return '直连'
    case 'zero': return '0 流量'
    default: return '节点'
  }
}

function formatInt(val) {
  return Number(val || 0).toLocaleString('en-US')
}

function formatRate(bytesPerSec) {
  const v = Number(bytesPerSec || 0)
  if (!v) return '0 B/s'
  return `${formatBytes(v)}/s`
}

function formatRowPct(rowTotal) {
  const total = Number(summary.value.total_bytes || 0)
  if (!total) return '0.0%'
  return `${((Number(rowTotal || 0) * 100) / total).toFixed(1)}%`
}

function formatRelativeUnix(sec) {
  const s = Number(sec || 0)
  if (!s) return '—'
  const diff = Math.max(0, Math.round(Date.now() / 1000 - s))
  if (diff < 10) return '刚刚'
  if (diff < 60) return `${diff} 秒前`
  if (diff < 3600) return `${Math.floor(diff / 60)} 分钟前`
  if (diff < 86400) return `${Math.floor(diff / 3600)} 小时前`
  return `${Math.floor(diff / 86400)} 天前`
}

function zoomFlow(delta) {
  flowScale.value = Math.min(1.25, Math.max(0.75, Number((flowScale.value + delta).toFixed(2))))
}

function resetFlow() {
  flowScale.value = 1
  if (selectedRule.value) selectRule('')
}

function onNodeClick(node) {
  if (node?.rule_key) {
    selectRule(selectedRule.value === node.rule_key ? '' : node.rule_key)
  }
}

async function fetchAnalytics(silent = true) {
  activeRequest?.abort()
  const ac = new AbortController()
  activeRequest = ac
  if (!silent) loading.value = true
  try {
    const params = {
      range: range.value,
      include_zero: includeZero.value ? '1' : '0'
    }
    if (selectedRule.value) params.rule = selectedRule.value
    data.value = await adminApi.mihomoAnalytics(params, ac.signal)
    error.value = ''
  } catch (err) {
    if (!ac.signal.aborted) error.value = err.message || '读取流量统计失败'
  } finally {
    if (activeRequest === ac) activeRequest = null
    if (!silent) loading.value = false
  }
}

function setRange(next) {
  if (range.value === next) return
  range.value = next
  fetchAnalytics(false)
}

function selectRule(key) {
  selectedRule.value = key || ''
  fetchAnalytics(false)
}

function onToggleZero() {
  fetchAnalytics(false)
}

const canQuickRule = computed(() => activeDim.value === 'domains' || activeDim.value === 'ips')
const quickRuleDialog = ref(null)
const quickStep = ref('edit')
const quickSourceRow = ref(null)
const candidateChips = ref([])
const activeChipKey = ref('')
const quickError = ref('')
const submittingQuickRule = ref(false)
const reloadingQuick = ref(false)
const savedQuickPreview = ref('')
const quickForm = reactive({
  type: 'DOMAIN-SUFFIX',
  value: '',
  target: 'DIRECT',
  no_resolve: false,
  comment: ''
})

const resolvedTargetOptions = computed(() => {
  const list = Array.isArray(props.targetOptions) && props.targetOptions.length
    ? [...props.targetOptions]
    : ['DIRECT', 'REJECT']
  if (quickForm.target && !list.includes(quickForm.target)) list.unshift(quickForm.target)
  return list
})
const supportsNoResolve = computed(() => quickForm.type === 'IP-CIDR' || quickForm.type === 'IP-CIDR6')
const liveRulePreview = computed(() => formatMihomoRulePreview({
  type: quickForm.type,
  value: quickForm.value,
  target: quickForm.target,
  no_resolve: supportsNoResolve.value ? quickForm.no_resolve : false
}))

function openQuickRule(row) {
  quickSourceRow.value = row
  quickStep.value = 'edit'
  quickError.value = ''
  const isIP = activeDim.value === 'ips'
  const syntheticConn = {
    metadata: isIP ? { destinationIP: row.name } : { host: row.name }
  }
  const chips = deriveConnectionRuleCandidates(syntheticConn)
  candidateChips.value = chips
  const first = chips[0] || {
    key: '',
    type: isIP ? (row.name?.includes(':') ? 'IP-CIDR6' : 'IP-CIDR') : 'DOMAIN-SUFFIX',
    value: row.name || '',
    no_resolve: isIP
  }
  activeChipKey.value = first.key || ''
  quickForm.type = first.type
  quickForm.value = first.value
  quickForm.no_resolve = Boolean(first.no_resolve)
  quickForm.target = resolvedTargetOptions.value[0] || 'DIRECT'
  quickForm.comment = row.name ? `来自流量统计 ${row.name}` : '来自流量统计'
  quickRuleDialog.value?.showModal()
}

function applyCandidateChip(chip) {
  activeChipKey.value = chip.key
  quickForm.type = chip.type
  quickForm.value = chip.value
  quickForm.no_resolve = Boolean(chip.no_resolve)
}

async function submitQuickRule() {
  if (submittingQuickRule.value) return
  quickError.value = ''
  submittingQuickRule.value = true
  try {
    const running = Boolean(props.status?.running)
    const res = await adminApi.addMihomoRule({
      type: quickForm.type,
      value: quickForm.value,
      target: quickForm.target,
      no_resolve: supportsNoResolve.value ? quickForm.no_resolve : false,
      enabled: true,
      comment: quickForm.comment,
      skip_reload: running
    })
    emit('updated', res)
    if (running) {
      savedQuickPreview.value = liveRulePreview.value
      quickStep.value = 'reload'
    } else {
      quickRuleDialog.value?.close()
      toast.success('已加入自定义分流（内核未运行，启动时将自动应用）')
    }
  } catch (err) {
    quickError.value = err.message || '添加分流规则失败'
  } finally {
    submittingQuickRule.value = false
  }
}

async function reloadAfterQuickRule() {
  if (reloadingQuick.value) return
  reloadingQuick.value = true
  try {
    const res = await adminApi.reloadMihomo()
    emit('updated', res)
    quickRuleDialog.value?.close()
    toast.success('Mihomo 配置已热重载生效')
  } catch (err) {
    toast.error(err.message || '重载配置失败')
  } finally {
    reloadingQuick.value = false
  }
}

async function clearHistory() {
  clearing.value = true
  error.value = ''
  try {
    await adminApi.clearMihomoAnalytics()
    confirmClear.value = false
    selectedRule.value = ''
    toast.success('已清空历史流量统计')
    await fetchAnalytics(false)
  } catch (err) {
    error.value = err.message || '清空失败'
  } finally {
    clearing.value = false
  }
}

function stopPoll() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function syncPoll() {
  stopPoll()
  if (!props.active) return
  pollTimer = setInterval(() => {
    if (document.visibilityState === 'visible' && props.active) {
      fetchAnalytics(true)
    }
  }, 5000)
}

watch(() => props.active, (isActive) => {
  if (isActive) {
    fetchAnalytics(!data.value ? false : true)
    syncPoll()
  } else {
    stopPoll()
  }
})

onMounted(() => {
  if (props.active) {
    fetchAnalytics(false)
    syncPoll()
  }
})

onBeforeUnmount(() => {
  stopPoll()
  activeRequest?.abort()
})
</script>

<style scoped>
.mihomo-analytics {
  display: grid;
  gap: 16px;
  min-width: 0;
}
.analytics-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
}
.range-group {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-md);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.range-btn {
  border: 0;
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  padding: 6px 12px;
  border-radius: calc(var(--radius-md) - 4px);
  cursor: pointer;
}
.range-btn:hover { color: var(--ink); }
.range-btn.active {
  background: var(--brand-gradient);
  color: #ffffff;
}
.toolbar-right {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.collector-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 600;
}
.collector-pill.live {
  background: rgba(16, 185, 129, 0.12);
  color: var(--ok);
  border-color: rgba(16, 185, 129, 0.28);
}
.collector-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--faint);
}
.collector-dot.live { background: var(--ok); }
.muted-meta {
  font-size: 12px;
  color: var(--muted);
  white-space: nowrap;
}
.spin {
  animation: mhSpin 0.9s linear infinite;
}
@keyframes mhSpin {
  to { transform: rotate(360deg); }
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}
.kpi-card :deep(.card-inner) {
  padding: 15px 17px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.kpi-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
}
.kpi-val {
  font-size: 22px;
  font-weight: 750;
  color: var(--ink);
  letter-spacing: -0.4px;
}
.kpi-unit {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--muted);
}
.kpi-sub {
  font-size: 11.5px;
  color: var(--muted);
}
.kpi-sub strong { color: var(--ink-secondary); font-family: var(--mono); }
.split-bar {
  height: 6px;
  border-radius: 99px;
  background: var(--strip-bg);
  overflow: hidden;
  display: flex;
  margin-top: 2px;
}
.split-proxy { background: var(--brand-gradient); }
.split-direct { background: var(--ok); }

/* Rule Chain Flow */
.flow-card :deep(.card-inner),
.chart-card :deep(.card-inner),
.drill-card :deep(.card-inner) {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}
.card-title-wrap h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
  color: var(--ink);
  display: flex;
  align-items: center;
  gap: 7px;
}
.card-title-wrap p {
  margin: 3px 0 0;
  font-size: 12px;
  color: var(--muted);
}
.brand-icon { color: var(--brand-light); flex-shrink: 0; }
.zero-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ink-secondary);
  cursor: pointer;
}
.flow-rule-bar {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.rule-pills {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.rule-filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 11px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--card-bg);
  color: var(--ink-secondary);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: border-color 0.15s ease, color 0.15s ease, background-color 0.15s ease;
}
.rule-filter-pill:hover { border-color: var(--brand-light); color: var(--ink); }
.rule-filter-pill.active {
  background: var(--brand-gradient);
  color: #ffffff;
  border-color: transparent;
}
.rule-filter-pill.zero-rule {
  border-style: dashed;
  color: var(--muted);
}
.pill-stat {
  font-family: var(--mono);
  font-size: 10.5px;
  opacity: 0.85;
}
.flow-meta-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}
.flow-legend {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
  color: var(--muted);
}
.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
}
.legend-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.dot-rule { background: #6366f1; }
.dot-group { background: #8b5cf6; }
.dot-proxy { background: #10b981; }
.dot-direct { background: #f97316; }
.dot-cyan { background: #06b6d4; }

.flow-active-summary {
  padding: 4px 12px;
  border-radius: var(--radius-pill);
  background: rgba(99, 102, 241, 0.12);
  color: var(--brand-light);
  border: 1px solid rgba(99, 102, 241, 0.25);
  font-size: 12px;
  font-weight: 600;
}

.flow-canvas-scroll {
  overflow-x: auto;
  border: 1px solid var(--line);
  border-radius: 14px;
  background-color: var(--strip-bg);
  background-image: radial-gradient(rgba(148, 163, 184, 0.20) 1.25px, transparent 1.25px);
  background-size: 18px 18px;
  position: relative;
}
.flow-stage-sizer {
  margin: 0 auto;
  position: relative;
}
.flow-stage {
  position: relative;
  transform-origin: top left;
}
.flow-col-headers {
  position: absolute;
  top: 14px;
  left: 0;
  right: 0;
  height: 22px;
  pointer-events: none;
}
.flow-col-tag {
  position: absolute;
  width: 228px;
  font-size: 11px;
  font-weight: 700;
  color: var(--muted);
}
.flow-svg {
  position: absolute;
  inset: 0;
  pointer-events: none;
}
.flow-edge-track {
  fill: none;
  stroke-width: 2.2;
}
.flow-edge-flow {
  fill: none;
  stroke-width: 2.6;
  stroke-linecap: round;
  stroke-dasharray: 6 12;
  animation: mhFlowDash 1.4s linear infinite;
}
.flow-edge-zero {
  fill: none;
  stroke: rgba(148, 163, 184, 0.35);
  stroke-width: 1.6;
  stroke-dasharray: 4 4;
}
@keyframes mhFlowDash {
  to { stroke-dashoffset: -36; }
}

.chain-node {
  position: absolute;
  width: 228px;
  height: 76px;
  border-radius: 12px;
  background: var(--card-bg);
  border: 1.5px solid var(--line);
  padding: 9px 11px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  cursor: pointer;
  transition: opacity 0.2s ease, border-color 0.2s ease;
}
.chain-node:hover { border-color: var(--brand-light); }
.chain-node.dimmed { opacity: 0.22; }
.chain-node.highlighted {
  border-color: var(--brand-light);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.16);
}
.chain-node.type-proxy.highlighted {
  border-color: var(--ok);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.16);
}
.chain-node.type-direct.highlighted {
  border-color: #f97316;
  box-shadow: 0 0 0 3px rgba(249, 115, 22, 0.16);
}
.chain-node.type-zero {
  border-style: dashed;
  opacity: 0.72;
}
.node-port {
  position: absolute;
  top: 50%;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--card-bg);
  border: 2px solid var(--faint);
  transform: translateY(-50%);
}
.node-port.in { left: -5px; }
.node-port.out { right: -5px; }
.chain-node.highlighted .node-port { border-color: var(--brand-light); }
.node-top {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.node-badge {
  font-size: 10px;
  font-weight: 700;
  padding: 1.5px 6px;
  border-radius: 5px;
  flex-shrink: 0;
}
.badge-rule, .badge-zero { background: rgba(99, 102, 241, 0.14); color: var(--brand-light); }
.badge-group { background: rgba(139, 92, 246, 0.14); color: #8b5cf6; }
.badge-proxy { background: rgba(16, 185, 129, 0.14); color: var(--ok); }
.badge-direct { background: rgba(249, 115, 22, 0.14); color: #f97316; }
.node-title {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.node-stats {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-family: var(--mono);
  font-size: 10px;
  color: var(--muted);
  white-space: nowrap;
}
.node-stats > span { white-space: nowrap; }
.node-rx-tx { display: inline-flex; gap: 6px; white-space: nowrap; }
.node-rx-tx strong { color: var(--ink-secondary); }
.analytics-table td.nowrap-cell { white-space: nowrap; }
.analytics-table td.domain-cell { min-width: 220px; }

.canvas-controls {
  position: absolute;
  left: 12px;
  bottom: 10px;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border-radius: 9px;
  background: var(--card-bg);
  border: 1px solid var(--line);
  z-index: 4;
}
.canvas-ctrl-btn {
  border: 0;
  background: transparent;
  color: var(--ink-secondary);
  font-family: var(--mono);
  font-size: 11.5px;
  font-weight: 650;
  height: 26px;
  min-width: 26px;
  padding: 0 7px;
  border-radius: 6px;
  cursor: pointer;
}
.canvas-ctrl-btn:hover { background: var(--strip-bg); }
.flow-empty {
  padding: 36px 16px;
  text-align: center;
  color: var(--muted);
  display: grid;
  justify-items: center;
  gap: 8px;
  font-size: 13px;
  border: 1px dashed var(--line);
  border-radius: var(--radius-md);
}
.empty-icon { color: var(--faint); }

/* Charts Row */
.charts-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr);
  gap: 16px;
}
.svg-box { width: 100%; overflow: hidden; }
.legend { display: flex; align-items: center; gap: 12px; color: var(--muted); }
.chip-pill {
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  font-size: 11.5px;
  color: var(--ink-secondary);
}
.donut-layout {
  display: grid;
  grid-template-columns: 156px minmax(0, 1fr);
  gap: 16px;
  align-items: center;
}
.donut-wrap {
  position: relative;
  width: 156px;
  height: 156px;
  margin: 0 auto;
}
.donut-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  pointer-events: none;
}
.donut-center strong { font-size: 15px; color: var(--ink); }
.donut-center span { font-size: 11px; color: var(--muted); }
.node-bars { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.node-bar-row { display: flex; flex-direction: column; gap: 4px; }
.node-bar-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; }
.node-name { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--ink); min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.node-val { font-size: 11.5px; color: var(--muted); white-space: nowrap; }
.progress-track { height: 6px; border-radius: 99px; background: var(--strip-bg); overflow: hidden; }
.progress-fill { height: 100%; border-radius: 99px; }

/* Multi-Dimension Drilldown */
.drill-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
}
.dim-tabs {
  display: inline-flex;
  gap: 4px;
  padding: 4px;
  border-radius: 11px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  overflow-x: auto;
  max-width: 100%;
}
.dim-tab {
  border: 0;
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 12.5px;
  font-weight: 600;
  padding: 6px 13px;
  border-radius: 8px;
  cursor: pointer;
  white-space: nowrap;
}
.dim-tab.active {
  background: var(--brand-gradient);
  color: #ffffff;
}
.search-sort {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.focus-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-radius: var(--radius-pill);
  background: rgba(99, 102, 241, 0.14);
  color: var(--brand-light);
  border: 1px solid rgba(99, 102, 241, 0.3);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}
.search-input { min-width: 190px; height: 34px; }
.sort-select { width: auto; height: 34px; }
.rank-num { color: var(--muted); font-weight: 700; }
.entity-main { font-weight: 650; color: var(--ink); word-break: break-all; }
.entity-sub { font-size: 11px; color: var(--muted); margin-top: 2px; }
.proxy-pill {
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 600;
  background: rgba(99, 102, 241, 0.12);
  color: var(--brand-light);
  white-space: nowrap;
}
.proxy-pill.direct {
  background: rgba(16, 185, 129, 0.14);
  color: var(--ok);
}
.rule-pill {
  display: inline-flex;
  padding: 2.5px 8px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  font-size: 11px;
  color: var(--muted);
  white-space: nowrap;
}
.share-cell { display: flex; align-items: center; gap: 8px; min-width: 110px; }
.share-bar { flex: 1; height: 6px; border-radius: 99px; background: var(--strip-bg); overflow: hidden; }
.share-fill { height: 100%; border-radius: 99px; background: var(--brand-gradient); }
.share-pct { font-size: 11.5px; width: 44px; text-align: right; }
.mono { font-family: var(--mono); }
.quick-rule-btn { min-height: 30px; padding: 4px 9px; font-size: 12px; }
.quick-rule-dialog { width: min(560px, 94vw); }
.quick-rule-body { display: grid; gap: 12px; }
.modal-title-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.quick-context-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.quick-field { display: grid; gap: 6px; font-size: 12px; color: var(--ink-secondary); }
.quick-form-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.quick-chips-row { display: flex; flex-wrap: wrap; gap: 6px; }
.chip-btn {
  padding: 5px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12px;
  cursor: pointer;
}
.chip-btn.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: var(--brand);
  color: var(--brand-light);
  font-weight: 600;
}
.rule-preview-box {
  display: grid;
  gap: 4px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px dashed var(--line);
  font-size: 12px;
}
.rule-preview-label { color: var(--muted); }

@media (max-width: 1120px) {
  .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .charts-grid { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 640px) {
  .kpi-grid,
  .quick-form-grid,
  .donut-layout { grid-template-columns: minmax(0, 1fr); }
  .search-input { min-width: 0; width: 100%; }
  .search-sort { width: 100%; }
  .sort-select { width: 100%; }
}
@media (prefers-reduced-motion: reduce) {
  .flow-edge-flow,
  .spin { animation: none; }
}
</style>
