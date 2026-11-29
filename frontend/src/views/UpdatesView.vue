<template>
  <div class="report-page" :class="{ 'animate-fade-in': !embedded }">
    <header v-if="!embedded" class="report-heading">
      <h1>版本更新与回滚</h1>
      <button class="btn btn-secondary" :disabled="!!busy || loading" @click="reload">刷新维护状态</button>
    </header>
    <p v-if="error" class="report-error" role="alert">{{ error }}</p>
    <p v-if="maintenance && !maintenance.can_apply" class="report-warning">
      当前启动器支持检查更新包，执行更新需要支持维护的 Linux 或 Docker 启动方式。
    </p>
    <div class="updates-grid">
      <SpotlightCard class="report-panel"
        ><div class="panel-head-row">
          <h2>在线更新</h2>
          <button
            v-if="embedded"
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="!!busy || loading"
            @click="reload"
          >
            刷新维护状态
          </button>
        </div>
        <p class="version-label">
          当前版本 <strong>{{ gatewayVersion }}</strong> · {{ maintenance?.platform || '读取中…' }}
        </p>
        <label
          >发布渠道<select
            v-model="channel"
            name="channel"
            class="form-select"
            :disabled="!!busy || active"
            @change="selectChannel"
          >
            <option value="stable">正式稳定版</option>
            <option value="beta">Beta 公测版</option>
          </select></label
        >
        <p v-if="autoSwitchedToStable && release?.version" class="report-note switch-notice" role="status">
          检测到更高的正式稳定版 v{{ release.version }}，已自动切换为正式稳定版渠道。
        </p>
        <p v-if="release" class="report-note" data-release>
          <template v-if="release.version">
            最新发行：v{{ release.version }} · {{ formatBytes(release.size) }}<br />发布于
            {{ reportDate(release.published_at) }}<br />{{
              release.update_available ? '有可用更新' : '当前版本无需更新'
            }}
            · 检查于 {{ reportDate(release.checked_at) }}
          </template>
          <template v-else>该渠道暂无有效发行版本</template>
        </p>
        <p v-else class="report-note">尚未检查当前渠道的发行版本。</p>
        <div class="report-actions">
          <button class="btn btn-secondary" :disabled="!!busy || active" @click="checkUpdate">
            {{ busy === 'check' ? '检查中…' : '检查更新' }}</button
          ><button
            class="btn btn-primary"
            :disabled="
              !!busy ||
              active ||
              isReadyToRestart ||
              !release?.update_available ||
              !maintenance?.can_apply ||
              !capacity?.can_proceed ||
              gatewayStatus?.maintenance_busy
            "
            @click="updateOnline"
          >
            {{
              isReadyToRestart && job?.version === release?.version
                ? '已下载就绪，待重启'
                : gatewayStatus?.update_history_available
                  ? '备份并在线更新'
                  : '在线更新'
            }}</button
          ><button
            v-if="release?.version"
            type="button"
            class="btn btn-secondary"
            @click="openChangelog"
          >
            查看更新日志</button
          ><a
            v-if="releaseURL"
            class="btn btn-secondary"
            :href="releaseURL"
            target="_blank"
            rel="noopener noreferrer"
            >发行说明</a
          >
        </div>
        <p class="report-note">
          确认后将下载并校验安装包；就绪后需手动点击「立即重启」才会安装并重启服务。新程序启动检查失败时由启动器回滚。
        </p>
        <div v-if="isReadyToRestart" class="ready-restart-banner" role="status" aria-live="polite">
          <div class="ready-restart-copy">
            <strong>v{{ job.version }} 更新包已安装就绪，等待重启生效</strong>
            <p class="report-note">
              安装包已完成 SHA-256 校验与启动预检，当前服务仍在正常运行。点击右侧按钮后将立即重启并切换至新版本。
            </p>
          </div>
          <button
            type="button"
            class="btn btn-primary ready-restart-btn"
            :disabled="
              !!busy ||
              active ||
              !maintenance?.can_apply ||
              !capacity?.can_proceed ||
              gatewayStatus?.maintenance_busy
            "
            @click="applyOnlineUpdate"
          >
            {{ busy === 'apply-online' ? '正在安排重启…' : '立即重启' }}
          </button>
        </div>
        <div v-else-if="job?.phase" class="online-job" role="status" aria-live="polite">
          <strong
            >{{ maintenancePhase(job.phase) }} · {{ job.channel === 'beta' ? 'Beta' : '正式版' }} v{{
              job.version
            }}</strong
          >
          <p v-if="job.total" class="report-note">
            {{ formatBytes(job.downloaded) }} / {{ formatBytes(job.total) }}
          </p>
          <progress v-if="job.total" :value="job.downloaded" :max="job.total" aria-label="更新包下载进度" />
          <p v-if="job.error" class="report-error">{{ job.error }}</p>
          <p v-if="job.retry_at" class="report-note">可在 {{ reportDate(job.retry_at) }} 后重试</p>
        </div>
        <p v-if="pollError" class="report-error" role="alert">更新进度读取失败，正在重试：{{ pollError }}</p>
      </SpotlightCard>
      <BackupCapacity
        :capacity="capacity"
        :error="capacityError"
        :loading="capacityLoading"
        @refresh="readCapacity"
      />
      <SpotlightCard class="report-panel"
        ><h2>上传更新包</h2>
        <form @submit.prevent="inspect">
          <fieldset :disabled="!!busy || active">
            <label
              >项目更新 ZIP<input
                name="update_file"
                type="file"
                accept=".zip,application/zip"
                required
                @change="selectFile"
            /></label>
            <div v-if="file" class="selected-file-pill">
              <span>已选择更新包：{{ file.name }}</span>
            </div>
            <p class="report-note">
              只接受项目格式、当前平台且版本更高的可信更新包。先预检，再确认应用；预检不会替换正在运行的程序。
            </p>
            <button class="btn btn-secondary" type="submit" :disabled="!maintenance">
              {{ busy === 'inspect' ? '正在校验…' : '检查更新包' }}
            </button>
          </fieldset>
        </form>
        <MaintenancePreview
          v-if="preview"
          :preview="preview"
          kind="update"
          :disabled="!!busy || active || !capacity?.can_proceed || gatewayStatus?.maintenance_busy"
          :busy="busy === 'apply'"
          @apply="apply"
      /></SpotlightCard>
      <SpotlightCard class="report-panel"
        ><h2>GitHub API Token（可选）</h2>
        <p class="report-note">
          {{
            configSnapshot?.github_token_configured ? '已配置，可点击小眼睛查看。' : '尚未配置。'
          }}
          用于读取公开发行版本，提高 API 访问额度。
        </p>
        <form @submit.prevent="saveToken">
          <fieldset :disabled="!!busy || active || isSavingConfig">
            <SecretInput id="github-token" v-model="githubToken" name="github_token" label="GitHub API Token"
              kind="github" :configured="!!configSnapshot?.github_token_configured"
              :placeholder="configSnapshot?.github_token_configured ? '已保存，点击小眼睛查看' : '填写 GitHub Token'" />
            <button
              class="btn btn-secondary"
              type="submit"
              :disabled="!configSnapshot || githubToken === undefined"
            >
              保存 GitHub Token
            </button>
          </fieldset>
        </form></SpotlightCard
      >
    </div>
    <SpotlightCard class="report-panel"
      ><div class="report-heading history-header">
        <h2>更新前备份与历史回滚</h2>
        <button class="btn btn-secondary btn-sm" :disabled="historyLoading" @click="readHistory">
          刷新历史
        </button>
      </div>
      <p class="report-note">
        保留最近 {{ history?.retention ?? '—' }} 份更新前程序与数据快照。回滚会恢复备份时的程序、配置及账号。
      </p>
      <p v-if="historyError" class="report-error" role="alert">
        {{ historyError }}{{ history?.backups.length ? '，仍显示上次历史' : '' }}
      </p>
      <p
        v-if="history?.last_result"
        :class="history.last_result.ok ? 'report-note' : 'report-warning'"
        data-update-result
      >
        {{ reportDate(history.last_result.at) }} · {{ history.last_result.message }}
      </p>
      <ReportTableScroll v-if="history?.backups.length" label="升级备份">
        <table class="report-table">
          <thead>
            <tr>
              <th>备份版本</th>
              <th>目标版本</th>
              <th>时间</th>
              <th>大小</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="backup in history.backups" :key="backup.id" :data-update-backup="backup.id">
              <td>v{{ backup.version }}</td>
              <td>v{{ backup.target_version }}</td>
              <td>{{ reportDate(backup.created_at) }}</td>
              <td>{{ formatBytes(backup.bytes) }}</td>
              <td>
                <button
                  class="btn btn-secondary btn-sm"
                  :disabled="
                    !!busy ||
                    active ||
                    !gatewayStatus?.update_history_available ||
                    gatewayStatus?.maintenance_busy ||
                    !capacity?.can_proceed
                  "
                  @click="rollback(backup)"
                >
                  恢复此版本
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </ReportTableScroll>
      <p v-else class="report-empty">{{ historyLoading ? '正在读取更新历史…' : '暂无更新前备份' }}</p>
    </SpotlightCard>
    <dialog
      ref="changelogDialog"
      class="report-dialog changelog-dialog"
      aria-labelledby="changelog-title"
      @cancel.prevent="closeChangelog"
      @click="onChangelogBackdrop"
    >
      <header>
        <div class="changelog-head-copy">
          <h2 id="changelog-title">版本 v{{ release?.version || '—' }} 更新日志</h2>
          <p v-if="release?.version" class="report-note">
            {{ release.channel === 'beta' ? 'Beta 公测版' : '正式稳定版' }} · 发布于 {{ reportDate(release.published_at) }}
          </p>
        </div>
        <button type="button" class="close-modal-btn" aria-label="关闭更新日志" @click="closeChangelog">
          ✕
        </button>
      </header>
      <div class="changelog-body">
        <div v-if="renderedChangelog" class="changelog-markdown" v-html="renderedChangelog" />
        <p v-else class="changelog-empty">该版本暂未提供更新日志说明。</p>
      </div>
      <footer>
        <a
          v-if="releaseURL"
          class="btn btn-secondary"
          :href="releaseURL"
          target="_blank"
          rel="noopener noreferrer"
          >在 GitHub 查看完整发布页</a
        >
        <button type="button" class="btn btn-primary" @click="closeChangelog">关闭</button>
      </footer>
    </dialog>
  </div>
</template>
<script setup>
import ReportTableScroll from '@/components/ReportTableScroll.vue'
import { computed, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import MarkdownIt from 'markdown-it'
import SpotlightCard from '@/components/SpotlightCard.vue'
import BackupCapacity from '@/components/BackupCapacity.vue'
import MaintenancePreview from '@/components/MaintenancePreview.vue'
import { adminApi } from '@/api/admin'
import { defaultUpdateChannel, maintenanceApi, maintenancePhase, onlineUpdateActive } from '@/api/maintenance'
import { formatBytes, reportDate } from '@/api/reports'
import { useGatewayStatus } from '@/composables/useGatewayStatus'
import { useSession } from '@/composables/useSession'
import { useToast } from '@/composables/useToast'
import '@/styles/reports.css'
import SecretInput from '@/components/SecretInput.vue'
defineProps({ embedded: { type: Boolean, default: false } })
const { gatewayStatus, gatewayVersion, refreshStatus, refreshConfig, saveConfig, isSavingConfig } =
    useGatewayStatus(),
  { endSession } = useSession()
const router = useRouter(),
  toast = useToast(),
  controller = new AbortController()
const changelogMarkdown = new MarkdownIt({ html: false, breaks: true }).disable(['image', 'link'])
const changelogDialog = ref(null)
const maintenance = ref(null),
  capacity = ref(null),
  capacityLoading = ref(false),
  capacityError = ref(''),
  channel = ref(defaultUpdateChannel(gatewayVersion.value)),
  channelTouched = ref(false),
  autoSwitchedToStable = ref(false),
  release = ref(null),
  job = ref(null),
  busy = ref(''),
  loading = ref(false),
  error = ref(''),
  pollError = ref('')
const history = ref(null),
  historyLoading = ref(false),
  historyError = ref(''),
  configSnapshot = ref(null),
  githubToken = ref(),
  file = ref(null),
  preview = ref(null)
const active = computed(() => onlineUpdateActive(job.value?.phase))
const isReadyToRestart = computed(() => job.value?.phase === 'ready_to_restart')
const renderedChangelog = computed(() => {
  const source = String(release.value?.release_notes || '').trim()
  return source ? changelogMarkdown.render(source) : ''
})
const releaseURL = computed(() => {
  try {
    const url = new URL(release.value?.release_url)
    return url.protocol === 'https:' && url.hostname === 'github.com' ? url.href : ''
  } catch {
    return ''
  }
})
let timer,
  pollGeneration = 0,
  leaving = false
async function action(name, fn) {
  if (busy.value) return
  busy.value = name
  error.value = ''
  try {
    await fn()
  } catch (err) {
    if (!controller.signal.aborted) error.value = err.message
  } finally {
    busy.value = ''
  }
}
async function readCapacity() {
  if (capacityLoading.value) return
  capacityLoading.value = true
  capacityError.value = ''
  try {
    const result = await maintenanceApi.capacity(controller.signal)
    if (!controller.signal.aborted) capacity.value = result
  } catch (err) {
    if (!controller.signal.aborted) {
      capacity.value = null
      capacityError.value = err.message
    }
  } finally {
    capacityLoading.value = false
  }
}
async function readHistory() {
  if (historyLoading.value) return
  historyLoading.value = true
  historyError.value = ''
  try {
    const result = await maintenanceApi.history(controller.signal)
    if (!controller.signal.aborted) history.value = result
  } catch (err) {
    if (!controller.signal.aborted) historyError.value = err.message
  } finally {
    historyLoading.value = false
  }
}
async function loginAgain(message) {
  if (leaving || controller.signal.aborted) return
  leaving = true
  preview.value = null
  githubToken.value = undefined
  endSession()
  await router.replace({ name: 'Login', query: { redirect: '/settings/updates' } })
  toast.info(message)
}
async function poll() {
  const generation = ++pollGeneration
  clearTimeout(timer)
  let nextPhase = ''
  try {
    const result = await maintenanceApi.onlineStatus(controller.signal)
    if (controller.signal.aborted || generation !== pollGeneration) return
    job.value = result
    nextPhase = result?.phase || ''
    pollError.value = ''
    if (onlineUpdateActive(result.phase) && ['stable', 'beta'].includes(result.channel)) {
      channel.value = result.channel
      channelTouched.value = true
    }
    if (result.phase === 'restarting')
      await loginAgain('更新包已校验，服务正在重启；恢复后将自动载入新界面，请重新登录查看维护结果')
  } catch (err) {
    if (!controller.signal.aborted && generation === pollGeneration) pollError.value = err.message
  } finally {
    if (
      !controller.signal.aborted &&
      generation === pollGeneration &&
      !leaving &&
      !document.hidden &&
      nextPhase !== 'ready_to_restart'
    )
      timer = setTimeout(poll, active.value ? 1200 : 5000)
  }
}
async function reload() {
  if (loading.value || busy.value) return
  loading.value = true
  error.value = ''
  preview.value = null
  try {
    const [state, config] = await Promise.all([
      adminApi.maintenance(controller.signal),
      refreshConfig(controller.signal),
      readCapacity(),
      readHistory(),
      refreshStatus(controller.signal),
      poll()
    ])
    if (!controller.signal.aborted) {
      maintenance.value = state
      configSnapshot.value = config
    }
  } catch (err) {
    if (!controller.signal.aborted) error.value = err.message
  } finally {
    loading.value = false
  }
}
function resetRelease() {
  release.value = null
  autoSwitchedToStable.value = false
  error.value = ''
}
function selectChannel() {
  channelTouched.value = true
  resetRelease()
}
async function checkUpdate() {
  resetRelease()
  await action('check', async () => {
    const requested = channel.value
    const result = await maintenanceApi.checkRelease(requested, controller.signal)
    if (!controller.signal.aborted) {
      release.value = result
      if (result.channel && result.channel !== requested) {
        channel.value = result.channel
        channelTouched.value = true
        autoSwitchedToStable.value = result.channel === 'stable' && requested === 'beta'
      }
    }
  })
}
function openChangelog() {
  if (!release.value?.version) return
  changelogDialog.value?.showModal()
}
function closeChangelog() {
  if (changelogDialog.value?.open) changelogDialog.value.close()
}
function onChangelogBackdrop(event) {
  if (event.target === changelogDialog.value) closeChangelog()
}
async function updateOnline() {
  if (
    !release.value?.update_available ||
    !confirm(
      `下载并校验 ${channel.value === 'beta' ? 'Beta ' : ''}v${release.value.version}？下载完成后不会立即重启，您可在确认就绪后手动点击「立即重启」。`
    )
  )
    return
  await action('update', async () => {
    const result = await maintenanceApi.updateOnline(channel.value, release.value.version)
    if (!controller.signal.aborted) {
      job.value = result
      toast.info('在线更新包下载已开始，校验就绪后等待您确认重启')
      await poll()
    }
  })
}
async function applyOnlineUpdate() {
  if (!isReadyToRestart.value) return
  await action('apply-online', async () => {
    const result = await maintenanceApi.applyOnlineUpdate()
    await loginAgain(result.message || '正在重启并应用更新，请稍后重新登录')
  })
}
function selectFile(event) {
  file.value = event.target.files[0] || null
  preview.value = null
}
async function inspect() {
  preview.value = null
  await action('inspect', async () => {
    if (!file.value) throw new Error('请选择更新 ZIP')
    if (file.value.size > maintenance.value.max_update_bytes) throw new Error('更新包超过后端大小限制')
    const result = await maintenanceApi.inspect('update', file.value, '', controller.signal)
    if (!controller.signal.aborted) preview.value = result
  })
}
async function apply() {
  if (
    !preview.value?.can_apply ||
    !confirm(`安装已检查的 v${preview.value.version} 并重启？启动器会按能力保存更新前备份。`)
  )
    return
  await action('apply', async () => {
    const result = await maintenanceApi.apply('update', preview.value.id)
    await loginAgain(result.message)
  })
}
async function rollback(backup) {
  if (
    !confirm(
      `恢复至 v${backup.version}（${reportDate(backup.created_at)}）？当前程序和数据将被覆盖，之后使用备份时的管理员账号和密码登录。`
    )
  )
    return
  await action('rollback', async () => {
    const result = await maintenanceApi.rollback(backup.id)
    await loginAgain(result.message)
  })
}
async function saveToken() {
  await action('token', async () => {
    const result = await saveConfig(configSnapshot.value, configSnapshot.value.config, {
      github_token: githubToken.value
    })
    if (!controller.signal.aborted) {
      configSnapshot.value = result
      githubToken.value = undefined
      toast.success('GitHub Token 设置已保存')
    }
  })
}
watch(gatewayVersion, value => {
  if (!channelTouched.value && !release.value && !active.value) {
    channel.value = defaultUpdateChannel(value)
  }
}, { immediate: true })
const onUpdatesVisibility = () => {
  if (!document.hidden && !controller.signal.aborted && !leaving) poll()
}
onMounted(() => {
  document.addEventListener('visibilitychange', onUpdatesVisibility)
  reload()
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onUpdatesVisibility)
  closeChangelog()
  controller.abort()
  clearTimeout(timer)
  pollGeneration++
  githubToken.value = undefined
  file.value = null
  preview.value = null
})
</script>
<style scoped>
.updates-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
  align-items: start;
}
.report-panel :deep(.card-inner),
form,
fieldset {
  display: grid;
  gap: 15px;
  min-width: 0;
}
fieldset {
  border: 0;
  padding: 0;
  margin: 0;
}
h2 {
  margin-bottom: 0;
}
label:not(.toggle-row) {
  display: grid;
  gap: 7px;
  color: var(--ink-secondary);
  font-size: 12px;
  min-width: 0;
}
.version-label {
  color: var(--muted);
  font-size: 13px;
}
.version-label strong {
  color: var(--ink);
}
.switch-notice {
  color: var(--ok) !important;
  font-weight: 500;
}
.online-job {
  display: grid;
  gap: 10px;
  font-size: 13px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
}
.ready-restart-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 14px 16px;
  border-radius: var(--radius-md);
  border: 1px solid rgba(52, 211, 153, 0.36);
  background: rgba(16, 185, 129, 0.08);
}
.ready-restart-copy {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.ready-restart-copy strong {
  color: var(--ok);
  font-size: 13.5px;
}
.ready-restart-copy p {
  margin: 0;
}
.ready-restart-btn {
  white-space: nowrap;
  flex-shrink: 0;
}
.history-header .btn {
  white-space: nowrap;
  flex-shrink: 0;
}
.changelog-dialog {
  width: min(640px, calc(100vw - 24px)) !important;
}
.changelog-head-copy {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.changelog-body {
  padding: 20px 24px;
  overflow-y: auto;
  flex: 1 1 auto;
  min-height: 120px;
}
.changelog-empty {
  color: var(--muted);
  font-size: 13.5px;
  margin: 12px 0;
}
.changelog-markdown {
  font-size: 13.5px;
  line-height: 1.75;
  color: var(--ink-secondary);
  overflow-wrap: anywhere;
}
.changelog-markdown :deep(h1),
.changelog-markdown :deep(h2),
.changelog-markdown :deep(h3),
.changelog-markdown :deep(h4) {
  color: var(--ink);
  font-weight: 700;
  margin: 14px 0 8px;
}
.changelog-markdown :deep(h1) { font-size: 16px; }
.changelog-markdown :deep(h2) { font-size: 14.5px; }
.changelog-markdown :deep(h3) { font-size: 13.5px; }
.changelog-markdown :deep(*:first-child) { margin-top: 0; }
.changelog-markdown :deep(*:last-child) { margin-bottom: 0; }
.changelog-markdown :deep(p) { margin: 8px 0; }
.changelog-markdown :deep(ul),
.changelog-markdown :deep(ol) {
  margin: 8px 0;
  padding-left: 20px;
}
.changelog-markdown :deep(li) { margin: 4px 0; }
.changelog-markdown :deep(code) {
  font-family: var(--mono);
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--strip-bg);
  color: var(--ink);
}
.changelog-markdown :deep(pre) {
  margin: 10px 0;
  padding: 12px 14px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  overflow-x: auto;
}
.changelog-markdown :deep(pre code) {
  padding: 0;
  background: transparent;
}
progress {
  width: 100%;
  accent-color: var(--brand);
}
.report-page :deep(button:disabled) {
  opacity: 0.5;
  cursor: not-allowed;
}
@media (max-width: 850px) {
  .updates-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (max-width: 640px) {
  .ready-restart-banner {
    flex-direction: column;
    align-items: stretch;
  }
  .ready-restart-btn {
    width: 100%;
    justify-content: center;
  }
  .changelog-body {
    padding: 16px;
  }
}
</style>
