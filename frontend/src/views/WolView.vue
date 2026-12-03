<template>
  <div class="report-page wol-page animate-fade-in">
    <header class="page-head">
      <div class="page-head-row">
        <div class="page-head-title">
          <h1>局域网唤醒</h1>
          <p class="page-sub">管理家庭局域网主机（PVE、NAS、台式机等），一键发送 Wake-on-LAN 魔术包并自动探测上线</p>
        </div>
        <div class="wol-header-actions">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="arpLoading" @click="openArpImport">
            <Radar :size="15" aria-hidden="true" />
            <span>从局域网 ARP 导入</span>
          </button>
          <button type="button" class="btn btn-primary btn-sm" @click="openDevice()">
            <Plus :size="15" aria-hidden="true" />
            <span>添加设备</span>
          </button>
        </div>
      </div>
    </header>

    <div class="wol-toolbar">
      <div class="wol-filters" role="group" aria-label="设备状态筛选">
        <button
          v-for="tab in filterTabs"
          :key="tab.id"
          type="button"
          class="wol-filter-pill"
          :class="{ active: statusFilter === tab.id }"
          @click="statusFilter = tab.id"
        >
          {{ tab.label }} <span class="mono">{{ tab.count }}</span>
        </button>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="probing || !devices.length" @click="refreshStatuses">
        <RefreshCw :size="14" :class="{ spin: probing }" aria-hidden="true" />
        <span>{{ probing ? '探测中…' : '刷新在线状态' }}</span>
      </button>
    </div>

    <p v-if="error" class="report-error" role="alert">{{ error }}</p>

    <section v-if="filteredDevices.length" class="wol-grid" aria-label="局域网唤醒设备列表">
      <SpotlightCard v-for="device in filteredDevices" :key="device.id" class="wol-card">
        <div class="wol-card-head">
          <div class="wol-identity">
            <div class="wol-icon-box" :class="`tone-${deviceState(device)}`">
              <component :is="iconFor(device.icon)" :size="18" aria-hidden="true" />
            </div>
            <div class="wol-name-col">
              <h2>{{ device.name }}</h2>
              <span class="wol-mac mono">{{ device.mac }}</span>
            </div>
          </div>
          <span class="badge" :class="badgeClassFor(device)">
            {{ statusLabelFor(device) }}
          </span>
        </div>

        <dl class="wol-meta">
          <div>
            <dt>广播地址</dt>
            <dd class="mono">{{ device.broadcast || '255.255.255.255:9' }}</dd>
          </div>
          <div>
            <dt>在线探测</dt>
            <dd class="mono">
              <template v-if="device.ip">
                {{ device.ip }}{{ device.probe_port ? `:${device.probe_port}` : '' }}
                <span v-if="statuses[device.id]?.state === 'online' && statuses[device.id]?.latency_ms" class="latency-chip">
                  {{ statuses[device.id].latency_ms }} ms{{ !device.probe_port && statuses[device.id]?.port ? ` · :${statuses[device.id].port}` : '' }}
                </span>
              </template>
              <span v-else class="muted-val">未配置探测 IP</span>
            </dd>
          </div>
          <div>
            <dt>上次唤醒</dt>
            <dd>{{ device.last_woken_at ? reportDate(device.last_woken_at) : '从未' }}</dd>
          </div>
          <div v-if="device.notes">
            <dt>备注</dt>
            <dd>{{ device.notes }}</dd>
          </div>
        </dl>

        <div class="wol-card-actions">
          <button
            type="button"
            class="btn btn-primary btn-sm wol-wake-btn"
            :disabled="waking[device.id]"
            @click="wakeDevice(device)"
          >
            <Power :size="14" aria-hidden="true" />
            <span>{{ waking[device.id] ? `唤醒中 (${wakeElapsed[device.id] || 0}s)` : '一键唤醒' }}</span>
          </button>
          <a
            v-if="linkedURL(device)"
            :href="linkedURL(device)"
            target="_blank"
            rel="noopener noreferrer"
            class="btn btn-secondary btn-sm"
            title="打开关联的反代服务"
          >
            <ExternalLink :size="14" aria-hidden="true" /> 打开
          </a>
          <div class="wol-edit-group">
            <button type="button" class="btn btn-ghost btn-sm" :aria-label="`编辑 ${device.name}`" @click="openDevice(device)">
              <Edit3 :size="14" aria-hidden="true" />
            </button>
            <button type="button" class="btn btn-ghost btn-sm text-bad" :aria-label="`删除 ${device.name}`" @click="removeDevice(device)">
              <Trash2 :size="14" aria-hidden="true" />
            </button>
          </div>
        </div>
      </SpotlightCard>
    </section>

    <SpotlightCard v-else class="report-panel wol-empty">
      <Power :size="32" class="empty-icon" aria-hidden="true" />
      <p class="empty-title">{{ devices.length ? '当前筛选条件下没有设备' : '尚未添加任何唤醒设备' }}</p>
      <p class="report-note">点击右上角「从局域网 ARP 导入」或「添加设备」，填入主机 MAC 地址即可随时远程开机。</p>
      <div class="wol-empty-actions">
        <button type="button" class="btn btn-secondary btn-sm" @click="openArpImport">从 ARP 导入</button>
        <button type="button" class="btn btn-primary btn-sm" @click="openDevice()">添加设备</button>
      </div>
    </SpotlightCard>

    <!-- Add / Edit Device Dialog -->
    <dialog ref="editDialog" class="modal-dialog wol-dialog" aria-labelledby="wol-dialog-title">
      <div class="modal-header">
        <h2 id="wol-dialog-title" class="modal-title">{{ editingId ? '编辑唤醒设备' : '添加唤醒设备' }}</h2>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="editDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <form id="wol-device-form" class="modal-body" @submit.prevent="saveDevice">
        <p v-if="formError" class="report-error" role="alert">{{ formError }}</p>
        <div class="form-row-2">
          <label class="form-group">
            设备名称
            <input v-model.trim="draft.name" name="name" class="form-input" required maxlength="100" placeholder="例如：主力 PVE / 书房台式机" />
          </label>
          <label class="form-group">
            设备类型
            <select v-model="draft.icon" name="icon" class="form-select">
              <option value="server">服务器 / PVE</option>
              <option value="nas">NAS 存储</option>
              <option value="desktop">台式机 / PC</option>
              <option value="vm">工控机 / 其他</option>
            </select>
          </label>
        </div>

        <div class="form-row-2">
          <label class="form-group">
            网卡 MAC 地址
            <input v-model.trim="draft.mac" name="mac" class="form-input mono" required maxlength="32" placeholder="AA:BB:CC:DD:EE:FF" />
          </label>
          <label class="form-group">
            广播地址（可选）
            <input v-model.trim="draft.broadcast" name="broadcast" class="form-input mono" maxlength="64" placeholder="默认 255.255.255.255:9" />
          </label>
        </div>

        <div class="form-row-2">
          <label class="form-group">
            局域网 IP（可选，用于在线状态探测）
            <input v-model.trim="draft.ip" name="ip" class="form-input mono" maxlength="64" placeholder="例如：192.168.2.60" />
          </label>
          <label class="form-group">
            探测 TCP 端口（留空自动探测常用端口）
            <input v-model.number="draft.probe_port" name="probe_port" type="number" class="form-input mono" min="0" max="65535" placeholder="例如：8006 / 22 / 3389" />
          </label>
        </div>

        <div class="port-presets">
          <span class="preset-label">快捷端口：</span>
          <button v-for="p in portPresets" :key="p.port" type="button" class="preset-chip" @click="draft.probe_port = p.port">
            {{ p.label }} ({{ p.port }})
          </button>
          <button type="button" class="preset-chip" @click="draft.probe_port = 0">自动</button>
        </div>

        <label class="form-group">
          关联反代服务（可选，唤醒上线后可直接打开）
          <select v-model="draft.route_id" name="route_id" class="form-select">
            <option value="">不关联</option>
            <option v-for="r in routeOptions" :key="r.id" :value="r.id">{{ r.label }}</option>
          </select>
        </label>

        <label class="form-group">
          备注（可选）
          <input v-model.trim="draft.notes" name="notes" class="form-input" maxlength="300" placeholder="例如：BIOS 已开启 Wake on PCI-E" />
        </label>
      </form>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="editDialog?.close()">取消</button>
        <button type="submit" form="wol-device-form" class="btn btn-primary" :disabled="saving">
          {{ saving ? '保存中…' : '保存设备' }}
        </button>
      </footer>
    </dialog>

    <!-- ARP Import Dialog -->
    <dialog ref="arpDialog" class="modal-dialog arp-dialog" aria-labelledby="arp-dialog-title">
      <div class="modal-header">
        <div>
          <h2 id="arp-dialog-title" class="modal-title">从局域网 ARP 邻居表导入</h2>
          <p class="form-note">读取 GateHome 所在宿主机的近期局域网 ARP 缓存，点击即可快速导入 MAC</p>
        </div>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="arpDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <p v-if="arpError" class="report-error" role="alert">{{ arpError }}</p>
        <p v-if="arpLoading" class="form-note" role="status">正在读取局域网 ARP 邻居表…</p>
        <ReportTableScroll v-else-if="neighbors.length" label="ARP 邻居列表">
          <table class="report-table">
            <thead>
              <tr>
                <th>局域网 IP</th>
                <th>MAC 地址</th>
                <th>网卡接口</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="n in neighbors" :key="n.mac + n.ip">
                <td class="mono">{{ n.ip }}</td>
                <td class="mono">{{ n.mac }}</td>
                <td class="mono muted-val">{{ n.interface || '—' }}</td>
                <td>
                  <span v-if="knownMACs.has(n.mac.toUpperCase())" class="badge badge-neutral">已添加</span>
                  <button v-else type="button" class="btn btn-secondary btn-sm" @click="importNeighbor(n)">
                    导入配置
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </ReportTableScroll>
        <p v-else class="report-empty">未检测到局域网 ARP 记录（主机离线或尚未与网关通信过）。</p>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" :disabled="arpLoading" @click="fetchArpNeighbors">刷新 ARP</button>
        <button type="button" class="btn btn-primary" @click="arpDialog?.close()">完成</button>
      </footer>
    </dialog>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { Cpu, Edit3, ExternalLink, HardDrive, Monitor, Plus, Power, Radar, RefreshCw, Server, Trash2, X } from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import ReportTableScroll from '@/components/ReportTableScroll.vue'
import { adminApi } from '@/api/admin'
import { routeAccessURL } from '@/api/configuration'
import { reportDate } from '@/api/reports'
import { useGatewayStatus } from '@/composables/useGatewayStatus'
import { useToast } from '@/composables/useToast'
import '@/styles/reports.css'

const toast = useToast()
const { gatewayConfig, refreshConfig } = useGatewayStatus()
const controller = new AbortController()

const devices = ref([])
const statuses = ref({})
const error = ref('')
const statusFilter = ref('all')
const probing = ref(false)

const editDialog = ref(null)
const editingId = ref('')
const saving = ref(false)
const formError = ref('')
const draft = reactive({
  name: '',
  icon: 'server',
  mac: '',
  broadcast: '',
  ip: '',
  probe_port: 0,
  route_id: '',
  notes: ''
})

const arpDialog = ref(null)
const arpLoading = ref(false)
const arpError = ref('')
const neighbors = ref([])

const waking = reactive({})
const wakeElapsed = reactive({})
const wakeTimers = new Map()

const portPresets = [
  { label: 'PVE', port: 8006 },
  { label: 'SSH', port: 22 },
  { label: 'RDP', port: 3389 },
  { label: 'SMB', port: 445 },
  { label: 'HTTP', port: 80 }
]

const knownMACs = computed(() => new Set(devices.value.map(d => String(d.mac || '').toUpperCase())))

const routeOptions = computed(() => {
  const cfg = gatewayConfig.value
  if (!cfg?.routes?.length) return []
  return cfg.routes.map(r => ({
    id: r.id,
    label: `${r.name || r.host} (${r.host})`
  }))
})

function linkedURL(device) {
  if (!device.route_id || !gatewayConfig.value) return ''
  const route = gatewayConfig.value.routes?.find(r => r.id === device.route_id)
  if (!route) return ''
  const group = gatewayConfig.value.groups?.find(g => g.id === route.group_id)
  return routeAccessURL(route, group, typeof window !== 'undefined' ? window.location : null) || ''
}

function iconFor(kind) {
  if (kind === 'nas') return HardDrive
  if (kind === 'desktop') return Monitor
  if (kind === 'vm') return Cpu
  return Server
}

function deviceState(device) {
  if (waking[device.id]) return 'waking'
  return statuses.value[device.id]?.state || (device.ip ? 'offline' : 'unknown')
}

function badgeClassFor(device) {
  const st = deviceState(device)
  if (st === 'online') return 'badge-ok'
  if (st === 'waking') return 'badge-brand'
  if (st === 'offline') return 'badge-warn'
  return 'badge-neutral'
}

function statusLabelFor(device) {
  const st = deviceState(device)
  if (st === 'online') return '在线'
  if (st === 'waking') return '唤醒中…'
  if (st === 'offline') return '离线'
  return '未配置探测'
}

const filterTabs = computed(() => {
  let online = 0
  let offline = 0
  for (const d of devices.value) {
    const st = statuses.value[d.id]?.state
    if (st === 'online') online += 1
    else if (st === 'offline') offline += 1
  }
  return [
    { id: 'all', label: '全部设备', count: devices.value.length },
    { id: 'online', label: '在线', count: online },
    { id: 'offline', label: '离线', count: offline }
  ]
})

const filteredDevices = computed(() => {
  if (statusFilter.value === 'all') return devices.value
  return devices.value.filter(d => statuses.value[d.id]?.state === statusFilter.value)
})

async function loadDevices() {
  error.value = ''
  try {
    const [res] = await Promise.all([
      adminApi.wolDevices(controller.signal),
      refreshConfig().catch(() => {})
    ])
    devices.value = Array.isArray(res.devices) ? res.devices : []
    if (devices.value.length) await refreshStatuses()
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) {
      error.value = err.message || '加载局域网唤醒设备失败'
    }
  }
}

async function refreshStatuses() {
  if (probing.value || !devices.value.length) return
  probing.value = true
  try {
    const res = await adminApi.wolStatus(controller.signal)
    statuses.value = res.statuses || {}
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) {
      toast.error(err.message || '探测设备状态失败')
    }
  } finally {
    probing.value = false
  }
}

function openDevice(device = null) {
  formError.value = ''
  editingId.value = device?.id || ''
  draft.name = device?.name || ''
  draft.icon = device?.icon || 'server'
  draft.mac = device?.mac || ''
  draft.broadcast = device?.broadcast || ''
  draft.ip = device?.ip || ''
  draft.probe_port = Number(device?.probe_port || 0)
  draft.route_id = device?.route_id || ''
  draft.notes = device?.notes || ''
  editDialog.value?.showModal()
}

async function saveDevice() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    const payload = {
      name: draft.name,
      icon: draft.icon,
      mac: draft.mac,
      broadcast: draft.broadcast,
      ip: draft.ip,
      probe_port: Number(draft.probe_port) || 0,
      route_id: draft.route_id,
      notes: draft.notes
    }
    const res = editingId.value
      ? await adminApi.updateWOLDevice(editingId.value, payload)
      : await adminApi.createWOLDevice(payload)
    devices.value = Array.isArray(res.devices) ? res.devices : devices.value
    editDialog.value?.close()
    toast.success(editingId.value ? '唤醒设备已更新' : '唤醒设备已添加')
    await refreshStatuses()
  } catch (err) {
    formError.value = err.message || '保存失败'
  } finally {
    saving.value = false
  }
}

async function removeDevice(device) {
  if (!confirm(`确定删除唤醒设备「${device.name}」？`)) return
  try {
    const res = await adminApi.deleteWOLDevice(device.id)
    devices.value = Array.isArray(res.devices) ? res.devices : []
    toast.success('唤醒设备已删除')
  } catch (err) {
    toast.error(err.message || '删除失败')
  }
}

function stopWakePoll(id) {
  const timer = wakeTimers.get(id)
  if (timer) {
    clearInterval(timer)
    wakeTimers.delete(id)
  }
  waking[id] = false
}

async function wakeDevice(device) {
  if (waking[device.id]) return
  stopWakePoll(device.id)
  waking[device.id] = true
  wakeElapsed[device.id] = 0
  try {
    const res = await adminApi.wakeWOLDevice(device.id)
    if (res.last_woken_at) device.last_woken_at = res.last_woken_at
    toast.success(res.message || `已向 ${device.mac} 发送唤醒魔术包`)
    if (!device.ip) {
      waking[device.id] = false
      return
    }
    const started = Date.now()
    const timer = setInterval(async () => {
      wakeElapsed[device.id] = Math.round((Date.now() - started) / 1000)
      await refreshStatuses()
      if (statuses.value[device.id]?.state === 'online') {
        stopWakePoll(device.id)
        toast.success(`「${device.name}」已唤醒上线！`)
        return
      }
      if (wakeElapsed[device.id] >= 60) {
        stopWakePoll(device.id)
      }
    }, 3000)
    wakeTimers.set(device.id, timer)
  } catch (err) {
    stopWakePoll(device.id)
    toast.error(err.message || '唤醒包发送失败')
  }
}

async function openArpImport() {
  arpDialog.value?.showModal()
  await fetchArpNeighbors()
}

async function fetchArpNeighbors() {
  arpLoading.value = true
  arpError.value = ''
  try {
    const res = await adminApi.wolARPNeighbors(controller.signal)
    neighbors.value = Array.isArray(res.neighbors) ? res.neighbors : []
  } catch (err) {
    if (!controller.signal.aborted) {
      arpError.value = err.message || '读取 ARP 邻居表失败'
    }
  } finally {
    arpLoading.value = false
  }
}

function importNeighbor(n) {
  arpDialog.value?.close()
  openDevice({
    name: `主机 ${n.ip}`,
    icon: 'server',
    mac: n.mac,
    ip: n.ip,
    probe_port: 0
  })
}

onMounted(loadDevices)
onBeforeUnmount(() => {
  for (const timer of wakeTimers.values()) clearInterval(timer)
  wakeTimers.clear()
  controller.abort()
})
</script>

<style scoped>
.wol-page,
.wol-card { min-width: 0; }
.wol-header-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.wol-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}
.wol-filters { display: flex; flex-wrap: wrap; gap: 8px; }
.wol-filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  padding: 6px 12px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}
.wol-filter-pill.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: var(--brand);
  color: var(--brand-light);
  font-weight: 600;
}
.wol-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 310px), 1fr));
  gap: 16px;
}
.wol-card :deep(.card-inner) {
  display: grid;
  gap: 14px;
  height: 100%;
  align-content: start;
}
.wol-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}
.wol-identity { display: flex; align-items: center; gap: 10px; min-width: 0; }
.wol-icon-box {
  width: 38px;
  height: 38px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  color: var(--ink-secondary);
}
.wol-icon-box.tone-online { background: rgba(16, 185, 129, 0.12); border-color: rgba(16, 185, 129, 0.35); color: var(--ok); }
.wol-icon-box.tone-waking { background: rgba(99, 102, 241, 0.14); border-color: var(--brand); color: var(--brand-light); }
.wol-icon-box.tone-offline { background: rgba(245, 158, 11, 0.12); border-color: rgba(245, 158, 11, 0.35); color: var(--warn); }
.wol-name-col { min-width: 0; }
.wol-name-col h2 { margin: 0; font-size: 15px; line-height: 1.3; overflow-wrap: anywhere; }
.wol-mac { font-size: 12px; color: var(--muted); }
.wol-meta {
  margin: 0;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: grid;
  gap: 6px;
  font-size: 12.5px;
}
.wol-meta > div {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  align-items: baseline;
}
.wol-meta dt { color: var(--muted); flex-shrink: 0; }
.wol-meta dd { margin: 0; min-width: 0; text-align: right; color: var(--ink); overflow-wrap: anywhere; }
.latency-chip {
  margin-left: 6px;
  padding: 1px 6px;
  border-radius: 99px;
  background: rgba(16, 185, 129, 0.14);
  color: var(--ok);
  font-size: 11px;
}
.muted-val { color: var(--muted); }
.wol-card-actions {
  margin-top: auto;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}
.wol-wake-btn { flex: 1 1 auto; justify-content: center; }
.wol-edit-group { display: flex; gap: 4px; margin-left: auto; }
.text-bad { color: var(--bad) !important; }
.wol-empty :deep(.card-inner) {
  display: grid;
  justify-items: center;
  text-align: center;
  gap: 10px;
  padding: 40px 20px;
}
.empty-icon { color: var(--faint); }
.empty-title { margin: 0; font-size: 15px; font-weight: 600; color: var(--ink); }
.wol-empty-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 6px; }
.wol-dialog { width: min(580px, 94vw); }
.arp-dialog { width: min(640px, 94vw); }
.port-presets { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.preset-label { font-size: 12px; color: var(--muted); }
.preset-chip {
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12px;
  cursor: pointer;
}
.preset-chip:hover { border-color: var(--brand); color: var(--ink); }
.mono { font-family: var(--mono); }
.spin { animation: wol-spin 1s linear infinite; }
@keyframes wol-spin { to { transform: rotate(360deg); } }

@media (max-width: 640px) {
  .wol-header-actions { width: 100%; }
  .wol-header-actions .btn { flex: 1 1 calc(50% - 4px); min-height: 44px; justify-content: center; }
  .wol-toolbar .btn { width: 100%; min-height: 44px; justify-content: center; }
  .wol-filter-pill { min-height: 40px; }
  .wol-card-actions .btn { min-height: 44px; }
}
</style>
