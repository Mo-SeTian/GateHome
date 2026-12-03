<template>
  <SpotlightCard class="report-panel policy-panel">
    <div class="report-heading">
      <div>
        <h2>免打扰时段与定时运维简报</h2>
        <p class="report-note">夜间自动暂存告警防止轰炸，或按天/周发送运行状态汇总（通过已启用的 Webhook / WxPusher 推送）</p>
      </div>
      <span v-if="policy?.in_quiet_hours" class="badge badge-warn">当前处于免打扰时段</span>
    </div>

    <p v-if="loadError" class="report-error" role="alert">{{ loadError }}</p>

    <form v-if="policy" class="policy-form" @submit.prevent="save">
      <div class="policy-grid">
        <section class="policy-box">
          <label class="toggle-row">
            <span>启用告警免打扰时段</span>
            <input v-model="draft.quiet_hours_enabled" name="quiet_hours_enabled" type="checkbox" :disabled="saving" />
          </label>
          <p class="form-note">免打扰期间产生的新故障或恢复通知会保留在队列，时段结束后自动依次补发；测试与简报不受影响。</p>
          <div class="time-pair">
            <label>
              开始时间
              <input v-model="draft.quiet_start" name="quiet_start" type="time" class="form-input mono" :disabled="saving" />
            </label>
            <label>
              结束时间
              <input v-model="draft.quiet_end" name="quiet_end" type="time" class="form-input mono" :disabled="saving" />
            </label>
          </div>
        </section>

        <section class="policy-box">
          <label class="toggle-row">
            <span>启用定时运维简报推送</span>
            <input v-model="draft.digest_enabled" name="digest_enabled" type="checkbox" :disabled="saving" />
          </label>
          <p class="form-note">汇总反代请求与拦截数、临期证书及 Mihomo 24h 流量 Top 3 节点。</p>
          <div class="digest-fields">
            <label>
              推送频率
              <select v-model="draft.digest_frequency" name="digest_frequency" class="form-select" :disabled="saving">
                <option value="daily">每日汇总</option>
                <option value="weekly">每周汇总</option>
              </select>
            </label>
            <label v-if="draft.digest_frequency === 'weekly'">
              星期
              <select v-model.number="draft.digest_weekday" name="digest_weekday" class="form-select" :disabled="saving">
                <option v-for="(label, idx) in weekdays" :key="idx" :value="idx">{{ label }}</option>
              </select>
            </label>
            <label>
              发送时间
              <input v-model="draft.digest_time" name="digest_time" type="time" class="form-input mono" :disabled="saving" />
            </label>
          </div>
          <p v-if="policy.last_digest_at" class="form-note">
            最近简报：{{ reportDate(policy.last_digest_at) }}
          </p>
        </section>
      </div>

      <div class="policy-actions">
        <button type="submit" class="btn btn-primary" :disabled="saving || sendingDigest">
          {{ saving ? '保存中…' : '保存通知策略' }}
        </button>
        <button type="button" class="btn btn-secondary" :disabled="saving || sendingDigest" @click="sendNow">
          {{ sendingDigest ? '生成发送中…' : '立即发送一次简报' }}
        </button>
      </div>
    </form>
  </SpotlightCard>
</template>

<script setup>
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import SpotlightCard from '@/components/SpotlightCard.vue'
import { adminApi } from '@/api/admin'
import { reportDate } from '@/api/reports'
import { useToast } from '@/composables/useToast'

const toast = useToast()
const controller = new AbortController()
const weekdays = ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六']

const policy = ref(null)
const loadError = ref('')
const saving = ref(false)
const sendingDigest = ref(false)

const draft = reactive({
  quiet_hours_enabled: false,
  quiet_start: '00:00',
  quiet_end: '08:00',
  digest_enabled: false,
  digest_frequency: 'daily',
  digest_time: '09:00',
  digest_weekday: 1
})

function syncDraft(data) {
  policy.value = data
  draft.quiet_hours_enabled = Boolean(data.quiet_hours_enabled)
  draft.quiet_start = data.quiet_start || '00:00'
  draft.quiet_end = data.quiet_end || '08:00'
  draft.digest_enabled = Boolean(data.digest_enabled)
  draft.digest_frequency = data.digest_frequency || 'daily'
  draft.digest_time = data.digest_time || '09:00'
  draft.digest_weekday = Number(data.digest_weekday ?? 1)
}

async function load() {
  loadError.value = ''
  try {
    const data = await adminApi.notificationPolicy(controller.signal)
    syncDraft(data)
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) {
      loadError.value = err.message || '通知策略加载失败'
    }
  }
}

async function save() {
  if (saving.value) return
  saving.value = true
  loadError.value = ''
  try {
    const updated = await adminApi.saveNotificationPolicy({ ...draft }, controller.signal)
    syncDraft(updated)
    toast.success('免打扰与简报策略已保存')
  } catch (err) {
    loadError.value = err.message || '保存失败'
  } finally {
    saving.value = false
  }
}

async function sendNow() {
  if (sendingDigest.value) return
  sendingDigest.value = true
  try {
    const res = await adminApi.sendNotificationDigest(controller.signal)
    toast.success(
      res.channels > 0
        ? `运维简报已加入发送队列（将推送至 ${res.channels} 个启用渠道）`
        : '运维简报已记录到通知中心（当前未启用 Webhook/WxPusher 推送渠道）'
    )
    await load()
  } catch (err) {
    toast.error(err.message || '发送简报失败')
  } finally {
    sendingDigest.value = false
  }
}

onMounted(load)
onBeforeUnmount(() => controller.abort())
</script>

<style scoped>
.policy-panel { margin-top: 16px; }
.policy-form { display: grid; gap: 14px; }
.policy-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.policy-box {
  display: grid;
  gap: 10px;
  align-content: start;
  padding: 14px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  min-width: 0;
}
.time-pair,
.digest-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 10px;
}
.policy-box label:not(.toggle-row) {
  display: grid;
  gap: 6px;
  font-size: 12px;
  color: var(--ink-secondary);
  min-width: 0;
}
.policy-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
.mono { font-family: var(--mono); }
@media (max-width: 820px) {
  .policy-grid { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 640px) {
  .policy-actions .btn { min-height: 44px; flex: 1 1 100%; justify-content: center; }
}
</style>
