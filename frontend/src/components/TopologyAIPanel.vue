<template>
  <aside class="topo-ai-panel" aria-label="AI 拓扑增强助手">
    <header class="topo-ai-head">
      <div class="topo-ai-title-wrap">
        <span class="topo-ai-kicker">
          <Sparkles :size="11" />
          <span>AI 拓扑编排</span>
        </span>
        <h2>AI 增强助手</h2>
      </div>
      <div class="topo-ai-head-actions">
        <button
          type="button"
          class="topo-icon-btn topo-history-toggle"
          :class="{ active: showHistory }"
          title="AI 聊天记录"
          aria-label="聊天记录"
          :aria-expanded="showHistory"
          @click="toggleHistory"
        >
          <History :size="15" />
          <span v-if="historyEntries.length" class="topo-history-badge mono">{{ historyEntries.length }}</span>
        </button>
        <button
          type="button"
          class="topo-icon-btn"
          title="新建对话"
          aria-label="新建对话"
          :disabled="sending || (!currentMessages.length && !draft)"
          @click="startNewConversation"
        >
          <SquarePen :size="15" />
        </button>
        <button
          type="button"
          class="topo-icon-btn"
          title="收起 AI 面板"
          aria-label="收起 AI 面板"
          @click="emit('close')"
        >
          <X :size="16" />
        </button>
      </div>
    </header>

    <!-- Model Connection Bar -->
    <div class="topo-ai-provider-bar">
      <span class="topo-ai-dot" :class="{ ok: Boolean(activeProvider) }" aria-hidden="true" />
      <span class="topo-ai-provider-name">
        {{ loadingSettings ? '正在读取模型配置…' : (activeProvider ? activeProvider.name : '尚未配置 AI 模型') }}
      </span>
      <RouterLink to="/settings/ai" class="topo-ai-settings-link">
        <Settings2 :size="13" />
        <span>接入设置</span>
      </RouterLink>
    </div>

    <!-- Collapsible Chat History Drawer -->
    <section v-if="showHistory" class="topo-ai-history" aria-label="AI 聊天记录">
      <div class="topo-ai-history-head">
        <div class="topo-ai-history-title">
          <strong>聊天记录</strong>
          <span class="mono">{{ filteredHistory.length }}</span>
        </div>
        <div class="topo-ai-history-controls">
          <div class="topo-ai-history-tabs" role="tablist" aria-label="记录筛选范围">
            <button
              type="button"
              role="tab"
              class="topo-ai-history-tab"
              :class="{ active: historyScope === 'canvas' }"
              :aria-selected="historyScope === 'canvas'"
              @click="historyScope = 'canvas'"
            >
              当前画布
            </button>
            <button
              type="button"
              role="tab"
              class="topo-ai-history-tab"
              :class="{ active: historyScope === 'all' }"
              :aria-selected="historyScope === 'all'"
              @click="historyScope = 'all'"
            >
              全部
            </button>
          </div>
          <button
            v-if="historyEntries.length"
            type="button"
            class="topo-ai-history-clear"
            :disabled="sending"
            @click="clearAllHistory"
          >
            清空
          </button>
        </div>
      </div>

      <div v-if="!filteredHistory.length" class="topo-ai-history-empty">
        <span>{{ historyScope === 'canvas' ? '当前画布暂无保存的聊天记录。' : '还没有保存的 AI 聊天记录。' }}</span>
        <button
          v-if="historyScope === 'canvas' && historyEntries.length"
          type="button"
          class="topo-ai-history-link"
          @click="historyScope = 'all'"
        >
          查看全部画布（{{ historyEntries.length }}）
        </button>
      </div>

      <div v-else class="topo-ai-history-list">
        <div
          v-for="row in filteredHistory"
          :key="row.id"
          class="topo-ai-history-row"
          :class="{ active: row.id === currentThread.id }"
        >
          <button
            type="button"
            class="topo-ai-history-open"
            :aria-current="row.id === currentThread.id ? 'true' : undefined"
            :disabled="sending"
            @click="restoreConversation(row)"
          >
            <div class="topo-ai-history-row-top">
              <span class="topo-ai-history-name">{{ row.title }}</span>
              <small class="mono">{{ formatHistoryTime(row.updated) }}</small>
            </div>
            <div class="topo-ai-history-row-meta">
              <span>{{ Math.max(1, Math.ceil(row.messages.length / 2)) }} 轮</span>
              <span v-if="historyScope === 'all' && row.canvasName" class="topo-ai-history-canvas">
                {{ row.canvasName }}
              </span>
              <span v-if="row.model" class="topo-ai-history-model mono">{{ row.model }}</span>
            </div>
          </button>
          <button
            type="button"
            class="topo-icon-btn topo-history-del"
            :disabled="sending"
            :aria-label="`删除对话 ${row.title}`"
            title="删除该条记录"
            @click="deleteConversation(row)"
          >
            <Trash2 :size="13" />
          </button>
        </div>
      </div>
    </section>

    <!-- Mode & Context Controls -->
    <div class="topo-ai-controls">
      <div class="topo-ai-modes" role="radiogroup" aria-label="AI 拓扑编排模式">
        <button
          v-for="m in MODES"
          :key="m.id"
          type="button"
          role="radio"
          class="topo-ai-mode-btn"
          :class="{ active: mode === m.id }"
          :aria-checked="mode === m.id"
          :title="m.tip"
          :disabled="sending"
          @click="mode = m.id"
        >
          {{ m.label }}
        </button>
      </div>

      <label class="topo-ai-ctx-toggle" title="自动参考当前网关已配置的反向代理上游、端口转发与 WOL 主机信息">
        <input v-model="includeGatewayContext" type="checkbox" :disabled="sending" />
        <span>结合当前网关配置（反代 / 端口转发 / WOL）</span>
      </label>
    </div>

    <!-- Conversation & Quick Prompts -->
    <div ref="timelineRef" class="topo-ai-timeline" role="log" aria-label="AI 拓扑编排记录" :aria-busy="sending">
      <!-- Unconfigured Model Empty State -->
      <div v-if="!loadingSettings && !providers.length" class="topo-ai-unconfigured">
        <div class="topo-ai-empty-badge">
          <Sparkles :size="20" />
        </div>
        <h3>配置模型后即可智能绘图</h3>
        <p v-if="settingsError" class="topo-ai-error-text">{{ settingsError }}</p>
        <p v-else>支持 OpenAI、Anthropic、DeepSeek、通义千问及本地 Ollama 等兼容接口，用自然语言一键创建、补充与修改设备网口和连线。</p>
        <RouterLink to="/settings/ai" class="btn btn-primary btn-sm">
          <Settings2 :size="14" />
          <span>配置模型接入点</span>
        </RouterLink>
      </div>

      <!-- Ready Empty State + Quick Starters -->
      <div v-else-if="!currentMessages.length" class="topo-ai-welcome">
        <div class="topo-ai-welcome-card">
          <p class="topo-ai-welcome-title">
            {{ isCanvasEmpty ? '从零生成完整网络拓扑' : `基于「${canvas?.name || '当前画布'}」继续补充或编辑` }}
          </p>
          <p class="topo-ai-welcome-desc">
            生成结果会实时呈现在画布上，随时可按 <kbd class="mono">Ctrl+Z</kbd> 回退一步、<kbd class="mono">Ctrl+Shift+Z</kbd> 前进一步。
          </p>
        </div>

        <div class="topo-ai-prompts-group">
          <span class="topo-ai-prompts-label">快捷指令示例</span>
          <button
            v-for="item in quickPrompts"
            :key="item.label"
            type="button"
            class="topo-ai-prompt-chip"
            :disabled="sending || !activeProvider"
            @click="submitPrompt(item.prompt, item.mode)"
          >
            <Wand2 :size="13" class="topo-ai-chip-icon" />
            <span>{{ item.label }}</span>
          </button>
        </div>
      </div>

      <!-- Message Stream -->
      <template v-else>
        <article
          v-for="msg in currentMessages"
          :key="msg.id"
          v-show="msg.role !== 'assistant' || !msg.streaming || msg.content"
          class="topo-ai-msg"
          :class="[msg.role, { streaming: msg.streaming }]"
        >
          <template v-if="msg.role === 'user'">
            <div v-if="msg.selectionTag" class="topo-ai-msg-target">{{ msg.selectionTag }}</div>
            <p class="topo-ai-user-text">{{ msg.displayContent || msg.content }}</p>
          </template>

          <template v-else>
            <div class="topo-ai-byline">
              <Sparkles :size="13" />
              <span>AI 拓扑架构师</span>
              <small v-if="msg.model" class="mono">{{ msg.model }}</small>
            </div>
            <div class="topo-ai-markdown" v-html="renderMarkdown(msg.streaming ? sanitizeStreamingPreview(msg.content) : msg.content)" />
            <p v-if="msg.hint" class="topo-ai-hint-box">{{ msg.hint }}</p>

            <!-- Applied / Version Snapshot Card -->
            <div v-if="msg.canvas" class="topo-ai-result-card">
              <div class="topo-ai-result-head">
                <span class="topo-ai-result-title">拓扑编排方案</span>
                <span
                  class="topo-ai-status-pill"
                  :class="msg.canvasSig === currentCanvasSig ? 'is-active' : 'is-history'"
                >
                  {{ msg.canvasSig === currentCanvasSig ? '当前画布生效中' : '历史生成版本' }}
                </span>
              </div>

              <div v-if="msg.summary" class="topo-ai-diff-tags mono">
                <span v-if="msg.summary.added_nodes" class="diff-add">+{{ msg.summary.added_nodes }} 设备</span>
                <span v-if="msg.summary.updated_nodes" class="diff-mod">~{{ msg.summary.updated_nodes }} 更新</span>
                <span v-if="msg.summary.removed_nodes" class="diff-del">-{{ msg.summary.removed_nodes }} 移除</span>
                <span v-if="msg.summary.added_edges" class="diff-add">+{{ msg.summary.added_edges }} 连线</span>
                <span class="diff-total">
                  共 {{ msg.summary.total_nodes }} 设备 · {{ msg.summary.total_edges }} 线 · {{ msg.summary.total_zones }} 区
                </span>
              </div>

              <div class="topo-ai-result-actions">
                <template v-if="msg.canvasSig === currentCanvasSig">
                  <button
                    type="button"
                    class="btn btn-secondary btn-sm"
                    :disabled="!canUndo || sending"
                    title="撤销本次变更 (Ctrl/Cmd+Z)"
                    @click="emit('undo')"
                  >
                    <Undo2 :size="13" />
                    <span>回退一步</span>
                  </button>
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm"
                    title="将画布自适应居中查看"
                    @click="emit('fit-screen')"
                  >
                    <Maximize2 :size="13" />
                    <span>居中查看</span>
                  </button>
                </template>
                <template v-else>
                  <button
                    type="button"
                    class="btn btn-primary btn-sm"
                    :disabled="sending"
                    @click="reapplySnapshot(msg)"
                  >
                    <Check :size="13" />
                    <span>套用此版本</span>
                  </button>
                </template>
              </div>
            </div>
          </template>
        </article>

        <div v-if="sending && !streamingStarted" class="topo-ai-waiting" role="status">
          <Loader2 :size="14" class="spin" />
          <span>AI 正在规划拓扑节点、网口与坐标排版…</span>
        </div>
      </template>

      <p v-if="errorMsg" class="topo-ai-error-banner" role="alert">{{ errorMsg }}</p>
    </div>

    <!-- Composer Footer -->
    <footer class="topo-ai-footer">
      <!-- Selected Element Context Chip -->
      <div v-if="selectedElementSummary && useSelectionContext" class="topo-ai-sel-chip">
        <span class="topo-ai-sel-text">
          针对选中：<strong>{{ selectedElementSummary.label }}</strong>
        </span>
        <button
          type="button"
          class="topo-ai-sel-close"
          title="取消针对当前选中元素"
          aria-label="取消针对当前选中元素"
          @click="useSelectionContext = false"
        >
          <X :size="12" />
        </button>
      </div>

      <form class="topo-ai-composer" @submit.prevent="submitPrompt()">
        <textarea
          ref="promptInputRef"
          v-model="draft"
          rows="3"
          maxlength="4000"
          aria-label="输入网络拓扑 AI 指令"
          :disabled="!activeProvider"
          :placeholder="composerPlaceholder"
          @keydown.enter="onTextareaEnter"
        />

        <div class="topo-ai-composer-bar">
          <template v-if="activeProvider">
            <select
              aria-label="选择 AI 模型"
              class="topo-ai-select topo-ai-model-select"
              :title="activeModel"
              :value="JSON.stringify([activeProvider.id, activeModel])"
              :disabled="sending"
              @change="onModelChange"
            >
              <optgroup v-for="p in providers" :key="p.id" :label="p.name">
                <option v-for="m in p.models" :key="m" :value="JSON.stringify([p.id, m])">
                  {{ m }}
                </option>
              </optgroup>
            </select>

            <select
              v-model="effortChoice"
              aria-label="思考强度"
              title="模型思考强度"
              class="topo-ai-select topo-ai-effort-select"
              :disabled="sending"
            >
              <option :value="null">默认{{ activeProvider.effort ? ` · ${EFFORT_LABELS[activeProvider.effort]}` : '' }}</option>
              <option value="">标准</option>
              <option value="low">低</option>
              <option value="medium">中</option>
              <option value="high">高</option>
            </select>
          </template>

          <button
            v-if="sending"
            type="button"
            class="btn btn-secondary btn-sm topo-ai-send-btn"
            title="停止生成"
            aria-label="停止生成"
            @click="stopGeneration"
          >
            <Square :size="13" />
            <span>停止</span>
          </button>
          <button
            v-else
            type="submit"
            class="btn btn-primary btn-sm topo-ai-send-btn"
            :disabled="!activeProvider || !draft.trim()"
            title="发送指令 (Enter)"
            aria-label="发送指令"
          >
            <ArrowUp :size="15" />
            <span>生成</span>
          </button>
        </div>
      </form>
    </footer>
  </aside>
</template>

<script>
import { reactive, ref } from 'vue'
import { onAssistantReset } from '@/composables/useAssistant'
import {
  clearTopologyAIHistory,
  readTopologyAIHistory,
  removeTopologyAIConversation,
  upsertTopologyAIConversation
} from '@/api/topologyAiHistory'

// Persist per-canvas active threads & full browser chat history across panel toggle, route navigation, and restarts
const sessionThreadsByCanvas = reactive({})
const sessionHistoryEntries = ref(readTopologyAIHistory())
const sessionModelChoice = ref(null)
const sessionEffortChoice = ref(null)
const sessionMode = ref('auto')
const sessionIncludeGatewayContext = ref(true)

onAssistantReset(({ clearStorage } = {}) => {
  for (const key of Object.keys(sessionThreadsByCanvas)) {
    delete sessionThreadsByCanvas[key]
  }
  if (clearStorage) {
    sessionHistoryEntries.value = clearTopologyAIHistory()
  } else {
    sessionHistoryEntries.value = []
  }
  sessionModelChoice.value = null
  sessionEffortChoice.value = null
})
</script>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, watch } from 'vue'
import MarkdownIt from 'markdown-it'
import {
  ArrowUp,
  Check,
  History,
  Loader2,
  Maximize2,
  Settings2,
  Sparkles,
  Square,
  SquarePen,
  Trash2,
  Undo2,
  Wand2,
  X
} from 'lucide-vue-next'
import { adminApi } from '@/api/admin'
import {
  canvasSnapshotSignature,
  cloneCanvasData,
  createTopologyId,
  sanitizeCanvasForSave
} from '@/api/topology'

const props = defineProps({
  canvas: { type: Object, default: null },
  selection: { type: Object, default: null },
  canUndo: { type: Boolean, default: false },
  canRedo: { type: Boolean, default: false }
})

const emit = defineEmits([
  'close',
  'apply-canvas',
  'undo',
  'redo',
  'fit-screen'
])

const MODES = [
  { id: 'auto', label: '智能编排', tip: '自动根据画布现状与描述判断新建、补充或修改' },
  { id: 'supplement', label: '补充扩展', tip: '严格保留现有设备与连线，仅新增补充节点与接线' },
  { id: 'edit', label: '局部修改', tip: '按指令调整设备属性、网口数量、接线映射或重排布局' },
  { id: 'create', label: '全新创建', tip: '按描述从零构建整张网络拓扑图' }
]

const EFFORT_LABELS = { low: '低', medium: '中', high: '高' }

const md = new MarkdownIt({ html: false, breaks: true }).disable(['image', 'link'])

const loadingSettings = ref(true)
const settingsError = ref('')
const settingsData = ref(null)
const modelChoice = sessionModelChoice
const effortChoice = sessionEffortChoice

const mode = sessionMode
const includeGatewayContext = sessionIncludeGatewayContext
const useSelectionContext = ref(true)
const showHistory = ref(false)
const historyScope = ref('canvas') // 'canvas' | 'all'
const draft = ref('')
const sending = ref(false)
const errorMsg = ref('')

// Per-canvas active threads + persistent browser history entries
const threadsByCanvas = sessionThreadsByCanvas
const historyEntries = sessionHistoryEntries
const dateFormat = new Intl.DateTimeFormat('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })

const timelineRef = ref(null)
const promptInputRef = ref(null)
let settingsAbort = null
let turnAbort = null

const providers = computed(() => (settingsData.value?.providers ?? []).filter(p => p.base_url))

const activeProvider = computed(() => {
  if (!providers.value.length) return null
  return providers.value.find(p => p.id === modelChoice.value?.provider) ?? providers.value[0]
})

const activeModel = computed(() => {
  const p = activeProvider.value
  if (!p) return ''
  return p.models?.includes(modelChoice.value?.model) ? modelChoice.value.model : p.model
})

const effectiveEffort = computed(() => effortChoice.value ?? activeProvider.value?.effort ?? '')

const isCanvasEmpty = computed(() => !props.canvas?.nodes?.length && !props.canvas?.zones?.length)

const currentCanvasSig = computed(() => (props.canvas ? canvasSnapshotSignature(props.canvas) : ''))

const currentThread = computed(() => {
  const cid = props.canvas?.id || '_default'
  if (!threadsByCanvas[cid]) {
    // Hydrate from most recent saved conversation for this canvas if available
    const latest = historyEntries.value.find(row => row.canvasId === cid)
    if (latest) {
      threadsByCanvas[cid] = {
        id: latest.id,
        title: latest.title,
        binding: latest.binding || '',
        messages: latest.messages.map(m => ({ ...m, canvas: m.canvas ? cloneCanvasData(m.canvas) : null }))
      }
    } else {
      threadsByCanvas[cid] = { id: '', title: '', binding: '', messages: [] }
    }
  }
  return threadsByCanvas[cid]
})

const currentMessages = computed(() => currentThread.value.messages)

const filteredHistory = computed(() => {
  if (historyScope.value === 'all') return historyEntries.value
  const cid = props.canvas?.id || ''
  return historyEntries.value.filter(row => row.canvasId === cid)
})

const streamingStarted = computed(() => {
  const last = currentMessages.value.at(-1)
  return Boolean(last?.role === 'assistant' && last.streaming && last.content)
})

const selectedElementSummary = computed(() => {
  if (!props.selection || !props.canvas) return null
  if (props.selection.kind === 'node') {
    const n = props.canvas.nodes.find(item => item.id === props.selection.id)
    if (!n) return null
    return {
      label: `${n.name}${n.ip ? ` (${n.ip})` : ''}`,
      promptContext: `【当前画布选中设备：名称="${n.name}", id="${n.id}", 类型="${n.type}", 当前网口数=${n.ports?.length || 0}】`
    }
  }
  if (props.selection.kind === 'zone') {
    const z = props.canvas.zones.find(item => item.id === props.selection.id)
    if (!z) return null
    return {
      label: `区域「${z.title}」`,
      promptContext: `【当前画布选中区域：名称="${z.title}", id="${z.id}"】`
    }
  }
  if (props.selection.kind === 'edge') {
    const e = props.canvas.edges.find(item => item.id === props.selection.id)
    if (!e) return null
    return {
      label: `连线 ${e.label || e.id}`,
      promptContext: `【当前画布选中连线：id="${e.id}", source="${e.source}", target="${e.target}", label="${e.label || ''}"】`
    }
  }
  return null
})

const composerPlaceholder = computed(() => {
  if (!activeProvider.value) return '请先配置 AI 模型接入点…'
  if (selectedElementSummary.value && useSelectionContext.value) {
    return `针对「${selectedElementSummary.value.label}」输入修改指令，例如：改为 6 个 2.5G 网口并连接到交换机…`
  }
  if (isCanvasEmpty.value) {
    return '描述你的家庭或机房网络结构，例如：光猫桥接接主路由，下挂 8口 2.5G 交换机、PVE（含 OpenWrt 与黑群晖 VM）和无线 AP…'
  }
  return '输入补充或编辑需求，例如：增加一台威联通双网口 NAS 接到核心交换机 P5/P6，或重新整理排版…'
})

const quickPrompts = computed(() => {
  if (isCanvasEmpty.value) {
    return [
      {
        label: '根据当前网关反代与 WOL 配置自动生成拓扑',
        prompt: '请结合当前 GateHome 网关配置（反向代理上游、端口转发与 WOL 设备），自动规划并创建一张完整的家庭网络拓扑图，包含合理的区域分组、网口与连线。',
        mode: 'create'
      },
      {
        label: '经典光猫桥接 + 主旁路由 + 2.5G交换机 + PVE双虚拟机 + NAS',
        prompt: '创建一套完整的家庭与 Homelab 网络拓扑：光纤宽带入户接弱电箱光猫（桥接，4口），光猫 LAN1 2.5G 接主路由 WAN；主路由接核心 8口 2.5G 交换机；交换机分别连接客厅 Wi-Fi 7 AP、双网口 NAS，以及一台 PVE 虚拟化宿主机（区域内含 OpenWrt 旁路由虚拟机、GateHome 网关虚拟机），精确配置各设备网口与一对一连线。',
        mode: 'create'
      },
      {
        label: '三室两厅全屋有线 Mesh + 简约家庭组网',
        prompt: '创建一套三室两厅全屋有线回程 Mesh 拓扑：入户宽带 -> 弱电箱光猫 -> 主路由 -> 5口千兆交换机 -> 客厅主 AP、主卧 AP、书房 AP 与书房台式电脑，划分好空间区域并连接对应网口。',
        mode: 'create'
      }
    ]
  }
  return [
    {
      label: '补充 PVE 宿主机及 OpenWrt / Linux 两台虚拟机',
      prompt: '在保留当前所有设备与连线的基础上，新增一个「PVE 虚拟化集群」区域框，里面放一台 PVE 宿主机（带 eno1/eno2/vmbr0 网口）以及两台虚拟机（OpenWrt 旁路由 VM 和 Ubuntu Docker VM，均带虚拟网口），将 PVE 宿主机上联到现有核心交换机或路由器的空闲网口。',
      mode: 'supplement'
    },
    {
      label: '为现有光猫、路由与交换机补全网口与精准接线',
      prompt: '检查当前画布中的光猫、路由器、交换机、宿主机、虚拟机和 NAS，为缺少网口的设备补全合理的物理/虚拟网口（含速率标签），并将现有的整机连线升级为精确的网口到网口连接。',
      mode: 'edit'
    },
    {
      label: '结合网关配置补充缺失的内网服务与 WOL 主机',
      prompt: '对比当前网关的反代上游地址、端口转发目标和 WOL 唤醒主机，把画布里还没有体现出来的内网服务器或终端补充进去，并连接到合适的交换机或路由器上。',
      mode: 'supplement'
    },
    {
      label: '自动分层对齐排版并整理区域分组框',
      prompt: '保持当前画布所有设备、网口与连线关系不变，按照自上而下的清晰网络层次重新计算坐标（20px 网格对齐、留足间距避免任何遮挡重叠），并合理调整或补充区域分组框包裹对应设备。',
      mode: 'edit'
    }
  ]
})

watch(() => props.selection, () => {
  useSelectionContext.value = true
})

function sanitizeStreamingPreview(raw) {
  const s = String(raw || '')
  const fenceIdx = s.indexOf('```json')
  if (fenceIdx >= 0) return s.slice(0, fenceIdx).trim() || '正在生成拓扑结构数据…'
  const canvasKeyIdx = s.search(/\{\s*"(?:text|canvas)"\s*:/)
  if (canvasKeyIdx >= 0) return s.slice(0, canvasKeyIdx).trim() || '正在生成拓扑结构数据…'
  return s
}

function renderMarkdown(raw) {
  return md.render(String(raw || ''))
}

function scrollToBottom() {
  if (timelineRef.value) {
    timelineRef.value.scrollTop = timelineRef.value.scrollHeight
  }
}

async function loadModelSettings() {
  settingsAbort?.abort()
  settingsAbort = new AbortController()
  loadingSettings.value = true
  settingsError.value = ''
  try {
    const res = await adminApi.assistantSettings(settingsAbort.signal)
    settingsData.value = res
  } catch (err) {
    if (err.name !== 'AbortError') {
      settingsError.value = err.message || '加载 AI 模型设置失败'
    }
  } finally {
    loadingSettings.value = false
  }
}

function onModelChange(event) {
  try {
    const [providerId, modelId] = JSON.parse(event.target.value)
    const targetProvider = providers.value.find(p => p.id === providerId)
    if (!targetProvider) return
    if (activeProvider.value?.id !== providerId) {
      effortChoice.value = null
    }
    modelChoice.value = { provider: providerId, model: modelId }
  } catch {
    // Ignore malformed option payload
  }
}

function formatHistoryTime(ts) {
  try {
    return dateFormat.format(ts)
  } catch {
    return ''
  }
}

function toggleHistory() {
  showHistory.value = !showHistory.value
  if (showHistory.value) {
    historyEntries.value = readTopologyAIHistory()
    const cid = props.canvas?.id || ''
    const hasForCanvas = historyEntries.value.some(row => row.canvasId === cid)
    historyScope.value = hasForCanvas || !historyEntries.value.length ? 'canvas' : 'all'
  }
}

function saveActiveThreadToHistory() {
  const cid = props.canvas?.id || '_default'
  const thread = threadsByCanvas[cid]
  if (!thread || !thread.messages.length) return
  if (!thread.id) {
    thread.id = createTopologyId('conv')
  }
  const firstUser = thread.messages.find(m => m.role === 'user')
  if (!thread.title && firstUser) {
    thread.title = (firstUser.displayContent || firstUser.content || '拓扑编排对话').replace(/\s+/g, ' ').slice(0, 48)
  }
  historyEntries.value = upsertTopologyAIConversation(historyEntries.value, {
    id: thread.id,
    canvasId: cid,
    canvasName: props.canvas?.name || '',
    title: thread.title || '拓扑编排对话',
    provider: activeProvider.value?.id || '',
    binding: thread.binding || activeProvider.value?.binding || '',
    model: activeModel.value || '',
    updated: Date.now(),
    messages: thread.messages
  })
}

function startNewConversation() {
  if (sending.value) return
  const cid = props.canvas?.id || '_default'
  threadsByCanvas[cid] = { id: '', title: '', binding: '', messages: [] }
  draft.value = ''
  errorMsg.value = ''
  showHistory.value = false
  nextTick(() => promptInputRef.value?.focus())
}

function restoreConversation(row) {
  if (sending.value || !row) return
  const cid = props.canvas?.id || '_default'
  threadsByCanvas[cid] = {
    id: row.id,
    title: row.title,
    binding: row.binding || '',
    messages: row.messages.map(m => ({ ...m, canvas: m.canvas ? cloneCanvasData(m.canvas) : null }))
  }
  if (row.provider && row.model) {
    const matchedProvider = providers.value.find(p => p.id === row.provider)
    if (matchedProvider && matchedProvider.models?.includes(row.model)) {
      modelChoice.value = { provider: row.provider, model: row.model }
    }
  }
  errorMsg.value = ''
  showHistory.value = false
  nextTick(scrollToBottom)
}

function deleteConversation(row) {
  if (sending.value || !row) return
  historyEntries.value = removeTopologyAIConversation(historyEntries.value, row.id)
  for (const [cid, thread] of Object.entries(threadsByCanvas)) {
    if (thread?.id === row.id) {
      threadsByCanvas[cid] = { id: '', title: '', binding: '', messages: [] }
    }
  }
}

function clearAllHistory() {
  if (sending.value || !historyEntries.value.length) return
  if (!window.confirm('确定清空全部拓扑 AI 聊天记录吗？')) return
  historyEntries.value = clearTopologyAIHistory()
  for (const cid of Object.keys(threadsByCanvas)) {
    threadsByCanvas[cid] = { id: '', title: '', binding: '', messages: [] }
  }
  errorMsg.value = ''
}

function stopGeneration() {
  turnAbort?.abort()
}

function reapplySnapshot(msg) {
  if (!msg?.canvas || sending.value) return
  emit('apply-canvas', {
    canvas: cloneCanvasData(msg.canvas),
    summary: msg.summary || null,
    fit: false
  })
}

function onTextareaEnter(event) {
  if (!event.isComposing && !event.shiftKey) {
    event.preventDefault()
    submitPrompt()
  }
}

async function submitPrompt(customText = null, overrideMode = null) {
  const rawText = (customText !== null ? customText : draft.value).trim()
  const provider = activeProvider.value
  if (!rawText || sending.value || !provider || !props.canvas) return

  if (overrideMode) {
    mode.value = overrideMode
  }

  const thread = currentThread.value
  if (!thread.id) {
    thread.id = createTopologyId('conv')
    thread.title = rawText.replace(/\s+/g, ' ').slice(0, 48)
  }
  // Ensure binding matches selected provider; if provider changed, start fresh backend context window
  const bindingChanged = Boolean(thread.binding && thread.binding !== provider.binding)
  thread.binding = provider.binding

  const selInfo = selectedElementSummary.value && useSelectionContext.value && customText === null
    ? selectedElementSummary.value
    : null
  const wireContent = selInfo ? `${selInfo.promptContext}\n${rawText}` : rawText

  const priorTurns = bindingChanged
    ? []
    : thread.messages
        .filter(m => !m.streaming && m.content?.trim())
        .slice(-10)
        .map(m => ({
          role: m.role,
          content: String(m.content).slice(0, 6000)
        }))

  const apiMessages = [...priorTurns, { role: 'user', content: wireContent }]
  const wasEmptyBeforeSend = isCanvasEmpty.value
  const requestedMode = mode.value

  if (customText === null) {
    draft.value = ''
  }
  errorMsg.value = ''

  const userMsg = {
    id: createTopologyId('msg'),
    role: 'user',
    content: wireContent,
    displayContent: rawText,
    selectionTag: selInfo ? `针对：${selInfo.label}` : ''
  }
  const assistantMsg = reactive({
    id: createTopologyId('msg'),
    role: 'assistant',
    content: '',
    model: activeModel.value,
    streaming: true,
    hint: '',
    canvas: null,
    canvasSig: '',
    summary: null
  })

  thread.messages.push(userMsg, assistantMsg)
  if (thread.messages.length > 36) {
    thread.messages.splice(0, thread.messages.length - 36)
  }
  await nextTick()
  scrollToBottom()

  const controller = new AbortController()
  turnAbort = controller
  sending.value = true
  let completed = false

  try {
    const cleanCanvas = sanitizeCanvasForSave(props.canvas, 0)
    await adminApi.topologyAIStream(
      {
        messages: apiMessages,
        mode: requestedMode,
        canvas: cleanCanvas,
        include_gateway_context: includeGatewayContext.value,
        provider: provider.id,
        binding: provider.binding,
        model: activeModel.value,
        effort: effectiveEffort.value,
        stream: true
      },
      {
        signal: controller.signal,
        onEvent(eventName, payload) {
          if (controller.signal.aborted) return
          if (eventName === 'delta' && payload?.text) {
            assistantMsg.content += payload.text
            nextTick(scrollToBottom)
          } else if (eventName === 'done' && payload) {
            completed = true
            if (payload.text) assistantMsg.content = payload.text
            if (payload.hint) assistantMsg.hint = payload.hint
            assistantMsg.streaming = false
            if (payload.canvas) {
              const cloned = cloneCanvasData(payload.canvas)
              assistantMsg.canvas = cloned
              assistantMsg.canvasSig = canvasSnapshotSignature(cloned)
              assistantMsg.summary = payload.summary || null
              emit('apply-canvas', {
                canvas: cloned,
                summary: payload.summary || null,
                fit: wasEmptyBeforeSend || requestedMode === 'create' || Boolean(payload.summary?.added_nodes)
              })
            }
            saveActiveThreadToHistory()
            nextTick(scrollToBottom)
          }
        }
      }
    )

    if (!controller.signal.aborted && !completed) {
      assistantMsg.streaming = false
      if (!assistantMsg.content.trim()) {
        throw new Error('模型未返回有效内容，请稍后重试')
      }
      saveActiveThreadToHistory()
    }
  } catch (err) {
    assistantMsg.streaming = false
    const hasPartial = assistantMsg.content.trim().length > 0
    if (hasPartial) {
      saveActiveThreadToHistory()
    } else {
      const idx = thread.messages.indexOf(assistantMsg)
      if (idx > 0 && thread.messages[idx - 1] === userMsg) {
        thread.messages.splice(idx - 1, 2)
      } else if (idx >= 0) {
        thread.messages.splice(idx, 1)
      }
      if (!thread.messages.length) {
        thread.id = ''
        thread.title = ''
      }
      if (!draft.value && customText === null) {
        draft.value = rawText
      }
    }
    if (err.name !== 'AbortError') {
      errorMsg.value = err.message || 'AI 拓扑生成失败'
      if (err.status === 409) {
        thread.binding = ''
        loadModelSettings()
      }
    }
  } finally {
    if (turnAbort === controller) {
      turnAbort = null
      sending.value = false
    }
  }
}

onMounted(() => {
  historyEntries.value = readTopologyAIHistory()
  loadModelSettings()
  nextTick(() => {
    scrollToBottom()
    promptInputRef.value?.focus()
  })
})

onBeforeUnmount(() => {
  settingsAbort?.abort()
  turnAbort?.abort()
})
</script>

<style scoped>
.topo-ai-panel {
  width: 356px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  background: var(--card-bg);
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  border-left: 1px solid var(--line);
  min-height: 0;
  z-index: 22;
}

.topo-ai-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 13px 16px 11px;
  border-bottom: 1px solid var(--line);
}

.topo-ai-title-wrap {
  min-width: 0;
}

.topo-ai-kicker {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 10.5px;
  font-weight: 650;
  letter-spacing: 0.4px;
  color: var(--brand-light);
}

.topo-ai-title-wrap h2 {
  margin: 2px 0 0;
  font-size: 15px;
  font-weight: 700;
  color: var(--ink);
}

.topo-ai-head-actions {
  display: flex;
  align-items: center;
  gap: 4px;
}

.topo-icon-btn {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: var(--transition-smooth);
}

.topo-icon-btn:hover:not(:disabled) {
  background: var(--strip-bg);
  border-color: var(--line);
  color: var(--ink);
}

.topo-icon-btn:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.topo-history-toggle {
  position: relative;
  width: auto;
  min-width: 28px;
  padding: 0 6px;
  gap: 4px;
}

.topo-history-toggle.active {
  background: rgba(99, 102, 241, 0.16);
  border-color: rgba(99, 102, 241, 0.4);
  color: var(--brand-light);
}

.topo-history-badge {
  font-size: 10px;
  font-weight: 700;
  line-height: 1;
  padding: 2px 5px;
  border-radius: 999px;
  background: rgba(99, 102, 241, 0.18);
  color: var(--brand-light);
}

/* Collapsible History Drawer */
.topo-ai-history {
  flex: 0 1 auto;
  max-height: min(38dvh, 290px);
  display: flex;
  flex-direction: column;
  border-bottom: 1px solid var(--line);
  background: var(--sidebar-bg);
}

.topo-ai-history-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--line);
}

.topo-ai-history-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ink);
}

.topo-ai-history-title span {
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--strip-bg);
  color: var(--muted);
}

.topo-ai-history-controls {
  display: flex;
  align-items: center;
  gap: 8px;
}

.topo-ai-history-tabs {
  display: inline-flex;
  padding: 2px;
  border-radius: 6px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-ai-history-tab {
  padding: 2px 7px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--muted);
  font-size: 11px;
  font-weight: 550;
  cursor: pointer;
}

.topo-ai-history-tab.active {
  background: rgba(99, 102, 241, 0.18);
  color: var(--ink);
  font-weight: 650;
}

.topo-ai-history-clear {
  border: none;
  background: transparent;
  color: var(--bad);
  font-size: 11px;
  font-weight: 600;
  padding: 2px 4px;
  cursor: pointer;
}

.topo-ai-history-clear:hover:not(:disabled) {
  text-decoration: underline;
}

.topo-ai-history-empty {
  padding: 14px 12px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  font-size: 12px;
  color: var(--muted);
}

.topo-ai-history-link {
  border: none;
  background: transparent;
  padding: 0;
  color: var(--brand-light);
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
}

.topo-ai-history-link:hover {
  text-decoration: underline;
}

.topo-ai-history-list {
  overflow-y: auto;
  padding: 6px 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.topo-ai-history-row {
  display: flex;
  align-items: center;
  gap: 4px;
  border-radius: 8px;
  border: 1px solid transparent;
  transition: var(--transition-smooth);
}

.topo-ai-history-row:hover {
  background: var(--strip-bg);
  border-color: var(--line);
}

.topo-ai-history-row.active {
  background: rgba(99, 102, 241, 0.12);
  border-color: rgba(99, 102, 241, 0.34);
}

.topo-ai-history-open {
  flex: 1;
  min-width: 0;
  text-align: left;
  border: none;
  background: transparent;
  padding: 7px 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--ink);
  cursor: pointer;
}

.topo-ai-history-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.topo-ai-history-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.topo-ai-history-row-top small {
  font-size: 10.5px;
  color: var(--muted);
  white-space: nowrap;
  flex-shrink: 0;
}

.topo-ai-history-row-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 10.5px;
  color: var(--muted);
  min-width: 0;
}

.topo-ai-history-canvas {
  padding: 1px 6px;
  border-radius: 4px;
  background: var(--card-bg);
  border: 1px solid var(--line);
  color: var(--ink-secondary);
  max-width: 110px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topo-ai-history-model {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topo-history-del {
  flex-shrink: 0;
  margin-right: 4px;
}

.topo-history-del:hover:not(:disabled) {
  color: var(--bad);
  border-color: rgba(244, 63, 94, 0.35);
  background: rgba(244, 63, 94, 0.1);
}

/* Provider status strip */
.topo-ai-provider-bar {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 7px 16px;
  font-size: 11.5px;
  color: var(--muted);
  background: var(--strip-bg);
  border-bottom: 1px solid var(--line);
}

.topo-ai-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--muted);
  flex-shrink: 0;
}

.topo-ai-dot.ok {
  background: var(--ok);
  box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.16);
}

.topo-ai-provider-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--ink-secondary);
  font-weight: 500;
}

.topo-ai-settings-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--brand-light);
  font-weight: 500;
  white-space: nowrap;
  text-decoration: none;
}

.topo-ai-settings-link:hover {
  text-decoration: underline;
}

/* Mode & Context Controls */
.topo-ai-controls {
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.topo-ai-modes {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-ai-mode-btn {
  padding: 5px 4px;
  border-radius: 6px;
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 550;
  white-space: nowrap;
  transition: var(--transition-smooth);
}

.topo-ai-mode-btn:hover:not(:disabled) {
  color: var(--ink);
}

.topo-ai-mode-btn.active {
  background: rgba(99, 102, 241, 0.18);
  color: var(--ink);
  font-weight: 650;
  box-shadow: inset 0 0 0 1px rgba(99, 102, 241, 0.38);
}

.topo-ai-ctx-toggle {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 11.5px;
  color: var(--ink-secondary);
  cursor: pointer;
  user-select: none;
}

.topo-ai-ctx-toggle input[type='checkbox'] {
  width: 14px !important;
  height: 14px;
  margin: 0;
  accent-color: var(--brand);
  flex-shrink: 0;
}

/* Timeline */
.topo-ai-timeline {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.topo-ai-unconfigured {
  margin: auto 0;
  padding: 18px 14px;
  border-radius: 12px;
  border: 1px dashed var(--line);
  background: var(--strip-bg);
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.topo-ai-empty-badge {
  width: 42px;
  height: 42px;
  border-radius: 12px;
  background: rgba(99, 102, 241, 0.15);
  border: 1px solid rgba(99, 102, 241, 0.35);
  color: var(--brand-light);
  display: flex;
  align-items: center;
  justify-content: center;
}

.topo-ai-unconfigured h3 {
  margin: 0;
  font-size: 14px;
  color: var(--ink);
}

.topo-ai-unconfigured p {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: var(--muted);
}

.topo-ai-welcome {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.topo-ai-welcome-card {
  padding: 12px 13px;
  border-radius: 11px;
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.13), rgba(6, 182, 212, 0.08));
  border: 1px solid rgba(99, 102, 241, 0.28);
}

.topo-ai-welcome-title {
  margin: 0 0 5px;
  font-size: 13px;
  font-weight: 650;
  color: var(--ink);
}

.topo-ai-welcome-desc {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.55;
  color: var(--ink-secondary);
}

.topo-ai-welcome-desc kbd {
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 10.5px;
  background: var(--card-bg);
  border: 1px solid var(--line);
  color: var(--ink);
}

.topo-ai-prompts-group {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.topo-ai-prompts-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--muted);
}

.topo-ai-prompt-chip {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: 100%;
  text-align: left;
  padding: 9px 11px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  font-size: 12px;
  line-height: 1.45;
  transition: var(--transition-smooth);
}

.topo-ai-prompt-chip:hover:not(:disabled) {
  border-color: rgba(99, 102, 241, 0.45);
  background: rgba(99, 102, 241, 0.1);
}

.topo-ai-chip-icon {
  color: var(--brand-light);
  flex-shrink: 0;
  margin-top: 2px;
}

/* Messages */
.topo-ai-msg {
  display: flex;
  flex-direction: column;
  gap: 7px;
  overflow-wrap: anywhere;
}

.topo-ai-msg.user {
  align-self: flex-end;
  max-width: 90%;
  padding: 9px 12px;
  border-radius: 12px 12px 3px 12px;
  background: color-mix(in srgb, var(--brand) 20%, var(--card-bg));
  border: 1px solid color-mix(in srgb, var(--brand) 42%, var(--line));
}

.topo-ai-msg-target {
  font-size: 10.5px;
  font-weight: 600;
  color: var(--brand-light);
}

.topo-ai-user-text {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--ink);
  white-space: pre-wrap;
}

.topo-ai-msg.assistant {
  padding: 11px 13px;
  border-radius: 4px 12px 12px 12px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-ai-byline {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  font-weight: 650;
  color: var(--brand-light);
}

.topo-ai-byline small {
  margin-left: auto;
  font-size: 10.5px;
  font-weight: 400;
  color: var(--muted);
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topo-ai-markdown {
  font-size: 12.5px;
  line-height: 1.6;
  color: var(--ink);
}

.topo-ai-markdown :deep(> :first-child) {
  margin-top: 0;
}

.topo-ai-markdown :deep(> :last-child) {
  margin-bottom: 0;
}

.topo-ai-markdown :deep(ul),
.topo-ai-markdown :deep(ol) {
  padding-left: 18px;
  margin: 6px 0;
}

.topo-ai-markdown :deep(code) {
  font-family: var(--mono);
  font-size: 11.5px;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--card-bg);
  border: 1px solid var(--line);
}

.topo-ai-msg.streaming .topo-ai-markdown::after {
  content: '';
  display: inline-block;
  width: 2px;
  height: 1em;
  margin-left: 3px;
  vertical-align: -0.15em;
  background: var(--brand-light);
  animation: topo-ai-caret 0.8s steps(1) infinite;
}

@keyframes topo-ai-caret {
  50% { opacity: 0; }
}

.topo-ai-hint-box {
  margin: 4px 0 0;
  padding: 7px 9px;
  border-radius: 7px;
  font-size: 11.5px;
  background: rgba(245, 158, 11, 0.12);
  border: 1px solid rgba(245, 158, 11, 0.32);
  color: var(--ink);
}

/* Result summary card */
.topo-ai-result-card {
  margin-top: 4px;
  padding: 10px 11px;
  border-radius: 10px;
  background: var(--card-bg);
  border: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.topo-ai-result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.topo-ai-result-title {
  font-size: 12px;
  font-weight: 650;
  color: var(--ink);
}

.topo-ai-status-pill {
  font-size: 10.5px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: 999px;
}

.topo-ai-status-pill.is-active {
  background: rgba(16, 185, 129, 0.16);
  color: #10b981;
  border: 1px solid rgba(16, 185, 129, 0.35);
}

:global(.theme-light) .topo-ai-status-pill.is-active {
  color: #047857;
}

.topo-ai-status-pill.is-history {
  background: var(--strip-bg);
  color: var(--muted);
  border: 1px solid var(--line);
}

.topo-ai-diff-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  font-size: 11px;
}

.topo-ai-diff-tags span {
  padding: 2px 6px;
  border-radius: 5px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-ai-diff-tags .diff-add {
  color: #10b981;
  border-color: rgba(16, 185, 129, 0.32);
}

:global(.theme-light) .topo-ai-diff-tags .diff-add {
  color: #047857;
}

.topo-ai-diff-tags .diff-mod {
  color: var(--brand-light);
  border-color: rgba(99, 102, 241, 0.32);
}

.topo-ai-diff-tags .diff-del {
  color: #f43f5e;
  border-color: rgba(244, 63, 94, 0.32);
}

.topo-ai-diff-tags .diff-total {
  color: var(--muted);
}

.topo-ai-result-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.topo-ai-waiting {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  font-size: 12px;
  color: var(--muted);
}

.topo-ai-error-banner,
.topo-ai-error-text {
  margin: 0;
  padding: 8px 10px;
  border-radius: 8px;
  font-size: 12px;
  color: var(--bad);
  background: rgba(244, 63, 94, 0.1);
  border: 1px solid rgba(244, 63, 94, 0.28);
}

/* Composer Footer */
.topo-ai-footer {
  padding: 10px 12px max(12px, env(safe-area-inset-bottom));
  border-top: 1px solid var(--line);
  background: var(--sidebar-bg);
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.topo-ai-sel-chip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 5px 9px;
  border-radius: 7px;
  background: rgba(99, 102, 241, 0.13);
  border: 1px solid rgba(99, 102, 241, 0.32);
  font-size: 11.5px;
  color: var(--ink-secondary);
}

.topo-ai-sel-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.topo-ai-sel-text strong {
  color: var(--ink);
}

.topo-ai-sel-close {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  border: none;
  background: transparent;
  color: var(--muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.topo-ai-sel-close:hover {
  color: var(--ink);
  background: rgba(148, 163, 184, 0.16);
}

.topo-ai-composer {
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.topo-ai-composer:focus-within {
  border-color: var(--brand);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.14);
}

.topo-ai-composer textarea {
  width: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--ink);
  font: inherit;
  font-size: 12.5px;
  line-height: 1.5;
  resize: vertical;
  min-height: 54px;
  max-height: 140px;
  padding: 2px;
}

.topo-ai-composer-bar {
  display: flex;
  align-items: center;
  gap: 6px;
}

.topo-ai-select {
  height: 30px;
  padding: 0 6px;
  border-radius: 7px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font: inherit;
  font-size: 11.5px;
}

.topo-ai-model-select {
  flex: 1;
  min-width: 0;
  width: auto !important;
  text-overflow: ellipsis;
}

.topo-ai-effort-select {
  flex: none;
  width: auto !important;
  max-width: 96px;
}

.topo-ai-send-btn {
  margin-left: auto;
  flex-shrink: 0;
}

.spin {
  animation: topo-ai-spin 1s linear infinite;
}

@keyframes topo-ai-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .spin,
  .topo-ai-msg.streaming .topo-ai-markdown::after {
    animation: none;
  }
}

@media (max-width: 1320px) {
  .topo-ai-panel {
    width: 326px;
  }
}

@media (max-width: 1180px) {
  .topo-ai-panel {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    width: min(352px, 90vw);
    box-shadow: -12px 0 32px rgba(0, 0, 0, 0.35);
    z-index: 36;
  }
}

@media (max-width: 1023px) {
  .topo-ai-panel {
    position: fixed;
    inset: auto 0 0 0;
    width: 100%;
    max-height: 58dvh;
    border-left: none;
    border-top: 1px solid var(--line);
    border-radius: 16px 16px 0 0;
    box-shadow: 0 -12px 32px rgba(0, 0, 0, 0.38);
    z-index: 42;
  }
}
</style>
