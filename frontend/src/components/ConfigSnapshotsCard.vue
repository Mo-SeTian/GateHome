<template>
  <SpotlightCard class="report-panel snapshots-panel">
    <div class="report-heading">
      <div>
        <h2>配置历史快照与一键回滚</h2>
        <p class="report-note">每次保存或回滚配置前自动留存轻量快照（最多 20 份），可对比差异并快速回退而不覆盖密码凭据</p>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading || rollingBack" @click="load">
        {{ loading ? '读取中…' : '刷新快照' }}
      </button>
    </div>

    <p v-if="error" class="report-error" role="alert">{{ error }}</p>

    <ReportTableScroll v-if="snapshots.length" label="配置历史快照列表">
      <table class="report-table">
        <thead>
          <tr>
            <th>时间</th>
            <th>修订版本</th>
            <th>来源 / 原因</th>
            <th>包含规模</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="snap in snapshots" :key="snap.id">
            <td class="nowrap-cell">{{ reportDate(snap.created_at) }}</td>
            <td class="mono nowrap-cell">#{{ snap.revision }}</td>
            <td>{{ snap.reason || '配置变更前快照' }}</td>
            <td class="muted-cell">{{ snap.summary }}</td>
            <td>
              <div class="report-actions">
                <button type="button" class="btn btn-secondary btn-sm" :disabled="loadingDiff || rollingBack" @click="openDiff(snap)">
                  对比差异
                </button>
                <button type="button" class="btn btn-secondary btn-sm" :disabled="rollingBack" @click="confirmRollback(snap)">
                  一键回滚
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </ReportTableScroll>
    <p v-else class="report-empty">{{ loading ? '正在读取配置快照…' : '暂无历史快照，修改并保存任意核心配置后会自动生成' }}</p>

    <dialog ref="diffDialog" class="modal-dialog diff-dialog" aria-labelledby="snapshot-diff-title">
      <div class="modal-header">
        <div>
          <h2 id="snapshot-diff-title" class="modal-title">
            快照差异对比（修订 #{{ activeDiff?.snapshot?.revision }} vs 当前）
          </h2>
          <p v-if="activeDiff?.snapshot?.created_at" class="form-note">
            快照时间：{{ reportDate(activeDiff.snapshot.created_at) }} · {{ activeDiff.snapshot.reason }}
          </p>
        </div>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="diffDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <p v-if="loadingDiff" role="status">正在计算配置差异…</p>
        <p v-else-if="diffError" class="report-error" role="alert">{{ diffError }}</p>
        <template v-else-if="activeDiff">
          <p v-if="activeDiff.identical" class="report-note">此快照与当前生效配置完全一致。</p>
          <template v-else>
            <ul v-if="activeDiff.changes?.length" class="diff-summary-list">
              <li v-for="(item, idx) in activeDiff.changes" :key="idx">
                <strong>{{ item.section }}</strong>：{{ item.summary }}
              </li>
            </ul>
            <pre v-if="activeDiff.lines?.length" class="diff-code" aria-label="JSON 配置差异"><code><span
              v-for="(line, idx) in activeDiff.lines"
              :key="idx"
              class="diff-line"
              :class="`is-${line.kind}`"
            >{{ line.text }}
</span></code></pre>
          </template>
        </template>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" @click="diffDialog?.close()">关闭</button>
        <button
          v-if="activeDiff && !activeDiff.identical"
          type="button"
          class="btn btn-primary"
          :disabled="rollingBack"
          @click="confirmRollback(activeDiff.snapshot, true)"
        >
          {{ rollingBack ? '回滚中…' : '回滚到此快照' }}
        </button>
      </footer>
    </dialog>
  </SpotlightCard>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { X } from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import ReportTableScroll from '@/components/ReportTableScroll.vue'
import { adminApi } from '@/api/admin'
import { reportDate } from '@/api/reports'
import { useToast } from '@/composables/useToast'

const emit = defineEmits(['rolled-back'])
const toast = useToast()
const controller = new AbortController()

const snapshots = ref([])
const loading = ref(false)
const error = ref('')

const diffDialog = ref(null)
const activeDiff = ref(null)
const loadingDiff = ref(false)
const diffError = ref('')
const rollingBack = ref(false)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await adminApi.configSnapshots(controller.signal)
    snapshots.value = Array.isArray(data) ? data : []
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) {
      error.value = err.message || '配置快照加载失败'
    }
  } finally {
    loading.value = false
  }
}

async function openDiff(snap) {
  activeDiff.value = { snapshot: snap, changes: [], lines: [], identical: false }
  diffError.value = ''
  loadingDiff.value = true
  await nextTick()
  diffDialog.value?.showModal()
  try {
    activeDiff.value = await adminApi.configSnapshotDiff(snap.id, controller.signal)
  } catch (err) {
    diffError.value = err.message || '读取差异失败'
  } finally {
    loadingDiff.value = false
  }
}

async function confirmRollback(snap, fromDialog = false) {
  if (!snap || rollingBack.value) return
  if (!confirm(`确认将核心配置回滚至修订 #${snap.revision}（${reportDate(snap.created_at)}）？当前配置会自动留存一份快照，且已有密码凭据不会被清空。`)) {
    return
  }
  rollingBack.value = true
  error.value = ''
  try {
    const res = await adminApi.rollbackConfigSnapshot(snap.id)
    if (fromDialog) diffDialog.value?.close()
    toast.success(`已回滚至修订 #${snap.revision}`)
    if (res?.missing_route_passwords?.length) {
      toast.warn(`以下恢复的路由因原访问密码已随删除清理，已暂关闭账号保护，请重设密码并重新开启：${res.missing_route_passwords.join('、')}`)
    }
    await load()
    emit('rolled-back')
  } catch (err) {
    error.value = err.message || '配置回滚失败'
    toast.error(error.value)
  } finally {
    rollingBack.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => controller.abort())
</script>

<style scoped>
.snapshots-panel { margin-top: 20px; }
.nowrap-cell { white-space: nowrap; }
.muted-cell { color: var(--muted); font-size: 12px; }
.mono { font-family: var(--mono); }
.diff-dialog { width: min(760px, 94vw); }
.diff-summary-list {
  display: grid;
  gap: 6px;
  margin: 0 0 12px;
  padding: 10px 14px 10px 28px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  font-size: 13px;
}
.diff-code {
  margin: 0;
  padding: 12px;
  max-height: 360px;
  overflow: auto;
  border-radius: var(--radius-sm);
  background: rgba(15, 23, 42, 0.86);
  color: #e2e8f0;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.5;
}
.theme-light .diff-code {
  background: #0f172a;
}
.diff-line { display: block; white-space: pre-wrap; word-break: break-word; }
.diff-line.is-add { color: #86efac; background: rgba(34, 197, 94, 0.14); }
.diff-line.is-remove { color: #fca5a5; background: rgba(239, 68, 68, 0.14); }
.diff-line.is-context { color: #94a3b8; }
</style>
