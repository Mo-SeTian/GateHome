<template>
  <aside class="topo-inspector" :aria-label="panelTitle" @keydown.enter="onInspectorEnterKey">
    <header class="topo-inspector-head">
      <div class="topo-inspector-title-group">
        <span class="topo-inspector-kicker">{{ panelKicker }}</span>
        <div class="topo-inspector-title-row">
          <h2>{{ panelTitle }}</h2>
          <span v-if="selectedNode?.type === 'vm'" class="topo-vm-badge">VM</span>
        </div>
      </div>
      <button type="button" class="topo-icon-btn" aria-label="关闭属性面板" @click="emit('close')">
        <X :size="16" />
      </button>
    </header>

    <div class="topo-inspector-body">
      <!-- ==================== NODE SELECTED ==================== -->
      <template v-if="selection?.kind === 'node' && selectedNode">
        <template v-if="editMode">
          <div class="topo-field">
            <label for="topo-node-name">设备名称</label>
            <input
              id="topo-node-name"
              type="text"
              maxlength="64"
              :value="selectedNode.name"
              placeholder="例如：主路由 / 群晖 NAS / OpenWrt VM"
              @input="emit('update-node', { name: $event.target.value })"
              @blur="!$event.target.value.trim() && emit('update-node', { name: nodeTypeLabel(selectedNode.type) }, true)"
              @change="emit('commit-history')"
            />
          </div>

          <div class="topo-field-row">
            <div class="topo-field">
              <label for="topo-node-type">设备类型</label>
              <select
                id="topo-node-type"
                :value="selectedNode.type"
                @change="onNodeTypeChange($event.target.value)"
              >
                <option v-for="t in TOPOLOGY_NODE_TYPES" :key="t.type" :value="t.type">
                  {{ t.label }}
                </option>
              </select>
            </div>
            <div class="topo-field">
              <label for="topo-node-size">卡片尺寸</label>
              <select
                id="topo-node-size"
                :value="selectedNode.size || 'normal'"
                @change="emit('update-node', { size: $event.target.value }, true)"
              >
                <option value="normal">标准</option>
                <option value="compact">紧凑</option>
              </select>
            </div>
          </div>

          <div class="topo-field">
            <label for="topo-node-sub">型号 / 角色说明</label>
            <input
              id="topo-node-sub"
              type="text"
              maxlength="80"
              :value="selectedNode.subtitle || ''"
              placeholder="例如：OpenWrt · N100 / 8口 2.5G"
              @input="emit('update-node', { subtitle: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <div class="topo-field">
            <label for="topo-node-ip">IP / 网段 / 端口标签</label>
            <input
              id="topo-node-ip"
              type="text"
              maxlength="80"
              class="mono"
              :value="selectedNode.ip || ''"
              placeholder="例如：192.168.1.1 或 VLAN 10"
              @input="emit('update-node', { ip: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <!-- ==================== PORT PANEL & WIRING MAPPING ==================== -->
          <section class="topo-ports-section" aria-label="物理与虚拟网口配置">
            <div class="topo-ports-head">
              <span class="topo-section-label">网口数量与对应设备</span>
              <span v-if="nodePorts.length" class="topo-ports-stat mono">
                {{ linkedPortCount }}/{{ nodePorts.length }} 已插线
              </span>
            </div>

            <div class="topo-port-stepper-row">
              <div class="topo-stepper" role="group" aria-label="调节网口数量">
                <button
                  type="button"
                  class="topo-step-btn"
                  :disabled="nodePorts.length <= 0"
                  aria-label="减少一个网口"
                  @click="emit('resize-ports', nodePorts.length - 1)"
                >
                  −
                </button>
                <input
                  id="topo-port-count"
                  type="number"
                  min="0"
                  :max="MAX_PORTS_PER_NODE"
                  class="topo-step-input mono"
                  aria-label="网口数量"
                  :value="nodePorts.length"
                  @change="emit('resize-ports', Number($event.target.value))"
                />
                <button
                  type="button"
                  class="topo-step-btn"
                  :disabled="nodePorts.length >= MAX_PORTS_PER_NODE"
                  aria-label="增加一个网口"
                  @click="emit('resize-ports', nodePorts.length + 1)"
                >
                  +
                </button>
              </div>
              <button
                v-if="hasDefaultPreset"
                type="button"
                class="btn btn-ghost btn-sm"
                title="套用该设备类型的推荐网口数量与名称"
                @click="emit('reset-default-ports')"
              >
                推荐预设
              </button>
            </div>

            <div v-if="nodePorts.length" class="topo-port-editor-list">
              <div
                v-for="port in nodePorts"
                :key="port.id"
                class="topo-port-card"
                :class="{ highlighted: isPortEdgeHighlighted(port.id) }"
                @mouseenter="onPortRowEnter(port.id)"
                @mouseleave="emit('hover-edge', null)"
                @click="portMappingMap.get(port.id) && emit('trace-port', { nodeId: selectedNode.id, portId: port.id, keepInspector: true })"
              >
                <div class="topo-port-card-top">
                  <span
                    class="topo-port-dot"
                    :class="{ linked: Boolean(portMappingMap.get(port.id)) }"
                    :style="portDotStyle(port.id)"
                  />
                  <input
                    type="text"
                    maxlength="24"
                    class="topo-port-name-input mono"
                    :value="port.name"
                    aria-label="网口名称"
                    placeholder="如 LAN1 / eth0"
                    @input="emit('update-port', { portId: port.id, patch: { name: $event.target.value }, commit: false })"
                    @blur="!$event.target.value.trim() && emit('update-port', { portId: port.id, patch: { name: `P${nodePorts.indexOf(port) + 1}` }, commit: true })"
                    @change="emit('commit-history')"
                  />
                  <input
                    type="text"
                    maxlength="24"
                    list="topo-port-rate-presets"
                    class="topo-port-rate-input mono"
                    :value="port.rate || ''"
                    aria-label="网口速率或介质"
                    placeholder="速率"
                    @input="emit('update-port', { portId: port.id, patch: { rate: $event.target.value }, commit: false })"
                    @change="emit('commit-history')"
                  />
                </div>
                <div class="topo-port-card-bottom">
                  <div class="topo-port-role-toggle" role="group" :aria-label="`设置网口 ${port.name} 为 WAN 或 LAN`">
                    <button
                      v-for="r in PORT_ROLE_OPTIONS"
                      :key="r.id"
                      type="button"
                      class="topo-port-role-btn mono"
                      :class="[`is-${r.id}`, { active: (port.role || '') === r.id }]"
                      :aria-pressed="(port.role || '') === r.id"
                      :title="(port.role || '') === r.id ? `点击取消 ${r.label} 标记` : `设为 ${r.label} 口`"
                      @click.stop="togglePortRole(port, r.id)"
                    >
                      {{ r.label }}
                    </button>
                  </div>
                  <select
                    class="topo-port-peer-select"
                    :aria-label="`网口 ${port.name} 对应连接设备`"
                    :value="currentPortTargetValue(port.id)"
                    @change="onPortTargetChange(port.id, $event.target.value)"
                  >
                    <option value="">— 空闲未连接 —</option>
                    <optgroup v-for="other in otherNodes" :key="other.id" :label="other.name">
                      <option
                        v-for="op in (other.ports || [])"
                        :key="`${other.id}|${op.id}`"
                        :value="`${other.id}|${op.id}`"
                      >
                        {{ other.name }} · {{ op.name }}{{ op.role ? ` [${op.role.toUpperCase()}]` : '' }}{{ op.rate ? ` (${op.rate})` : '' }}{{ isRemotePortOccupied(other.id, op.id, port.id) ? ' [已接]' : '' }}
                      </option>
                      <option :value="`${other.id}|`">
                        {{ other.name }}（整机接入）
                      </option>
                    </optgroup>
                  </select>
                </div>
              </div>
            </div>
            <p v-else class="topo-port-empty-tip">当前为简洁卡片（0 网口），点击 + 可为设备添加物理或虚拟网口面板。</p>

            <datalist id="topo-port-rate-presets">
              <option v-for="r in PORT_RATE_PRESETS" :key="r" :value="r" />
            </datalist>
          </section>

          <div class="topo-field">
            <label>设备图标</label>
            <div class="topo-icon-picker-row">
              <div class="topo-icon-preview" :style="nodeAccentStyle">
                <img v-if="selectedNode.icon" :src="routeImageUrl(selectedNode.icon)" alt="" width="24" height="24" />
                <component :is="resolveNodeIcon(selectedNode.type)" v-else :size="20" />
              </div>
              <div class="topo-icon-actions">
                <button type="button" class="btn btn-secondary btn-sm" @click="emit('pick-icon')">
                  <Images :size="14" />
                  <span>图标库选择</span>
                </button>
                <button
                  v-if="selectedNode.icon"
                  type="button"
                  class="btn btn-ghost btn-sm"
                  @click="emit('update-node', { icon: '' }, true)"
                >
                  恢复默认
                </button>
              </div>
            </div>
          </div>

          <div class="topo-field">
            <label>主题色</label>
            <div class="topo-color-swatches" role="radiogroup" aria-label="节点主题色">
              <button
                v-for="c in TOPOLOGY_COLORS"
                :key="c.id"
                type="button"
                class="topo-swatch"
                :class="{ active: (selectedNode.color || 'brand') === c.id }"
                :style="{ '--swatch': c.hex }"
                :title="c.label"
                :aria-label="c.label"
                :aria-checked="(selectedNode.color || 'brand') === c.id"
                role="radio"
                @click="emit('update-node', { color: c.id }, true)"
              />
            </div>
          </div>

          <div class="topo-field">
            <label for="topo-node-url">管理页链接（可选）</label>
            <input
              id="topo-node-url"
              type="url"
              maxlength="512"
              class="mono"
              :value="selectedNode.url || ''"
              placeholder="http://192.168.1.1 或 https://..."
              @input="emit('update-node', { url: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <div class="topo-field">
            <label for="topo-node-notes">备注信息</label>
            <textarea
              id="topo-node-notes"
              rows="3"
              maxlength="500"
              :value="selectedNode.notes || ''"
              placeholder="记录网口分配、拨号方式、账号提示或硬件规格…"
              @input="emit('update-node', { notes: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <div class="topo-action-bar">
            <button type="button" class="btn btn-secondary btn-sm" @click="emit('duplicate-node')">
              <Copy :size="14" />
              <span>复制节点</span>
            </button>
            <button type="button" class="btn btn-danger btn-sm" @click="emit('delete-selected')">
              <Trash2 :size="14" />
              <span>删除节点</span>
            </button>
          </div>
        </template>

        <!-- View-only Node Detail -->
        <template v-else>
          <div class="topo-view-hero" :style="nodeAccentStyle">
            <div class="topo-view-hero-icon">
              <img v-if="selectedNode.icon" :src="routeImageUrl(selectedNode.icon)" alt="" width="28" height="28" />
              <component :is="resolveNodeIcon(selectedNode.type)" v-else :size="24" />
            </div>
            <div class="topo-view-hero-text">
              <div class="topo-view-hero-head">
                <h3>{{ selectedNode.name }}</h3>
                <span v-if="selectedNode.type === 'vm'" class="topo-vm-badge">VM</span>
              </div>
              <p>{{ selectedNode.subtitle || nodeTypeLabel(selectedNode.type) }}</p>
            </div>
          </div>

          <!-- Port Mapping Table in Browse Mode -->
          <div v-if="nodePorts.length" class="topo-links-section">
            <div class="topo-ports-head">
              <span class="topo-section-label">网口接线对照表</span>
              <span class="topo-ports-stat mono">{{ linkedPortCount }}/{{ nodePorts.length }} 已插线</span>
            </div>
            <div class="topo-port-view-list">
              <button
                v-for="port in nodePorts"
                :key="port.id"
                type="button"
                class="topo-port-view-row"
                :class="{
                  linked: Boolean(portMappingMap.get(port.id)),
                  highlighted: isPortEdgeHighlighted(port.id)
                }"
                :disabled="!portMappingMap.get(port.id)"
                title="点击在画布上显示该网口的连线路径"
                @mouseenter="onPortRowEnter(port.id)"
                @mouseleave="emit('hover-edge', null)"
                @click="portMappingMap.get(port.id) && emit('trace-port', { nodeId: selectedNode.id, portId: port.id, keepInspector: true })"
              >
                <div class="topo-port-view-top">
                  <span class="topo-port-view-name mono">
                    <span
                      class="topo-port-dot"
                      :class="{ linked: Boolean(portMappingMap.get(port.id)) }"
                      :style="portDotStyle(port.id)"
                    />
                    {{ port.name }}
                    <span v-if="port.role" class="topo-port-role-badge mono" :class="`is-${port.role}`">
                      {{ port.role.toUpperCase() }}
                    </span>
                  </span>
                  <span v-if="port.rate" class="topo-port-rate-pill mono">{{ port.rate }}</span>
                </div>
                <div class="topo-port-view-peer">
                  <template v-if="portMappingMap.get(port.id)">
                    <span class="topo-link-dir">→</span>
                    <strong>{{ portMappingMap.get(port.id).peerNode.name }}</strong>
                    <span v-if="portMappingMap.get(port.id).peerPort" class="topo-link-tag mono">
                      {{ portMappingMap.get(port.id).peerPort.name }}
                    </span>
                  </template>
                  <span v-else class="topo-port-idle">空闲未接线</span>
                </div>
              </button>
            </div>
          </div>

          <dl class="topo-detail-list">
            <div class="topo-detail-item">
              <dt>设备类型</dt>
              <dd>{{ nodeTypeLabel(selectedNode.type) }}</dd>
            </div>
            <div v-if="selectedNode.ip" class="topo-detail-item">
              <dt>地址 / 标签</dt>
              <dd class="topo-copy-row">
                <code class="mono">{{ selectedNode.ip }}</code>
                <button type="button" class="topo-mini-btn" title="复制地址" @click="copyText(selectedNode.ip)">
                  <Copy :size="13" />
                </button>
              </dd>
            </div>
            <div v-if="selectedNode.url" class="topo-detail-item">
              <dt>管理入口</dt>
              <dd>
                <a :href="selectedNode.url" target="_blank" rel="noopener noreferrer" class="topo-ext-link">
                  <span class="mono">{{ selectedNode.url }}</span>
                  <ExternalLink :size="13" />
                </a>
              </dd>
            </div>
            <div v-if="selectedNode.notes" class="topo-detail-item">
              <dt>备注</dt>
              <dd class="topo-notes-text">{{ selectedNode.notes }}</dd>
            </div>
          </dl>

          <div v-if="connectedLinks.length" class="topo-links-section">
            <div class="topo-section-label">关联链路（{{ connectedLinks.length }}）</div>
            <div class="topo-link-list">
              <button
                v-for="item in connectedLinks"
                :key="item.edge.id"
                type="button"
                class="topo-link-row"
                @mouseenter="emit('hover-edge', item.edge.id)"
                @mouseleave="emit('hover-edge', null)"
                @click="emit('focus-node', item.peer.id)"
              >
                <span class="topo-link-dir">{{ item.direction === 'out' ? '→' : '←' }}</span>
                <span class="topo-link-peer">{{ item.peer.name }}</span>
                <span v-if="item.edge.label" class="topo-link-tag mono">{{ item.edge.label }}</span>
              </button>
            </div>
          </div>
        </template>
      </template>

      <!-- ==================== EDGE SELECTED ==================== -->
      <template v-else-if="selection?.kind === 'edge' && selectedEdge">
        <div class="topo-edge-summary">
          <span class="topo-edge-end">{{ edgeSourceDisplay }}</span>
          <ArrowRight :size="14" class="topo-edge-arrow" />
          <span class="topo-edge-end">{{ edgeTargetDisplay }}</span>
        </div>

        <template v-if="editMode">
          <div class="topo-field">
            <label for="topo-edge-label">连线标签（带宽 / 介质 / VLAN）</label>
            <input
              id="topo-edge-label"
              type="text"
              maxlength="48"
              :value="selectedEdge.label || ''"
              placeholder="例如：LAN1→eth0 · 2.5G"
              @input="emit('update-edge', { label: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <div v-if="edgeSourceNode?.ports?.length || edgeTargetNode?.ports?.length" class="topo-field-row">
            <div class="topo-field">
              <label for="topo-edge-src-iface">起点网口</label>
              <select
                id="topo-edge-src-iface"
                :value="selectedEdge.source_interface_id || ''"
                :disabled="!edgeSourceNode?.ports?.length"
                @change="emit('update-edge', { source_interface_id: $event.target.value }, true)"
              >
                <option value="">整机侧边锚点</option>
                <option v-for="p in (edgeSourceNode?.ports || [])" :key="p.id" :value="p.id">
                  {{ p.name }}{{ p.role ? ` [${p.role.toUpperCase()}]` : '' }}{{ p.rate ? ` (${p.rate})` : '' }}
                </option>
              </select>
            </div>
            <div class="topo-field">
              <label for="topo-edge-dst-iface">终点网口</label>
              <select
                id="topo-edge-dst-iface"
                :value="selectedEdge.target_interface_id || ''"
                :disabled="!edgeTargetNode?.ports?.length"
                @change="emit('update-edge', { target_interface_id: $event.target.value }, true)"
              >
                <option value="">整机侧边锚点</option>
                <option v-for="p in (edgeTargetNode?.ports || [])" :key="p.id" :value="p.id">
                  {{ p.name }}{{ p.role ? ` [${p.role.toUpperCase()}]` : '' }}{{ p.rate ? ` (${p.rate})` : '' }}
                </option>
              </select>
            </div>
          </div>

          <div class="topo-field">
            <label>线条路径样式</label>
            <div class="topo-segmented" role="radiogroup" aria-label="连线路径样式">
              <button
                v-for="st in TOPOLOGY_EDGE_STYLES"
                :key="st.id"
                type="button"
                class="topo-seg-btn"
                :class="{ active: (selectedEdge.style || 'orthogonal') === st.id }"
                @click="emit('update-edge', { style: st.id }, true)"
              >
                {{ st.label }}
              </button>
            </div>
          </div>

          <div v-if="!selectedEdge.source_interface_id || !selectedEdge.target_interface_id" class="topo-field-row">
            <div v-if="!selectedEdge.source_interface_id" class="topo-field">
              <label for="topo-edge-src-port">起点锚点</label>
              <select
                id="topo-edge-src-port"
                :value="selectedEdge.source_port || 'right'"
                @change="emit('update-edge', { source_port: $event.target.value }, true)"
              >
                <option value="top">上</option>
                <option value="right">右</option>
                <option value="bottom">下</option>
                <option value="left">左</option>
              </select>
            </div>
            <div v-if="!selectedEdge.target_interface_id" class="topo-field">
              <label for="topo-edge-dst-port">终点锚点</label>
              <select
                id="topo-edge-dst-port"
                :value="selectedEdge.target_port || 'left'"
                @change="emit('update-edge', { target_port: $event.target.value }, true)"
              >
                <option value="top">上</option>
                <option value="right">右</option>
                <option value="bottom">下</option>
                <option value="left">左</option>
              </select>
            </div>
          </div>

          <div class="topo-field">
            <label>连线颜色</label>
            <div class="topo-color-swatches" role="radiogroup" aria-label="连线颜色">
              <button
                v-for="c in TOPOLOGY_COLORS"
                :key="c.id"
                type="button"
                class="topo-swatch"
                :class="{ active: (selectedEdge.color || 'brand') === c.id }"
                :style="{ '--swatch': c.hex }"
                :title="c.label"
                :aria-label="c.label"
                @click="emit('update-edge', { color: c.id }, true)"
              />
            </div>
          </div>

          <div class="topo-toggle-list">
            <label class="topo-toggle">
              <input
                type="checkbox"
                :checked="Boolean(selectedEdge.dashed)"
                @change="emit('update-edge', { dashed: $event.target.checked }, true)"
              />
              <span>虚线样式（无线 / 隧道 / 逻辑连接）</span>
            </label>
            <label class="topo-toggle">
              <input
                type="checkbox"
                :checked="Boolean(selectedEdge.animated)"
                @change="emit('update-edge', { animated: $event.target.checked }, true)"
              />
              <span>数据流动光效动画</span>
            </label>
          </div>

          <div class="topo-action-bar">
            <button type="button" class="btn btn-secondary btn-sm" @click="emit('reverse-edge')">
              <ArrowLeftRight :size="14" />
              <span>反转方向</span>
            </button>
            <button type="button" class="btn btn-danger btn-sm" @click="emit('delete-selected')">
              <Trash2 :size="14" />
              <span>删除连线</span>
            </button>
          </div>
        </template>

        <template v-else>
          <dl class="topo-detail-list">
            <div class="topo-detail-item">
              <dt>标签</dt>
              <dd>{{ selectedEdge.label || '无标注' }}</dd>
            </div>
            <div class="topo-detail-item">
              <dt>线条类型</dt>
              <dd>{{ selectedEdge.dashed ? '虚线（无线 / 逻辑）' : '实线（物理链路）' }}</dd>
            </div>
          </dl>
        </template>
      </template>

      <!-- ==================== ZONE SELECTED ==================== -->
      <template v-else-if="selection?.kind === 'zone' && selectedZone">
        <template v-if="editMode">
          <div class="topo-field">
            <label for="topo-zone-title">区域分组名称</label>
            <input
              id="topo-zone-title"
              type="text"
              maxlength="64"
              :value="selectedZone.title"
              placeholder="例如：弱电箱 / PVE 宿主机 / 书房机柜"
              @input="emit('update-zone', { title: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>

          <div class="topo-field-row">
            <div class="topo-field">
              <label for="topo-zone-w">宽度 (px)</label>
              <input
                id="topo-zone-w"
                type="number"
                min="120"
                max="4000"
                step="20"
                class="mono"
                :value="Math.round(selectedZone.width)"
                @change="emit('update-zone', { width: Math.max(120, Number($event.target.value) || 360) }, true)"
              />
            </div>
            <div class="topo-field">
              <label for="topo-zone-h">高度 (px)</label>
              <input
                id="topo-zone-h"
                type="number"
                min="80"
                max="4000"
                step="20"
                class="mono"
                :value="Math.round(selectedZone.height)"
                @change="emit('update-zone', { height: Math.max(80, Number($event.target.value) || 220) }, true)"
              />
            </div>
          </div>

          <div class="topo-field">
            <label>区域色调</label>
            <div class="topo-color-swatches" role="radiogroup" aria-label="区域色调">
              <button
                v-for="c in TOPOLOGY_COLORS"
                :key="c.id"
                type="button"
                class="topo-swatch"
                :class="{ active: (selectedZone.color || 'brand') === c.id }"
                :style="{ '--swatch': c.hex }"
                :title="c.label"
                :aria-label="c.label"
                @click="emit('update-zone', { color: c.id }, true)"
              />
            </div>
          </div>

          <p class="topo-hint">提示：拖动区域框（标题栏或区域内空白处）会自动连带移动落在区域内部的全部设备；按住 Alt 拖动可仅移动区域框；拖动右下角可自由调整区域大小。</p>

          <div class="topo-action-bar">
            <button type="button" class="btn btn-danger btn-sm" @click="emit('delete-selected')">
              <Trash2 :size="14" />
              <span>删除区域</span>
            </button>
          </div>
        </template>

        <template v-else>
          <dl class="topo-detail-list">
            <div class="topo-detail-item">
              <dt>区域名称</dt>
              <dd>{{ selectedZone.title }}</dd>
            </div>
            <div class="topo-detail-item">
              <dt>区域范围</dt>
              <dd class="mono">{{ Math.round(selectedZone.width) }} × {{ Math.round(selectedZone.height) }} px</dd>
            </div>
          </dl>
        </template>
      </template>

      <!-- ==================== CANVAS SETTINGS (NO SELECTION) ==================== -->
      <template v-else-if="canvas">
        <div class="topo-canvas-stats">
          <div class="topo-stat-pill">
            <span class="mono">{{ canvas.nodes.length }}</span>
            <span>设备</span>
          </div>
          <div class="topo-stat-pill">
            <span class="mono">{{ canvas.edges.length }}</span>
            <span>连线</span>
          </div>
          <div class="topo-stat-pill">
            <span class="mono">{{ canvas.zones.length }}</span>
            <span>区域</span>
          </div>
        </div>

        <template v-if="editMode">
          <div class="topo-field">
            <label for="topo-canvas-name">画布名称</label>
            <input
              id="topo-canvas-name"
              type="text"
              maxlength="64"
              :value="canvas.name"
              placeholder="例如：我家网络 / 朋友家设计方案"
              @input="emit('update-canvas', { name: $event.target.value })"
              @blur="!$event.target.value.trim() && emit('update-canvas', { name: '未命名网络拓扑' }, true)"
              @change="emit('commit-history')"
            />
          </div>
          <div class="topo-field">
            <label for="topo-canvas-desc">方案说明</label>
            <textarea
              id="topo-canvas-desc"
              rows="3"
              maxlength="200"
              :value="canvas.description || ''"
              placeholder="简要记录这套拓扑的户型、带宽、设备清单或设计要点…"
              @input="emit('update-canvas', { description: $event.target.value })"
              @change="emit('commit-history')"
            />
          </div>
        </template>
        <template v-else>
          <dl class="topo-detail-list">
            <div class="topo-detail-item">
              <dt>当前方案</dt>
              <dd>{{ canvas.name }}</dd>
            </div>
            <div v-if="canvas.description" class="topo-detail-item">
              <dt>说明</dt>
              <dd class="topo-notes-text">{{ canvas.description }}</dd>
            </div>
          </dl>
        </template>

        <div class="topo-canvas-actions">
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('duplicate-canvas')">
            <Copy :size="14" />
            <span>复制为新方案</span>
          </button>
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('export-canvas')">
            <Download :size="14" />
            <span>导出 JSON</span>
          </button>
          <button type="button" class="btn btn-secondary btn-sm" @click="emit('import-canvas')">
            <Upload :size="14" />
            <span>导入 JSON</span>
          </button>
          <button
            v-if="editMode && canvasCount > 1"
            type="button"
            class="btn btn-danger btn-sm"
            @click="emit('delete-canvas')"
          >
            <Trash2 :size="14" />
            <span>删除当前画布</span>
          </button>
        </div>
      </template>
    </div>
  </aside>
</template>

<script setup>
import { computed } from 'vue'
import {
  AppWindow,
  ArrowLeftRight,
  ArrowRight,
  Box,
  Cloud,
  Copy,
  Cpu,
  Download,
  ExternalLink,
  GitFork,
  Globe,
  HardDrive,
  Images,
  Layers,
  Monitor,
  Network,
  Radio,
  Router,
  Server,
  Shield,
  Smartphone,
  Trash2,
  Upload,
  Wifi,
  X
} from 'lucide-vue-next'
import {
  MAX_PORTS_PER_NODE,
  PORT_RATE_PRESETS,
  PORT_ROLE_OPTIONS,
  TOPOLOGY_COLORS,
  TOPOLOGY_EDGE_STYLES,
  TOPOLOGY_NODE_TYPE_MAP,
  TOPOLOGY_NODE_TYPES,
  createDefaultPorts,
  getColorMeta
} from '@/api/topology'
import { copyText as copyToClipboard } from '@/api/clipboard'
import { routeImageUrl } from '@/api/icons'
import { useToast } from '@/composables/useToast'

const props = defineProps({
  canvas: { type: Object, default: null },
  canvasCount: { type: Number, default: 1 },
  selection: { type: Object, default: null },
  editMode: { type: Boolean, default: false },
  hoveredEdgeId: { type: String, default: null }
})

const emit = defineEmits([
  'close',
  'update-node',
  'update-edge',
  'update-zone',
  'update-canvas',
  'commit-history',
  'pick-icon',
  'duplicate-node',
  'reverse-edge',
  'delete-selected',
  'focus-node',
  'duplicate-canvas',
  'export-canvas',
  'import-canvas',
  'delete-canvas',
  'resize-ports',
  'reset-default-ports',
  'update-port',
  'connect-port',
  'hover-edge',
  'trace-port'
])

const toast = useToast()

const ICON_COMPONENTS = {
  AppWindow,
  Globe,
  Radio,
  Router,
  GitFork,
  Network,
  Wifi,
  Shield,
  HardDrive,
  Cpu,
  Server,
  Box,
  Cloud,
  Monitor,
  Smartphone,
  Layers
}

const selectedNode = computed(() => {
  if (props.selection?.kind !== 'node' || !props.canvas) return null
  return props.canvas.nodes.find(n => n.id === props.selection.id) || null
})

const selectedEdge = computed(() => {
  if (props.selection?.kind !== 'edge' || !props.canvas) return null
  return props.canvas.edges.find(e => e.id === props.selection.id) || null
})

const selectedZone = computed(() => {
  if (props.selection?.kind !== 'zone' || !props.canvas) return null
  return props.canvas.zones.find(z => z.id === props.selection.id) || null
})

const nodePorts = computed(() => Array.isArray(selectedNode.value?.ports) ? selectedNode.value.ports : [])

const hasDefaultPreset = computed(() => {
  if (!selectedNode.value) return false
  return createDefaultPorts(selectedNode.value.type).length > 0
})

const otherNodes = computed(() => {
  if (!selectedNode.value || !props.canvas) return []
  return props.canvas.nodes.filter(n => n.id !== selectedNode.value.id)
})

const portMappingMap = computed(() => {
  const map = new Map()
  if (!selectedNode.value || !props.canvas) return map
  const nodeMap = new Map(props.canvas.nodes.map(n => [n.id, n]))
  const nid = selectedNode.value.id
  for (const edge of props.canvas.edges) {
    if (edge.source === nid && edge.source_interface_id) {
      const peerNode = nodeMap.get(edge.target)
      if (!peerNode) continue
      const peerPort = (peerNode.ports || []).find(p => p.id === edge.target_interface_id) || null
      map.set(edge.source_interface_id, { edge, peerNode, peerPort })
    } else if (edge.target === nid && edge.target_interface_id) {
      const peerNode = nodeMap.get(edge.source)
      if (!peerNode) continue
      const peerPort = (peerNode.ports || []).find(p => p.id === edge.source_interface_id) || null
      map.set(edge.target_interface_id, { edge, peerNode, peerPort })
    }
  }
  return map
})

const linkedPortCount = computed(() => {
  let n = 0
  for (const p of nodePorts.value) {
    if (portMappingMap.value.has(p.id)) n++
  }
  return n
})

const panelKicker = computed(() => {
  if (selectedNode.value) return props.editMode ? '编辑设备与网口' : '设备详情'
  if (selectedEdge.value) return props.editMode ? '编辑连接链路' : '链路详情'
  if (selectedZone.value) return props.editMode ? '编辑区域分组' : '区域信息'
  return '画布方案'
})

const panelTitle = computed(() => {
  if (selectedNode.value) return selectedNode.value.name || '未命名节点'
  if (selectedEdge.value) return selectedEdge.value.label || '网络连接'
  if (selectedZone.value) return selectedZone.value.title || '区域分组'
  return props.canvas?.name || '网络拓扑'
})

const nodeAccentStyle = computed(() => {
  const color = getColorMeta(selectedNode.value?.color)
  return {
    '--accent-hex': color.hex,
    '--accent-soft': color.soft,
    '--accent-border': color.border
  }
})

const edgeSourceNode = computed(() => {
  if (!selectedEdge.value || !props.canvas) return null
  return props.canvas.nodes.find(n => n.id === selectedEdge.value.source) || null
})

const edgeTargetNode = computed(() => {
  if (!selectedEdge.value || !props.canvas) return null
  return props.canvas.nodes.find(n => n.id === selectedEdge.value.target) || null
})

const edgeSourceDisplay = computed(() => {
  const node = edgeSourceNode.value
  if (!node) return '未知节点'
  const iface = (node.ports || []).find(p => p.id === selectedEdge.value?.source_interface_id)
  return iface ? `${node.name} (${iface.name})` : node.name
})

const edgeTargetDisplay = computed(() => {
  const node = edgeTargetNode.value
  if (!node) return '未知节点'
  const iface = (node.ports || []).find(p => p.id === selectedEdge.value?.target_interface_id)
  return iface ? `${node.name} (${iface.name})` : node.name
})

const connectedLinks = computed(() => {
  if (!selectedNode.value || !props.canvas) return []
  const nodeMap = new Map(props.canvas.nodes.map(n => [n.id, n]))
  const out = []
  for (const edge of props.canvas.edges) {
    if (edge.source === selectedNode.value.id) {
      const peer = nodeMap.get(edge.target)
      if (peer) out.push({ edge, peer, direction: 'out' })
    } else if (edge.target === selectedNode.value.id) {
      const peer = nodeMap.get(edge.source)
      if (peer) out.push({ edge, peer, direction: 'in' })
    }
  }
  return out
})

function resolveNodeIcon(type) {
  const meta = TOPOLOGY_NODE_TYPE_MAP[type] || TOPOLOGY_NODE_TYPE_MAP.custom
  return ICON_COMPONENTS[meta.iconName] || Layers
}

function nodeTypeLabel(type) {
  return (TOPOLOGY_NODE_TYPE_MAP[type] || TOPOLOGY_NODE_TYPE_MAP.custom).label
}

function currentPortTargetValue(portId) {
  const mapping = portMappingMap.value.get(portId)
  if (!mapping) return ''
  return `${mapping.peerNode.id}|${mapping.peerPort?.id || ''}`
}

function isRemotePortOccupied(remoteNodeId, remotePortId, localPortId) {
  if (!props.canvas || !selectedNode.value) return false
  const localNodeId = selectedNode.value.id
  return props.canvas.edges.some(e => {
    const isSelfEdge =
      (e.source === localNodeId && e.source_interface_id === localPortId) ||
      (e.target === localNodeId && e.target_interface_id === localPortId)
    if (isSelfEdge) return false
    return (
      (e.source === remoteNodeId && e.source_interface_id === remotePortId) ||
      (e.target === remoteNodeId && e.target_interface_id === remotePortId)
    )
  })
}

function togglePortRole(port, roleId) {
  const nextRole = (port.role || '') === roleId ? '' : roleId
  emit('update-port', { portId: port.id, patch: { role: nextRole }, commit: true })
}

function onPortTargetChange(portId, rawValue) {
  if (!rawValue) {
    emit('connect-port', { portId, targetNodeId: '', targetPortId: '' })
    return
  }
  const [targetNodeId, targetPortId = ''] = rawValue.split('|')
  emit('connect-port', { portId, targetNodeId, targetPortId })
}

function portDotStyle(portId) {
  const mapping = portMappingMap.value.get(portId)
  if (!mapping) return {}
  const hex = getColorMeta(mapping.edge.color).hex
  return { '--dot-color': hex }
}

function isPortEdgeHighlighted(portId) {
  const mapping = portMappingMap.value.get(portId)
  return Boolean(mapping && props.hoveredEdgeId && mapping.edge.id === props.hoveredEdgeId)
}

function onPortRowEnter(portId) {
  const mapping = portMappingMap.value.get(portId)
  emit('hover-edge', mapping ? mapping.edge.id : null)
}

function onNodeTypeChange(nextType) {
  const meta = TOPOLOGY_NODE_TYPE_MAP[nextType]
  const patch = { type: nextType }
  if (meta && selectedNode.value && !selectedNode.value.color) {
    patch.color = meta.defaultColor
  }
  emit('update-node', patch, true)
}

function onInspectorEnterKey(event) {
  const tag = event.target?.tagName
  if (tag === 'INPUT' && !['checkbox', 'radio', 'button'].includes(event.target.type)) {
    event.preventDefault()
    event.target.blur()
  }
}

async function copyText(text) {
  try {
    await copyToClipboard(text)
    toast.success('已复制到剪贴板')
  } catch {
    toast.error('复制失败，请手动复制')
  }
}
</script>

<style scoped>
.topo-inspector {
  width: 320px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  background: var(--card-bg);
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  border-left: 1px solid var(--line);
  min-height: 0;
  z-index: 20;
}

.topo-inspector-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--line);
}

.topo-inspector-title-group {
  min-width: 0;
}

.topo-inspector-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.topo-inspector-kicker {
  display: block;
  font-size: 10.5px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.4px;
  color: var(--brand-light);
}

.topo-inspector-head h2 {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topo-vm-badge {
  font-family: var(--mono);
  font-size: 10px;
  font-weight: 700;
  padding: 1px 5px;
  border-radius: 5px;
  background: rgba(168, 85, 247, 0.18);
  border: 1px solid rgba(168, 85, 247, 0.42);
  color: #c084fc;
  flex-shrink: 0;
}

.theme-light .topo-vm-badge {
  color: #7e22ce;
}

.topo-icon-btn {
  width: 30px;
  height: 30px;
  border-radius: var(--radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  transition: var(--transition-smooth);
}
.topo-icon-btn:hover {
  background: rgba(148, 163, 184, 0.14);
  color: var(--ink);
}

.topo-inspector-body {
  flex: 1;
  overflow-y: auto;
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.topo-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.topo-field-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.topo-field label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--muted);
}

.topo-field input[type='text'],
.topo-field input[type='url'],
.topo-field input[type='number'],
.topo-field select,
.topo-field textarea {
  width: 100%;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 12.5px;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}

.topo-field input:focus,
.topo-field select:focus,
.topo-field textarea:focus {
  border-color: var(--brand);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.16);
}

.topo-field textarea {
  resize: vertical;
  min-height: 68px;
}

/* ==================== Ports & Wiring Section ==================== */
.topo-ports-section {
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding: 11px;
  border-radius: var(--radius-md);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-ports-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.topo-ports-stat {
  font-size: 11px;
  font-weight: 600;
  color: var(--brand-cyan);
}

.theme-light .topo-ports-stat,
.theme-light .topo-port-rate-input,
.theme-light .topo-port-rate-pill {
  color: #0e7490;
}

.topo-port-stepper-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.topo-stepper {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.topo-step-btn {
  width: 28px;
  height: 28px;
  border-radius: 7px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 15px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: var(--transition-smooth);
}

.topo-step-btn:hover:not(:disabled) {
  border-color: var(--brand);
  color: var(--brand-light);
}

.topo-step-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.topo-step-input {
  width: 48px;
  height: 28px;
  text-align: center;
  border-radius: 7px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 700;
}

.topo-port-editor-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
  max-height: 280px;
  overflow-y: auto;
  padding-right: 2px;
}

.topo-port-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px;
  border-radius: var(--radius-sm);
  background: var(--card-bg);
  border: 1px solid var(--line);
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.topo-port-card.highlighted {
  border-color: var(--brand);
  box-shadow: 0 0 0 2px rgba(99, 102, 241, 0.16);
}

.topo-port-card-top {
  display: grid;
  grid-template-columns: 8px minmax(0, 1fr) 82px;
  align-items: center;
  gap: 6px;
}

.topo-port-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--faint);
  opacity: 0.45;
  flex-shrink: 0;
}

.topo-port-dot.linked {
  background: var(--dot-color, var(--brand));
  opacity: 1;
  box-shadow: 0 0 7px var(--dot-color, var(--brand));
}

.topo-port-name-input {
  width: 100%;
  min-width: 0;
  padding: 5px 8px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 11.5px;
  font-weight: 600;
}

.topo-port-rate-input {
  width: 100%;
  min-width: 0;
  padding: 5px 6px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--brand-cyan);
  font-size: 11px;
}

.topo-port-card-bottom {
  display: flex;
  align-items: center;
  gap: 6px;
}

.topo-port-role-toggle {
  display: inline-flex;
  align-items: center;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  overflow: hidden;
  flex-shrink: 0;
}

.topo-port-role-btn {
  height: 26px;
  padding: 0 7px;
  font-size: 10px;
  font-weight: 700;
  color: var(--faint);
  transition: background-color 0.14s ease, color 0.14s ease;
}

.topo-port-role-btn + .topo-port-role-btn {
  border-left: 1px solid var(--line);
}

.topo-port-role-btn:hover {
  color: var(--ink);
  background: rgba(148, 163, 184, 0.12);
}

.topo-port-role-btn.is-wan.active {
  background: rgba(245, 158, 11, 0.22);
  color: #fbbf24;
}

.topo-port-role-btn.is-lan.active {
  background: rgba(16, 185, 129, 0.2);
  color: #34d399;
}

.theme-light .topo-port-role-btn.is-wan.active {
  background: rgba(245, 158, 11, 0.18);
  color: #b45309;
}

.theme-light .topo-port-role-btn.is-lan.active {
  background: rgba(16, 185, 129, 0.16);
  color: #047857;
}

.topo-port-peer-select {
  flex: 1;
  min-width: 0;
  padding: 5px 7px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 11.5px;
}

.topo-port-role-badge {
  font-size: 9.5px;
  font-weight: 700;
  padding: 0 5px;
  border-radius: 4px;
  line-height: 1.5;
}

.topo-port-role-badge.is-wan {
  background: rgba(245, 158, 11, 0.2);
  color: #fbbf24;
  border: 1px solid rgba(245, 158, 11, 0.35);
}

.topo-port-role-badge.is-lan {
  background: rgba(16, 185, 129, 0.18);
  color: #34d399;
  border: 1px solid rgba(16, 185, 129, 0.32);
}

.theme-light .topo-port-role-badge.is-wan {
  color: #b45309;
}

.theme-light .topo-port-role-badge.is-lan {
  color: #047857;
}

.topo-port-empty-tip {
  font-size: 11px;
  color: var(--faint);
  line-height: 1.45;
}

/* Browse-mode Port Table */
.topo-port-view-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.topo-port-view-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  text-align: left;
  transition: var(--transition-smooth);
}

.topo-port-view-row.linked:hover,
.topo-port-view-row.highlighted {
  border-color: var(--card-border-hover);
  background: var(--card-hover-bg);
}

.topo-port-view-row:disabled {
  cursor: default;
  opacity: 0.78;
}

.topo-port-view-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.topo-port-view-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
}

.topo-port-rate-pill {
  font-size: 10px;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: rgba(6, 182, 212, 0.14);
  color: var(--brand-cyan);
  font-weight: 600;
}

.topo-port-view-peer {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--ink-secondary);
}

.topo-port-view-peer strong {
  color: var(--ink);
  font-weight: 600;
}

.topo-port-idle {
  font-size: 11px;
  color: var(--faint);
}

.topo-icon-picker-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.topo-icon-preview {
  width: 42px;
  height: 42px;
  border-radius: 10px;
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  color: var(--accent-hex);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.topo-icon-preview img {
  object-fit: contain;
}

.topo-icon-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.topo-color-swatches {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.topo-swatch {
  width: 24px;
  height: 24px;
  border-radius: 999px;
  background: var(--swatch);
  border: 2px solid transparent;
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.25);
  transition: transform 0.15s ease, box-shadow 0.15s ease;
}

.topo-swatch:hover {
  transform: scale(1.1);
}

.topo-swatch.active {
  box-shadow: 0 0 0 2px var(--canvas), 0 0 0 4px var(--swatch);
  transform: scale(1.06);
}

.topo-segmented {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-seg-btn {
  padding: 6px 8px;
  font-size: 11.5px;
  font-weight: 500;
  border-radius: 6px;
  color: var(--muted);
  transition: var(--transition-smooth);
}

.topo-seg-btn:hover {
  color: var(--ink);
}

.topo-seg-btn.active {
  background: var(--brand);
  color: #ffffff;
  font-weight: 600;
}

.topo-toggle-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.topo-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--ink-secondary);
  cursor: pointer;
}

.topo-toggle input {
  width: 15px;
  height: 15px;
  accent-color: var(--brand);
}

.topo-action-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 8px;
  margin-top: 4px;
  border-top: 1px solid var(--line);
}

.topo-edge-summary {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.topo-edge-end {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topo-edge-arrow {
  color: var(--brand-light);
  flex-shrink: 0;
}

.topo-view-hero {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-radius: var(--radius-md);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
}

.topo-view-hero-icon {
  width: 44px;
  height: 44px;
  border-radius: 10px;
  background: var(--card-bg);
  color: var(--accent-hex);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.topo-view-hero-text {
  min-width: 0;
}

.topo-view-hero-head {
  display: flex;
  align-items: center;
  gap: 6px;
}

.topo-view-hero-text h3 {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ink);
  word-break: break-word;
}

.topo-view-hero-text p {
  font-size: 12px;
  color: var(--muted);
}

.topo-detail-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.topo-detail-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--line);
}

.topo-detail-item:last-child {
  border-bottom: none;
  padding-bottom: 0;
}

.topo-detail-item dt {
  font-size: 11px;
  font-weight: 600;
  color: var(--faint);
}

.topo-detail-item dd {
  font-size: 12.5px;
  color: var(--ink);
  word-break: break-word;
}

.topo-copy-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.topo-mini-btn {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-mini-btn:hover {
  color: var(--ink);
  border-color: var(--card-border-hover);
}

.topo-ext-link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--brand-light);
  word-break: break-all;
}
.topo-ext-link:hover {
  text-decoration: underline;
}

.topo-notes-text {
  white-space: pre-wrap;
  line-height: 1.55;
  color: var(--ink-secondary);
}

.topo-links-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.topo-section-label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--muted);
}

.topo-link-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.topo-link-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  color: var(--ink);
  font-size: 12px;
  text-align: left;
  transition: var(--transition-smooth);
}

.topo-link-row:hover {
  border-color: var(--card-border-hover);
  background: var(--card-hover-bg);
}

.topo-link-dir {
  color: var(--brand-light);
  font-weight: 700;
}

.topo-link-peer {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topo-link-tag {
  font-size: 10.5px;
  color: var(--muted);
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--card-bg);
  border: 1px solid var(--line);
}

.topo-canvas-stats {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}

.topo-stat-pill {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 10px 6px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

.topo-stat-pill span:first-child {
  font-size: 17px;
  font-weight: 700;
  color: var(--ink);
}

.topo-stat-pill span:last-child {
  font-size: 11px;
  color: var(--muted);
}

.topo-canvas-actions {
  display: grid;
  grid-template-columns: 1fr;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--line);
}

.topo-canvas-actions .btn {
  justify-content: flex-start;
}

.topo-hint {
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--muted);
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}

@media (max-width: 1320px) {
  .topo-inspector {
    width: 278px;
  }
}

@media (max-width: 1180px) {
  .topo-inspector {
    position: absolute;
    top: 0;
    right: 0;
    bottom: 0;
    width: min(312px, 88vw);
    box-shadow: -12px 0 32px rgba(0, 0, 0, 0.35);
    z-index: 35;
  }
}

@media (max-width: 1023px) {
  .topo-inspector {
    position: fixed;
    inset: auto 0 0 0;
    width: 100%;
    max-height: 62dvh;
    border-left: none;
    border-top: 1px solid var(--line);
    border-radius: 16px 16px 0 0;
    box-shadow: 0 -12px 32px rgba(0, 0, 0, 0.35);
    z-index: 40;
  }
}
</style>
