<template>
  <div class="routes-page" :class="{ 'animate-fade-in': !embedded }">
    <header v-if="!embedded" class="routes-heading">
      <div>
        <h1>反向代理</h1>
        <p class="routes-description">管理反代组、域名路由、来源 IP 防火墙与独立访问账户</p>
      </div>
      <div class="header-actions">
        <button class="btn btn-secondary" :disabled="loading || isSavingConfig" @click="reload">刷新</button>
        <button
          class="btn btn-secondary"
          :disabled="!gatewayConfig || isSavingConfig"
          @click="openHealthSettings"
        >
          健康检查
        </button>
        <button
          class="btn btn-secondary"
          :disabled="!proxyGroups.length || isSavingConfig"
          @click="openDiscovery"
        >
          发现服务
        </button>
        <button class="btn btn-secondary" :disabled="!gatewayConfig || isSavingConfig" @click="openGroup()">
          新建反代组
        </button>
        <button
          class="btn btn-primary"
          :disabled="!proxyGroups.length || isSavingConfig"
          @click="openRoute()"
        >
          <Plus :size="15" /> 新建反代服务
        </button>
      </div>
    </header>

    <RestartNotice />
    <p v-if="loadError" class="page-error" role="alert">{{ loadError }}</p>
    <p v-if="loading" role="status">正在读取反代配置…</p>

    <section class="proxy-live-summary" aria-labelledby="proxy-live-title">
      <h2 id="proxy-live-title" class="sr-only">反代实时汇总</h2>
      <p v-if="statusError" class="routes-description" role="status">实时数据暂不可用</p>
      <ProxyTrafficMetrics :sample="liveTraffic?.total" :sampled="liveTraffic?.sampled" />
    </section>

    <div class="filter-bar">
      <div class="chips-group" role="group" aria-label="筛选反代服务">
        <button
          type="button" class="chip-btn" :class="{ active: selectedGroup === 'ALL' }"
          :aria-pressed="selectedGroup === 'ALL'" @click="selectedGroup = 'ALL'"
        >
          全部路由 <span class="chip-count">{{ routes.length }}</span>
        </button>
        <button
          v-for="group in proxyGroups"
          :key="group.id"
          type="button"
          class="chip-btn"
          :class="{ active: selectedGroup === group.id }"
          :aria-pressed="selectedGroup === group.id"
          @click="selectedGroup = group.id"
        >
          {{ group.name }} <span class="chip-count">{{ getGroupCount(group.id) }}</span>
        </button>
        <button
          type="button"
          class="chip-btn"
          :class="{ active: selectedGroup === 'INACTIVE' }"
          :aria-pressed="selectedGroup === 'INACTIVE'"
          @click="selectedGroup = 'INACTIVE'"
        >
          已停用 <span class="chip-count">{{ routes.filter((route) => !route.enabled).length }}</span>
        </button>
      </div>
      <div class="filter-tools">
        <div class="search-box">
          <Search :size="14" /><input
            v-model="searchQuery"
            class="search-input"
            aria-label="搜索反代服务"
            placeholder="按名称、域名或上游搜索"
          />
        </div>
        <div v-if="embedded" class="header-actions routes-embedded-actions">
          <button
            type="button"
            class="btn btn-secondary icon-only-btn"
            aria-label="刷新"
            title="刷新"
            :disabled="loading || isSavingConfig"
            @click="reload"
          >
            <RefreshCw :size="14" />
          </button>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="!gatewayConfig || isSavingConfig"
            @click="openHealthSettings"
          >
            健康检查
          </button>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="!proxyGroups.length || isSavingConfig"
            @click="openDiscovery"
          >
            发现服务
          </button>
          <button type="button" class="btn btn-secondary" :disabled="!gatewayConfig || isSavingConfig" @click="openGroup()">
            新建反代组
          </button>
          <button
            type="button"
            class="btn btn-primary"
            :disabled="!proxyGroups.length || isSavingConfig"
            @click="openRoute()"
          >
            <Plus :size="15" /> 新建反代服务
          </button>
        </div>
      </div>
    </div>

    <section
      v-for="{ group, items } in groupedRoutes"
      :key="group.id"
      class="route-group"
      :class="{ collapsed: isGroupCollapsed(group.id) }"
      :data-group-id="group.id"
      :aria-labelledby="`route-group-title-${group.id}`"
    >
      <header class="route-group-header">
        <button
          type="button"
          class="route-group-toggle"
          :aria-label="`${isGroupCollapsed(group.id) ? '展开' : '收起'} ${group.name} 的路由`"
          :aria-expanded="!isGroupCollapsed(group.id)"
          :aria-controls="`route-group-body-${group.id}`"
          @click="toggleGroupCollapse(group.id)"
        >
          <ChevronDown :size="16" aria-hidden="true" :class="{ folded: isGroupCollapsed(group.id) }" />
          <span class="route-group-info">
            <span class="route-group-title">
              <strong :id="`route-group-title-${group.id}`">{{ group.name }}</strong>
              <span class="chip-count">{{ items.length }} 个服务</span>
            </span>
            <span class="route-group-meta">
              HTTP {{ group.http_port || '关闭' }} / HTTPS {{ group.https_port || '关闭' }} · {{ groupState(group) }}
              <span v-if="group.domain_suffix"> · {{ group.domain_suffix }}</span>
            </span>
          </span>
        </button>
        <div class="action-btn-group group-actions">
          <button class="btn btn-secondary btn-sm" :disabled="isSavingConfig" @click="openGroup(group)">编辑组</button>
          <button class="btn btn-ghost btn-sm" :disabled="isSavingConfig" @click="toggleGroup(group)">
            {{ group.enabled ? '停用组' : '启用组' }}
          </button>
          <button
            class="btn btn-ghost btn-sm text-bad"
            :disabled="isSavingConfig || getGroupCount(group.id) > 0"
            :aria-label="`删除反代组 ${group.name}`"
            title="先移走或删除组内路由，再删除此组"
            @click="deleteGroup(group)"
          >删除组</button>
        </div>
      </header>
      <div :id="`route-group-body-${group.id}`" v-show="!isGroupCollapsed(group.id)" class="route-group-body">
        <div class="routes-grid">
          <SpotlightCard
            v-for="route in items"
            :key="route.id || routeKey(route)"
            class="route-card"
            :class="{ inactive: !route.enabled, maintenance: route.enabled && route.maintenance }"
          >
            <div class="card-head">
              <div class="app-icon-wrap" :class="routeCategoryClass(route)">
                <img
                  v-if="route.image && !failedRouteImages.has(route.image)"
                  :key="route.image"
                  :src="routeImageUrl(route.image)"
                  width="32"
                  height="32"
                  alt=""
                  @error="failedRouteImages.add(route.image)"
                /><component :is="routeFallbackIcons[routeCategoryClass(route)] || Network" v-else :size="19" />
              </div>
              <div class="service-heading">
                <span class="service-name" :title="route.name || route.host">{{ route.name || route.host }}</span>
                <span class="service-group">所属组 {{ group.name }}</span>
              </div>
              <label class="switch"
                ><input
                  type="checkbox"
                  :checked="route.enabled"
                  :disabled="isSavingConfig"
                  :aria-label="`启用 ${route.name || route.host}`"
                  @change="toggleRoute(route, $event)" /><span class="switch-slider"
              /></label>
            </div>
            <div class="endpoint-info">
              <button
                type="button"
                class="info-row domain-row"
                :disabled="!accessURL(route)"
                :title="accessURL(route) || '此组尚未配置对应的访问端口'"
                :aria-label="accessURL(route) ? `复制访问地址 ${accessURL(route)}` : '访问端口未配置'"
                @click="copyURL(accessURL(route))"
              >
                <Globe :size="14" aria-hidden="true" /><span class="info-text mono-text domain-text">{{ accessURL(route) || route.host }}</span
                ><Copy :size="13" aria-hidden="true" />
              </button>
              <div class="info-row target-row">
                <ArrowRight :size="14" /><span class="info-text mono-text">{{ route.upstream }}</span>
              </div>
            </div>
            <div v-if="route.maintenance || route.firewall_id || route.auth.enabled || !accessURL(route)" class="feature-badges">
              <span v-if="route.maintenance" class="feature-badge maint"><Wrench :size="10" /> 维护中</span>
              <span v-if="!accessURL(route)" class="feature-badge protocol">
                {{ route.tls ? 'HTTPS' : 'HTTP' }} 端口未配置
              </span>
              <span v-if="route.firewall_id" class="feature-badge fw">{{ firewallName(route.firewall_id) }}</span>
              <span v-if="route.auth.enabled" class="feature-badge auth"><Key :size="10" /> 账号保护</span>
            </div>
            <div class="service-facts">
              <div class="service-fact">
                <HeartPulse :size="15" aria-hidden="true" /><span>健康状态</span>
                <button type="button" class="health-detail badge" :class="healthTone(route)" aria-haspopup="dialog"
                  :aria-label="`${routeHealth(route)}，查看 ${route.name || route.host} 的健康诊断`"
                  @click="showHealth(route)">{{ routeHealth(route) }}</button>
              </div>
              <div class="service-fact" :title="routeLiveTitle(route)">
                <BarChart3 :size="15" aria-hidden="true" /><span>流量（24h）</span>
                <div class="service-counts">
                  <span><ArrowUp :size="13" class="traffic-up" aria-hidden="true" /><span class="sr-only">上传</span>{{ routeBytes(route, 'upload_bytes') }}</span>
                  <span><ArrowDown :size="13" class="traffic-down" aria-hidden="true" /><span class="sr-only">下载</span>{{ routeBytes(route, 'download_bytes') }}</span>
                </div>
              </div>
              <div class="service-fact">
                <Users :size="15" aria-hidden="true" /><span>活跃连接</span>
                <strong class="service-active">{{ routeActive(route) }}</strong>
              </div>
            </div>
            <div class="card-actions">
              <span class="service-protocol">{{ route.tls ? 'HTTPS' : 'HTTP' }}</span>
              <div class="action-btn-group">
                <button
                  v-if="route.wol_mac"
                  type="button"
                  class="btn btn-ghost btn-sm"
                  :disabled="isSavingConfig || wakingRouteId === route.id"
                  :title="`向 ${route.wol_mac} 发送局域网唤醒魔术包`"
                  @click="wakeRoute(route)"
                >
                  <Power :size="13" /> {{ wakingRouteId === route.id ? '唤醒中…' : '唤醒' }}
                </button>
                <button
                  type="button"
                  class="btn btn-ghost btn-sm"
                  @click="openDiagnose(route)"
                >
                  <Activity :size="13" /> 诊断
                </button>
                <RouterLink class="btn btn-ghost btn-sm" :to="{ path: '/logs/traffic', query: { rule: route.id } }">查看流量</RouterLink>
                <button
                  v-if="route.enabled"
                  type="button"
                  class="btn btn-ghost btn-sm"
                  :class="{ 'text-warn': route.maintenance }"
                  :disabled="isSavingConfig"
                  :title="route.maintenance ? '结束维护模式并恢复正常转发' : '开启维护模式（返回 503 提示页并暂停告警）'"
                  @click="toggleMaintenance(route)"
                >
                  <Wrench :size="13" /> {{ route.maintenance ? '恢复' : '维护' }}
                </button>
                <button class="btn btn-ghost btn-sm" :disabled="isSavingConfig" @click="openRoute(route)">
                  <Edit3 :size="13" /> 编辑
                </button>
                <button
                  class="btn btn-ghost btn-sm text-bad"
                  :disabled="isSavingConfig"
                  :aria-label="`删除 ${route.name || route.host}`"
                  @click="deleteRoute(route)"
                >
                  <Trash2 :size="13" />
                </button>
              </div>
            </div>
          </SpotlightCard>
        </div>
        <p v-if="!items.length" class="group-empty">此组暂无反代服务</p>
      </div>
    </section>
    <div v-if="gatewayConfig && !groupedRoutes.length" class="empty-state">
      <AlertCircle :size="30" />
      <p>暂无匹配的反代服务</p>
    </div>

    <dialog
      ref="routeDialog"
      class="modal-dialog"
      aria-labelledby="route-title"
      @close="closeRoute"
      @cancel="blockBusyClose"
    >
      <div class="modal-header">
        <h2 id="route-title" class="modal-title">
          {{ originalRouteId == null ? '新建' : '编辑' }}反向代理路由
        </h2>
        <button
          class="close-modal-btn"
          aria-label="关闭"
          :disabled="isSavingConfig || imageBusy"
          @click="routeDialog.close()"
        >
          <X :size="18" />
        </button>
      </div>
      <form id="route-editor-form" class="modal-body" @submit.prevent="saveRoute">
        <p v-if="formError" ref="routeError" class="page-error" role="alert" tabindex="-1">{{ formError }}</p>
        <label class="form-group"
          >服务名称<input v-model="routeDraft.name" name="name" class="form-input" maxlength="100"
        /></label>
        <label class="form-group"
          >所属反代组<select v-model="routeDraft.group_id" name="group_id" class="form-select" required @change="changeRouteGroup">
            <option v-for="group in editSnapshot.config.groups" :key="group.id" :value="group.id">
              {{ group.name }}
            </option>
          </select></label
        >
        <label class="form-group"
          >{{ fullHost || !editSnapshot.config.groups.find(group => group.id === routeDraft.group_id)?.domain_suffix ? '访问域名' : '子域名前缀' }}<input
            v-model="routeDraft.host"
            name="host"
            class="form-input mono-text"
            required
            placeholder="完整域名，或本组的子域名前缀"
        /></label>
        <label v-if="editSnapshot.config.groups.find(group => group.id === routeDraft.group_id)?.domain_suffix" class="check-label">
          <input v-model="fullHost" name="full_host" type="checkbox" />填写完整域名（不自动补全后缀）
        </label>
        <p class="form-note">保存为 {{ resolvedHost || '—' }}</p>
        <label class="form-group"
          >上游地址<input
            v-model="routeDraft.upstream"
            name="upstream"
            class="form-input mono-text"
            required
            placeholder="http://192.168.1.10:8080 或 https://192.168.1.10:8006"
        /></label>
        <label v-if="routeDraftIsHTTPSUpstream" class="check-label">
          <input
            v-model="routeDraft.upstream_insecure_skip_verify"
            name="upstream_insecure_skip_verify"
            type="checkbox"
          />忽略上游自签证书（适用于 PVE / NAS 等内网 HTTPS）
        </label>
        <label class="form-group"
          >防火墙<select v-model="routeDraft.firewall_id" name="firewall_id" class="form-select">
            <option value="">不限制来源 IP</option>
            <option v-for="firewall in editSnapshot.config.firewalls" :key="firewall.id" :value="firewall.id">
              {{ firewall.name }}
            </option>
          </select></label
        >
        <div class="toggles-group">
          <label class="toggle-row">
            <span>启用此反代路由</span>
            <input v-model="routeDraft.enabled" name="enabled" type="checkbox" />
          </label>
          <label class="toggle-row">
            <span>使用 HTTPS 访问（需要匹配证书）</span>
            <input v-model="routeDraft.tls" name="tls" type="checkbox" />
          </label>
          <label class="toggle-row">
            <span>启用独立访问账户保护</span>
            <input v-model="routeDraft.auth.enabled" name="auth_enabled" type="checkbox" />
          </label>
          <label class="toggle-row">
            <span>维护模式（返回 503 维护页并暂停断线告警）</span>
            <input v-model="routeDraft.maintenance" name="maintenance" type="checkbox" />
          </label>
        </div>
        <label v-if="routeOpen && routeDraft.maintenance" class="form-group">
          维护提示说明（可选）
          <input
            v-model="routeDraft.maintenance_message"
            name="maintenance_message"
            class="form-input"
            maxlength="300"
            placeholder="例如：正在升级服务，预计 10 分钟后恢复"
          />
        </label>
        <fieldset v-if="routeOpen && routeDraft.auth.enabled" class="auth-fields">
          <label class="form-group"
            >访问用户名<input
              v-model="routeDraft.auth.username"
              name="auth_username"
              class="form-input"
              required
              autocomplete="off"
              maxlength="64"
          /></label>
          <SecretInput id="route-access-password" v-model="routePassword" name="route_password" secret-name="密码"
            :label="passwordRequired ? '设置访问密码' : '修改访问密码'"
            :required="passwordRequired" :maxlength="72"
            :placeholder="passwordRequired ? '12–72 字节' : '留空保留已配置密码'" />
          <label class="form-group"
            >验证失败上限<input
              v-model.number="routeDraft.auth.failure_limit"
              name="failure_limit"
              class="form-input"
              type="number"
              min="1"
              max="100"
              required
          /></label>
          <label class="form-group"
            >冻结时长 分钟<input
              v-model.number="freezeMinutes"
              name="freeze_minutes"
              class="form-input"
              type="number"
              min="1"
              max="10080"
              required
          /></label>
        </fieldset>
        <details class="advanced-section">
          <summary>高级转发与网络唤醒 (WOL)</summary>
          <div class="advanced-body">
            <div class="toggles-group">
              <label v-if="routeDraft.tls" class="toggle-row">
                <span>HTTP 访问自动跳转 HTTPS（308）</span>
                <input v-model="routeDraft.redirect_https" name="redirect_https" type="checkbox" />
              </label>
              <label class="toggle-row">
                <span>流式响应模式（SSE / AI 接口即时 Flush）</span>
                <input v-model="routeDraft.streaming_mode" name="streaming_mode" type="checkbox" />
              </label>
              <label class="toggle-row">
                <span>允许 iframe 嵌入（移除 X-Frame-Options）</span>
                <input v-model="routeDraft.allow_iframe" name="allow_iframe" type="checkbox" />
              </label>
            </div>
            <div class="form-row-2">
              <label class="form-group">
                响应头超时（秒，留空默认 60）
                <input
                  v-model.number="routeDraft.response_header_timeout_seconds"
                  name="response_header_timeout_seconds"
                  type="number"
                  class="form-input mono-text"
                  min="5"
                  max="3600"
                  placeholder="例如：300（留空则默认 60s，流式模式 600s）"
                />
              </label>
              <label class="form-group">
                自定义上游 Host 请求头（可选）
                <input
                  v-model="routeDraft.upstream_host"
                  name="upstream_host"
                  class="form-input mono-text"
                  maxlength="253"
                  placeholder="例如：internal.service.local"
                />
              </label>
            </div>
            <div class="form-row-2">
              <label class="form-group">
                Wake-on-LAN MAC 地址（可选）
                <input
                  v-model="routeDraft.wol_mac"
                  name="wol_mac"
                  class="form-input mono-text"
                  maxlength="32"
                  placeholder="AA:BB:CC:DD:EE:FF"
                />
              </label>
              <label class="form-group">
                WOL 广播地址（可选）
                <input
                  v-model="routeDraft.wol_broadcast"
                  name="wol_broadcast"
                  class="form-input mono-text"
                  maxlength="64"
                  placeholder="默认 255.255.255.255:9，如 192.168.1.255:9"
                />
              </label>
            </div>
          </div>
        </details>
        <RouteImagePicker v-if="routeOpen" v-model="routeDraft.image" @busy="imageBusy = $event" />
      </form>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" :disabled="isSavingConfig || imageBusy" @click="routeDialog.close()">
          取消
        </button>
        <button type="submit" class="btn btn-primary" form="route-editor-form" :disabled="isSavingConfig || imageBusy">
          {{ isSavingConfig ? '保存中…' : '保存路由' }}
        </button>
      </footer>
    </dialog>

    <dialog ref="groupDialog" class="modal-dialog" aria-labelledby="group-title" @cancel="blockBusyClose">
      <div class="modal-header">
        <h2 id="group-title" class="modal-title">{{ originalGroupId == null ? '新建' : '编辑' }}反代组</h2>
        <button
          class="close-modal-btn"
          aria-label="关闭"
          :disabled="isSavingConfig"
          @click="groupDialog.close()"
        >
          <X :size="18" />
        </button>
      </div>
      <form class="modal-body" @submit.prevent="saveGroup">
        <p v-if="formError" class="page-error" role="alert">{{ formError }}</p>
        <label class="form-group"
          >组名称<input
            v-model="groupDraft.name"
            name="name"
            class="form-input"
            required
            maxlength="100"
        /></label>
        <div class="form-row-2">
          <label class="form-group"
            >HTTP 端口<input
              v-model.number="groupDraft.http_port"
              name="http_port"
              type="number"
              class="form-input"
              min="0"
              max="65535"
              required /></label
          ><label class="form-group"
            >HTTPS 端口<input
              v-model.number="groupDraft.https_port"
              name="https_port"
              type="number"
              class="form-input"
              min="0"
              max="65535"
              required
          /></label>
        </div>
        <p class="form-note">端口为 0 时关闭对应协议。监听变更在重启后生效。</p>
        <label class="form-group"
          >域名后缀<input
            v-model="groupDraft.domain_suffix"
            name="domain_suffix"
            class="form-input"
            placeholder="example.com"
        /></label>
        <label class="form-group"
          >绑定 DDNS 组<select v-model="groupDraft.ddns_group_id" name="ddns_group_id" class="form-select">
            <option value="">不绑定</option>
            <option v-for="group in editSnapshot.config.ddns.groups" :key="group.id" :value="group.id">
              {{ group.name }} · {{ group.zone }}
            </option>
          </select></label
        >
        <label class="toggle-row"
          >启用此组<input v-model="groupDraft.enabled" name="enabled" type="checkbox"
        /></label>
        <div class="modal-footer">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="isSavingConfig"
            @click="groupDialog.close()"
          >
            取消</button
          ><button type="submit" class="btn btn-primary" :disabled="isSavingConfig">保存反代组</button>
        </div>
      </form>
    </dialog>

    <dialog ref="healthDialog" class="modal-dialog" aria-labelledby="health-title" @cancel="blockBusyClose">
      <div class="modal-header">
        <h2 id="health-title" class="modal-title">服务健康检查</h2>
        <button
          class="close-modal-btn"
          aria-label="关闭"
          :disabled="isSavingConfig"
          @click="healthDialog.close()"
        >
          <X :size="18" />
        </button>
      </div>
      <form class="modal-body" @submit.prevent="saveHealthSettings">
        <p v-if="formError" class="page-error" role="alert">{{ formError }}</p>
        <label class="toggle-row">
          <span>启用服务器上游检查</span>
          <input v-model="healthDraft.enabled" type="checkbox" name="enabled" />
        </label>
        <label class="form-group"
          >检查间隔 秒<input
            v-model.number="healthDraft.interval"
            name="interval"
            type="number"
            min="30"
            max="86400"
            class="form-input"
            required
        /></label>
        <div class="form-group">
          <span>反代不通通知延迟（秒）</span>
          <div class="delay-presets" role="group" aria-label="通知延迟快捷选项">
            <button
              v-for="preset in alertDelayPresets"
              :key="preset.value"
              type="button"
              class="delay-preset-btn"
              :class="{ active: Number(healthDraft.alert_delay_seconds || 0) === preset.value }"
              @click="healthDraft.alert_delay_seconds = preset.value"
            >
              {{ preset.label }}
            </button>
          </div>
          <input
            v-model.number="healthDraft.alert_delay_seconds"
            name="alert_delay_seconds"
            type="number"
            min="0"
            max="86400"
            step="1"
            class="form-input"
          />
          <p class="form-note">
            <template v-if="!(Number(healthDraft.alert_delay_seconds) > 0)">
              默认规则：连续 2 次健康探测失败后触发通知（约 1–2 个检查周期），恢复后再通知。
            </template>
            <template v-else-if="Number(healthDraft.alert_delay_seconds) < 30">
              请输入 0（默认规则）或 30–86400 之间的秒数。
            </template>
            <template v-else>
              持续不通满 {{ formatAlertDelay(Number(healthDraft.alert_delay_seconds)) }}（{{ Number(healthDraft.alert_delay_seconds) }} 秒）后的下一次探测触发通知；期间恢复自动重置计时。
            </template>
          </p>
          <p
            v-if="Number(healthDraft.alert_delay_seconds) >= 30 && Number(healthDraft.interval) > Number(healthDraft.alert_delay_seconds)"
            class="form-note delay-warn-note"
          >
            当前检查间隔为 {{ healthDraft.interval }} 秒，实际触发不会早于下一次探测。
          </p>
        </div>
        <div class="modal-footer">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="isSavingConfig"
            @click="healthDialog.close()"
          >
            取消
          </button>
          <button type="submit" class="btn btn-primary" :disabled="isSavingConfig">
            {{ isSavingConfig ? '保存中…' : '保存检查设置' }}
          </button>
        </div>
      </form>
    </dialog>
    <dialog ref="healthDetailDialog" class="modal-dialog" aria-labelledby="health-detail-title">
      <div class="modal-header">
        <h2 id="health-detail-title" class="modal-title">上游健康诊断</h2>
        <button aria-label="关闭" class="close-modal-btn" @click="healthDetailDialog.close()">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <div class="health-diagnostic-card">
          <div class="diagnostic-header">
            <span class="diagnostic-badge" :class="healthDetail?.healthy ? 'status-ok' : 'status-bad'">
              {{ healthDetail?.label || '等待检测' }}
            </span>
            <span v-if="healthDetail?.duration_ms" class="diagnostic-latency mono-text">
              {{ healthDetail.duration_ms }} ms
            </span>
          </div>
          <p v-if="healthDetail?.message" class="diagnostic-msg">{{ healthDetail.message }}</p>
          <div v-if="healthDetail?.checked_at" class="diagnostic-meta">
            <span>最近检查：{{ new Date(healthDetail.checked_at).toLocaleString() }}</span>
            <span v-if="healthDetail.status">HTTP {{ healthDetail.status }}</span>
          </div>
        </div>
      </div>
      <div class="modal-footer">
        <button type="button" class="btn btn-secondary" @click="healthDetailDialog.close()">关闭</button>
      </div>
    </dialog>
    <dialog ref="diagnoseDialog" class="modal-dialog diagnose-dialog" aria-labelledby="route-diagnose-title">
      <div class="modal-header">
        <div>
          <h2 id="route-diagnose-title" class="modal-title">
            反代一键诊断{{ diagnosingRoute ? ` · ${diagnosingRoute.name || diagnosingRoute.host}` : '' }}
          </h2>
          <p v-if="diagnoseResult" class="form-note mono-text">
            {{ diagnoseResult.host }} → {{ diagnoseResult.upstream }}（来访 IP: {{ diagnoseResult.client_ip || '—' }}）
          </p>
        </div>
        <button aria-label="关闭" class="close-modal-btn" @click="diagnoseDialog.close()">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <p v-if="diagnoseLoading" class="form-note" role="status">正在依次检测 DNS 解析、TLS 证书、上游连通性与防火墙策略…</p>
        <p v-else-if="diagnoseError" class="page-error" role="alert">{{ diagnoseError }}</p>
        <div v-else-if="diagnoseResult" class="diagnose-steps">
          <div v-for="step in diagnoseResult.steps" :key="step.id" class="diagnose-step" :class="`is-${step.status}`">
            <div class="diagnose-step-head">
              <strong>{{ step.title }}</strong>
              <span class="diagnostic-badge" :class="step.status === 'ok' ? 'status-ok' : step.status === 'warn' ? 'status-warn' : 'status-bad'">
                {{ step.status === 'ok' ? '通过' : step.status === 'warn' ? '注意' : '异常' }}
              </span>
            </div>
            <p class="diagnose-detail">{{ step.detail }}</p>
            <p v-if="step.suggestion" class="diagnose-suggestion">建议：{{ step.suggestion }}</p>
          </div>
        </div>
      </div>
      <div class="modal-footer">
        <button type="button" class="btn btn-secondary" @click="diagnoseDialog.close()">关闭</button>
        <button
          v-if="diagnosingRoute"
          type="button"
          class="btn btn-primary"
          :disabled="diagnoseLoading"
          @click="runDiagnose(diagnosingRoute)"
        >
          {{ diagnoseLoading ? '诊断中…' : '重新诊断' }}
        </button>
      </div>
    </dialog>
    <dialog
      ref="discoveryDialog"
      class="modal-dialog"
      aria-labelledby="discovery-title"
      @close="discoveryOpen = false"
      @cancel="blockBusyClose"
    >
      <div class="modal-header">
        <h2 id="discovery-title" class="modal-title">发现内网服务</h2>
        <button
          aria-label="关闭"
          class="close-modal-btn"
          :disabled="isSavingConfig"
          @click="discoveryDialog.close()"
        >
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <ServiceDiscovery v-if="discoveryOpen" :snapshot="editSnapshot" @saved="discoverySaved" />
      </div>
    </dialog>
  </div>
</template>

<script setup>
import { newID } from '@/api/ids'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  AlertCircle,
  ArrowRight,
  ArrowUp,
  ArrowDown,
  BarChart3,
  Code2,
  Download,
  Images,
  Power,
  Server,
  Shield,
  Tv,
  HeartPulse, Users,
  ChevronDown,
  Copy,
  Edit3,
  Globe,
  Key,
  Network,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  Wrench,
  X
} from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import SecretInput from '@/components/SecretInput.vue'
import RestartNotice from '@/components/RestartNotice.vue'
import RouteImagePicker from '@/components/RouteImagePicker.vue'
import ProxyTrafficMetrics from '@/components/ProxyTrafficMetrics.vue'
import { routeImageUrl } from '@/api/icons'
import ServiceDiscovery from '@/components/ServiceDiscovery.vue'
import { formatByteRate, formatBytes } from '@/api/reports'
import { copyText } from '@/api/clipboard'
import { adminApi } from '@/api/admin'
import { defaultRouteTLS, replaceConfigItem, routeAccessURL, routeHost, routeKey, routeUsesFullHost } from '@/api/configuration'
import { useGatewayStatus, useStatusPolling } from '@/composables/useGatewayStatus'
import { useToast } from '@/composables/useToast'

const props = defineProps({ embedded: { type: Boolean, default: false } })
const {
  gatewayConfig,
  gatewayConfigSnapshot,
  gatewayStatus,
  statusError,
  isSavingConfig,
  refreshConfig,
  refreshStatus,
  saveConfig
} = useGatewayStatus()
const toast = useToast()
const currentRoute = useRoute()
const router = useRouter()
const routes = computed(() => gatewayConfig.value?.routes ?? [])
const failedRouteImages = ref(new Set())
const proxyGroups = computed(() => gatewayConfig.value?.groups ?? [])
const liveTraffic = computed(() => statusError.value ? null : gatewayStatus.value?.proxy_traffic)
const idleTraffic = { upload_bytes_per_second: 0, download_bytes_per_second: 0, active: 0 }
const traffic24h = shallowRef(null)
const selectedGroup = ref('ALL')
const searchQuery = ref('')
const loading = ref(false)
const loadError = ref('')
const health = ref(null)
const healthDetail = ref(null)
const controller = new AbortController()
const editSnapshot = shallowRef({ config: { groups: [], firewalls: [], ddns: { groups: [] } } })
const formError = ref('')
const routeDialog = ref(null)
const groupDialog = ref(null)
const healthDialog = ref(null)
const healthDetailDialog = ref(null)
const diagnoseDialog = ref(null)
const discoveryDialog = ref(null)
const diagnosingRoute = ref(null)
const diagnoseResult = ref(null)
const diagnoseLoading = ref(false)
const diagnoseError = ref('')
const wakingRouteId = ref('')
let wolPollTimer = null
const routeOpen = ref(false)
const discoveryOpen = ref(false)
const originalRouteId = ref(null)
const originalGroupId = ref(null)
const originalRoute = ref(null)
const routeDraft = ref({ auth: {} })
const groupDraft = ref({})
const healthDraft = ref({})
const routePassword = ref('')
const fullHost = ref(false)
const freezeMinutes = ref(60)
const imageBusy = ref(false)
const routeError = ref(null)
const filteredRoutes = computed(() =>
  routes.value.filter((route) => {
    if (selectedGroup.value === 'INACTIVE' && route.enabled) return false
    if (!['ALL', 'INACTIVE'].includes(selectedGroup.value) && route.group_id !== selectedGroup.value)
      return false
    const query = searchQuery.value.trim().toLowerCase()
    return [route.name, route.host, route.upstream, accessURL(route)].some((value) =>
      (value || '').toLowerCase().includes(query)
    )
  })
)
const groupedRoutes = computed(() => proxyGroups.value
  .filter(group => ['ALL', 'INACTIVE'].includes(selectedGroup.value) || group.id === selectedGroup.value)
  .map(group => ({ group, items: filteredRoutes.value.filter(route => route.group_id === group.id) }))
  .filter(section => section.items.length || (!searchQuery.value.trim() && selectedGroup.value !== 'INACTIVE')))
const GROUP_COLLAPSE_KEY = 'gatehome_route_collapsed_groups'
const collapsedGroups = ref(loadCollapsedGroups())
function loadCollapsedGroups() {
  try {
    const saved = JSON.parse(localStorage.getItem(GROUP_COLLAPSE_KEY) || '[]')
    return new Set(Array.isArray(saved) ? saved : [])
  } catch { return new Set() }
}
function saveCollapsedGroups() {
  try { localStorage.setItem(GROUP_COLLAPSE_KEY, JSON.stringify([...collapsedGroups.value])) } catch {}
}
function isGroupCollapsed(id) {
  return collapsedGroups.value.has(id)
}
function toggleGroupCollapse(id) {
  if (collapsedGroups.value.has(id)) collapsedGroups.value.delete(id)
  else collapsedGroups.value.add(id)
  saveCollapsedGroups()
}
watch([searchQuery, selectedGroup], () => {
  for (const { group } of groupedRoutes.value) collapsedGroups.value.delete(group.id)
  saveCollapsedGroups()
})
const resolvedHost = computed(() =>
  routeHost(
    routeDraft.value.host || '',
    editSnapshot.value.config.groups.find((group) => group.id === routeDraft.value.group_id),
    fullHost.value
  )
)
const routeDraftIsHTTPSUpstream = computed(() =>
  /^https:\/\//i.test((routeDraft.value?.upstream || '').trim())
)
const passwordRequired = computed(() => {
  const previous = originalRoute.value
  return (
    !previous ||
    !editSnapshot.value.route_passwords_configured?.[routeKey(previous)] ||
    routeKey(previous) !== `${routeDraft.value.group_id}/${resolvedHost.value}` ||
    previous.auth.username !== routeDraft.value.auth.username
  )
})

function getGroupCount(id) {
  return routes.value.filter((route) => route.group_id === id).length
}
function accessURL(route) {
  return routeAccessURL(route, proxyGroups.value.find(group => group.id === route.group_id))
}
function firewallName(id) {
  return gatewayConfig.value?.firewalls.find((firewall) => firewall.id === id)?.name || id
}
function groupState(group) {
  if (!gatewayStatus.value) return '正在读取监听状态'
  const running = gatewayStatus.value?.listeners?.find((item) => item.id === group.id && item.enabled)
  if (!group.enabled) return running ? '停用待重启' : '已停用'
  if (!running) return '启用待重启'
  return running.http_port === group.http_port && running.https_port === group.https_port
    ? '正在监听'
    : '端口修改待重启'
}
function routeHealth(route) {
  if (!route.enabled) return '路由已停用'
  if (!proxyGroups.value.find((group) => group.id === route.group_id)?.enabled) return '反代组已停用'
  if (route.maintenance) return '维护中'
  const result = health.value?.routes?.[route.id]
  return result ? `${result.label}${result.healthy ? ` · ${result.duration_ms} ms` : ''}` : '等待上游探测'
}
function healthTone(route) {
  const result = health.value?.routes?.[route.id]
  if (!route.enabled || !proxyGroups.value.find(group => group.id === route.group_id)?.enabled)
    return 'badge-neutral'
  if (route.maintenance) return 'badge-warn'
  if (!result?.checked_at || result.state === 'disabled')
    return 'badge-neutral'
  return result.healthy ? 'badge-ok' : 'badge-bad'
}
function routeBytes(route, field) {
  return traffic24h.value ? formatBytes(traffic24h.value.get(route.id)?.[field] ?? 0) : '—'
}
function routeActive(route) {
  if (!liveTraffic.value) return '—'
  return (liveTraffic.value.routes?.[route.id || routeKey(route)]?.active ?? 0).toLocaleString()
}
function routeLiveTitle(route) {
  const sample = liveTraffic.value?.routes[route.id || routeKey(route)] ?? idleTraffic
  return liveTraffic.value?.sampled
    ? `实时上传 ${formatByteRate(sample.upload_bytes_per_second)} · 下载 ${formatByteRate(sample.download_bytes_per_second)} · 活跃连接 ${sample.active}`
    : '实时流量采样尚不可用'
}
async function refreshTraffic() {
  try {
    const report = await adminApi.traffic({ hours: 24 }, controller.signal)
    if (controller.signal.aborted) return
    traffic24h.value = report.storage_error ? null : new Map(report.rules.map(item => [item.id, item]))
  } catch (err) {
    if (!controller.signal.aborted && err?.name !== 'AbortError') {
      traffic24h.value = null
    }
  }
}
async function refreshHealth() {
  try {
    const value = await adminApi.serviceHealth(controller.signal)
    if (!controller.signal.aborted) health.value = value
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) loadError.value = err.message
  }
}
async function reload() {
  if (loading.value || isSavingConfig.value) return
  failedRouteImages.value.clear()
  loading.value = true
  loadError.value = ''
  try {
    await Promise.all([refreshConfig(controller.signal), refreshStatus(controller.signal), refreshHealth(), refreshTraffic()])
  } catch (err) {
    if (!controller.signal.aborted) loadError.value = err.message
  } finally {
    loading.value = false
  }
}
function beginEdit() {
  editSnapshot.value = structuredClone(gatewayConfigSnapshot.value)
  formError.value = ''
}
function openRoute(route) {
  beginEdit()
  originalRouteId.value = route ? route.id || routeKey(route) : null
  originalRoute.value = route ? structuredClone(route) : null
  routeDraft.value = route
    ? structuredClone(route)
    : {
        id: newID(),
        name: '',
        group_id: proxyGroups.value.some((group) => group.id === selectedGroup.value)
          ? selectedGroup.value
          : proxyGroups.value[0].id,
        host: '',
        upstream: '',
        upstream_insecure_skip_verify: false,
        upstream_host: '',
        redirect_https: false,
        streaming_mode: false,
        response_header_timeout_seconds: '',
        allow_iframe: false,
        wol_mac: '',
        wol_broadcast: '',
        tls: false,
        enabled: true,
        firewall_id: '',
        image: '',
        maintenance: false,
        maintenance_message: '',
        auth: { enabled: false, username: '', failure_limit: 5, freeze_seconds: 3600 }
      }
  routeDraft.value.upstream_insecure_skip_verify = Boolean(routeDraft.value.upstream_insecure_skip_verify)
  routeDraft.value.upstream_host = routeDraft.value.upstream_host || ''
  routeDraft.value.redirect_https = Boolean(routeDraft.value.redirect_https)
  routeDraft.value.streaming_mode = Boolean(routeDraft.value.streaming_mode)
  routeDraft.value.response_header_timeout_seconds = routeDraft.value.response_header_timeout_seconds || ''
  routeDraft.value.allow_iframe = Boolean(routeDraft.value.allow_iframe)
  routeDraft.value.wol_mac = routeDraft.value.wol_mac || ''
  routeDraft.value.wol_broadcast = routeDraft.value.wol_broadcast || ''
  routeDraft.value.maintenance = Boolean(routeDraft.value.maintenance)
  routeDraft.value.maintenance_message = routeDraft.value.maintenance_message || ''
  routeDraft.value.auth = {
    ...routeDraft.value.auth,
    failure_limit: routeDraft.value.auth.failure_limit || 5
  }
  fullHost.value = routeUsesFullHost(route?.host, proxyGroups.value.find((group) => group.id === routeDraft.value.group_id))
  if (!route) routeDraft.value.tls = defaultRouteTLS(proxyGroups.value.find((group) => group.id === routeDraft.value.group_id))
  freezeMinutes.value = (routeDraft.value.auth.freeze_seconds || 3600) / 60
  routePassword.value = ''
  imageBusy.value = false
  routeOpen.value = true
  nextTick(() => routeDialog.value.showModal())
}
function closeRoute() {
  routeOpen.value = false
  routePassword.value = ''
  imageBusy.value = false
}
function blockBusyClose(event) {
  if (isSavingConfig.value || imageBusy.value) event.preventDefault()
}
async function saved(message) {
  toast.success(message)
  try {
    await refreshStatus(controller.signal)
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401)
      toast.warn('配置已保存，监听状态刷新失败，请稍后刷新')
  }
  refreshHealth()
}
async function saveRoute() {
  if (isSavingConfig.value || imageBusy.value) return
  formError.value = ''
  try {
    const record = {
      ...routeDraft.value,
      host: resolvedHost.value,
      name: routeDraft.value.name.trim(),
      upstream: routeDraft.value.upstream.trim(),
      upstream_insecure_skip_verify:
        /^https:\/\//i.test(routeDraft.value.upstream.trim()) &&
        Boolean(routeDraft.value.upstream_insecure_skip_verify),
      upstream_host: (routeDraft.value.upstream_host || '').trim(),
      redirect_https: Boolean(routeDraft.value.tls) && Boolean(routeDraft.value.redirect_https),
      streaming_mode: Boolean(routeDraft.value.streaming_mode),
      response_header_timeout_seconds: Number(routeDraft.value.response_header_timeout_seconds) || 0,
      allow_iframe: Boolean(routeDraft.value.allow_iframe),
      wol_mac: (routeDraft.value.wol_mac || '').trim(),
      wol_broadcast: (routeDraft.value.wol_broadcast || '').trim(),
      maintenance: Boolean(routeDraft.value.maintenance),
      maintenance_message: (routeDraft.value.maintenance_message || '').trim(),
      auth: { ...routeDraft.value.auth, freeze_seconds: Number(freezeMinutes.value) * 60 }
    }
    const credentials = {}
    if (record.auth.enabled) {
      if (passwordRequired.value && !routePassword.value)
        throw new Error('域名、所属组或访问账号变化后，请重新设置独立访问密码')
      if (routePassword.value) credentials.route_passwords = { [routeKey(record)]: routePassword.value }
    }
    await saveConfig(
      editSnapshot.value,
      replaceConfigItem(editSnapshot.value, 'routes', record, originalRouteId.value),
      credentials
    )
    if (record.image) failedRouteImages.value.delete(record.image)
    if (originalRoute.value?.image) failedRouteImages.value.delete(originalRoute.value.image)
    routeDialog.value.close()
    await saved('反代路由已保存')
  } catch (err) {
    formError.value = err.message
    await nextTick()
    routeError.value?.focus()
  }
}
function openGroup(group) {
  beginEdit()
  originalGroupId.value = group?.id ?? null
  groupDraft.value = group
    ? structuredClone(group)
    : {
        id: newID(),
        name: '',
        http_port: 0,
        https_port: 0,
        enabled: true,
        domain_suffix: '',
        ddns_group_id: ''
      }
  nextTick(() => groupDialog.value.showModal())
}
async function saveGroup() {
  if (isSavingConfig.value) return
  try {
    const record = {
      ...groupDraft.value,
      name: groupDraft.value.name.trim(),
      domain_suffix: (groupDraft.value.domain_suffix || '').trim().toLowerCase()
    }
    await saveConfig(
      editSnapshot.value,
      replaceConfigItem(editSnapshot.value, 'groups', record, originalGroupId.value)
    )
    groupDialog.value.close()
    await saved('反代组已保存，监听变化在重启后生效')
  } catch (err) {
    formError.value = err.message
  }
}
async function changeItem(collection, record, remove = false) {
  if (isSavingConfig.value) return
  const snapshot = structuredClone(gatewayConfigSnapshot.value)
  try {
    const id = record.id || routeKey(record)
    const config = remove
      ? {
          ...snapshot.config,
          [collection]: snapshot.config[collection].filter((item) => (item.id || routeKey(item)) !== id)
        }
      : replaceConfigItem(snapshot, collection, { ...record, enabled: !record.enabled }, id)
    await saveConfig(snapshot, config)
    if (remove && selectedGroup.value === id) selectedGroup.value = 'ALL'
    await saved('配置已保存')
  } catch (err) {
    toast.error(err.message)
  }
}
function toggleRoute(route, event) {
  event.target.checked = route.enabled
  return changeItem('routes', route)
}
async function toggleMaintenance(route) {
  if (isSavingConfig.value) return
  const snap = structuredClone(gatewayConfigSnapshot.value)
  const id = route.id || routeKey(route)
  const nextMaintenance = !route.maintenance
  try {
    await saveConfig(snap, replaceConfigItem(snap, 'routes', { ...route, maintenance: nextMaintenance }, id))
    await saved(
      nextMaintenance
        ? `已开启「${route.name || route.host}」维护模式`
        : `已结束「${route.name || route.host}」维护模式`
    )
  } catch (err) {
    toast.error(err.message)
  }
}
function toggleGroup(group) {
  return changeItem('groups', group)
}
function deleteRoute(route) {
  if (confirm(`删除反代路由「${route.name || route.host}」？`)) return changeItem('routes', route, true)
}
function deleteGroup(group) {
  if (confirm(`删除反代组「${group.name}」？`)) return changeItem('groups', group, true)
}
async function copyURL(url) {
  try {
    await copyText(url)
    toast.success('访问地址已复制')
  } catch {
    toast.error('复制失败，请手动复制访问地址')
  }
}
function showHealth(route) {
  healthDetail.value = health.value?.routes?.[route.id] ?? null
  healthDetailDialog.value.showModal()
}
async function openDiagnose(route) {
  diagnosingRoute.value = route
  diagnoseDialog.value.showModal()
  await runDiagnose(route)
}
async function runDiagnose(route) {
  if (!route?.id) return
  diagnoseLoading.value = true
  diagnoseError.value = ''
  diagnoseResult.value = null
  try {
    diagnoseResult.value = await adminApi.diagnoseRoute(route.id)
  } catch (err) {
    diagnoseError.value = err.message || '诊断执行失败'
  } finally {
    diagnoseLoading.value = false
  }
}
async function wakeRoute(route) {
  if (!route?.id || wakingRouteId.value === route.id) return
  wakingRouteId.value = route.id
  clearInterval(wolPollTimer)
  try {
    const res = await adminApi.wakeRoute(route.id)
    toast.success(res.message || `已向 ${route.wol_mac} 发送唤醒魔术包`)
    let attempts = 0
    wolPollTimer = setInterval(async () => {
      attempts += 1
      await refreshHealth()
      const currentHealth = health.value?.routes?.[route.id]
      if (currentHealth?.healthy) {
        clearInterval(wolPollTimer)
        wolPollTimer = null
        wakingRouteId.value = ''
        toast.success(`「${route.name || route.host}」已唤醒并上线`)
        return
      }
      if (attempts >= 10) {
        clearInterval(wolPollTimer)
        wolPollTimer = null
        wakingRouteId.value = ''
      }
    }, 3000)
  } catch (err) {
    wakingRouteId.value = ''
    toast.error(err.message || '发送唤醒包失败')
  }
}
const alertDelayPresets = [
  { label: '默认 (连续 2 次)', value: 0 },
  { label: '2 分钟', value: 120 },
  { label: '5 分钟', value: 300 },
  { label: '10 分钟', value: 600 },
  { label: '30 分钟', value: 1800 }
]
function formatAlertDelay(seconds) {
  const s = Math.max(0, Math.floor(Number(seconds) || 0))
  if (s >= 3600) {
    const hours = Math.floor(s / 3600)
    const mins = Math.floor((s % 3600) / 60)
    const rem = s % 60
    let text = `${hours} 小时`
    if (mins > 0) text += ` ${mins} 分钟`
    if (rem > 0) text += ` ${rem} 秒`
    return text
  }
  if (s >= 60) {
    const mins = Math.floor(s / 60)
    const rem = s % 60
    return rem === 0 ? `${mins} 分钟` : `${mins} 分 ${rem} 秒`
  }
  return `${s} 秒`
}
function openHealthSettings() {
  beginEdit()
  const current = editSnapshot.value.config.service_health || {}
  healthDraft.value = {
    enabled: current.interval ? !!current.enabled : true,
    interval: current.interval || 60,
    alert_delay_seconds: Number(current.alert_delay_seconds) || 0
  }
  healthDialog.value.showModal()
}
async function saveHealthSettings() {
  if (isSavingConfig.value) return
  const delay = Number(healthDraft.value.alert_delay_seconds) || 0
  if (delay !== 0 && (delay < 30 || delay > 86400 || !Number.isInteger(delay))) {
    formError.value = '反代故障通知延迟需为 0（默认连续 2 次失败）或 30–86400 秒'
    return
  }
  formError.value = ''
  try {
    await saveConfig(editSnapshot.value, {
      ...editSnapshot.value.config,
      service_health: {
        enabled: !!healthDraft.value.enabled,
        interval: Number(healthDraft.value.interval),
        alert_delay_seconds: delay
      }
    })
    healthDialog.value.close()
    await saved('健康检查设置已保存')
  } catch (err) {
    formError.value = err.message
  }
}
function openDiscovery() {
  beginEdit()
  discoveryOpen.value = true
  nextTick(() => discoveryDialog.value.showModal())
}
function discoverySaved() {
  discoveryDialog.value.close()
  saved('已创建所选服务的反代路由')
}
const routeFallbackIcons = { storage: Server, photo: Images, download: Download, media: Tv, security: Shield, dev: Code2 }

function routeCategoryClass(route) {
  const name = `${route.name || ''} ${(route.host || '').split('.')[0]}`.toLowerCase()
  if (/相册|照片|photo|album|immich/.test(name)) return 'photo'
  if (/下载|download|transmission|qbittorrent/.test(name)) return 'download'
  if (name.includes('存储') || name.includes('cloud') || name.includes('nas') || name.includes('storage') || name.includes('pan') || name.includes('drive')) return 'storage'
  if (name.includes('vault') || name.includes('pass') || name.includes('auth') || name.includes('key') || name.includes('safe')) return 'security'
  if (name.includes('home') || name.includes('iot') || name.includes('hass') || name.includes('zigbee')) return 'iot'
  if (name.includes('影音') || name.includes('media') || name.includes('plex') || name.includes('jelly') || name.includes('emby') || name.includes('video') || name.includes('music')) return 'media'
  if (name.includes('git') || name.includes('code') || name.includes('dev') || name.includes('gitea')) return 'dev'
  return 'system'
}

function changeRouteGroup() {
  const group = proxyGroups.value.find((item) => item.id === routeDraft.value.group_id)
  routeDraft.value.tls = defaultRouteTLS(group)
}

watch(
  [() => currentRoute.name, () => currentRoute.query.q, () => currentRoute.query.group],
  ([name, q, group]) => {
    if (name !== 'Routes') return
    if (typeof q !== 'string' && typeof group !== 'string') return
    if (typeof q === 'string') {
      searchQuery.value = q
      if (typeof group !== 'string') selectedGroup.value = 'ALL'
    }
    if (typeof group === 'string' && group) {
      selectedGroup.value = group
      if (typeof q !== 'string') searchQuery.value = ''
      collapsedGroups.value.delete(group)
      saveCollapsedGroups()
    }
    router.replace({ query: { ...currentRoute.query, q: undefined, group: undefined } })
  },
  { immediate: true }
)

watch(
  [() => currentRoute.query.new, gatewayConfig],
  ([requested, config]) => {
    if (requested !== '1' || !config || routeOpen.value) return
    router.replace({ query: { ...currentRoute.query, new: undefined } })
    if (config.groups.length) openRoute()
    else openGroup()
  },
  { immediate: true }
)
watch(
  [() => currentRoute.query.health, gatewayConfig, healthDialog, healthDetailDialog, loading],
  ([target, config, settingsDialog, detailDialog, busy]) => {
    if (currentRoute.path !== '/routes' || typeof target !== 'string' || !config || !settingsDialog || !detailDialog || busy) return
    const matched = config.routes.find(item => item.id === target)
    if (target === ':settings') openHealthSettings()
    else if (matched) showHealth(matched)
    router.replace({ query: { ...currentRoute.query, health: undefined } })
  },
  { flush: 'post' }
)

watch(() => routes.value.map(({ id, upstream }) => id + ' ' + upstream).join('\n'), (current, previous) => {
  if (previous && current !== previous && !loading.value) {
    health.value = null
    refreshHealth()
  }
})
let healthTimer
useStatusPolling()
const onRoutesVisibility = () => {
  if (!document.hidden && !controller.signal.aborted) {
    refreshHealth()
    refreshTraffic()
  }
}
onMounted(() => {
  reload()
  document.addEventListener('visibilitychange', onRoutesVisibility)
  healthTimer = setInterval(() => {
    if (document.hidden) return
    refreshHealth()
    refreshTraffic()
  }, 30000)
})
onUnmounted(() => {
  document.removeEventListener('visibilitychange', onRoutesVisibility)
  clearInterval(healthTimer)
  clearInterval(wolPollTimer)
  controller.abort()
  routePassword.value = ''
})
</script>

<style scoped>
.routes-heading { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 12px; }
.routes-heading h1 { margin: 0; font-size: 24px; line-height: 1.3; }
.header-actions { display: flex; gap: 8px; flex-wrap: wrap; }
.page-error { color: var(--bad); font-size: 13px; overflow-wrap: anywhere; }
.form-note { color: var(--muted); font-size: 12px; margin: 0; overflow-wrap: anywhere; }
.route-group {
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}
.route-group-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
}
.route-group-toggle {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1;
  min-width: 0;
  min-height: 44px;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--ink);
  text-align: left;
  cursor: pointer;
}
.route-group-toggle > svg { flex-shrink: 0; color: var(--muted); transition: transform 0.15s ease; }
.route-group-toggle > svg.folded { transform: rotate(-90deg); }
.route-group-toggle:hover strong { color: var(--brand-light); }
.route-group-info { display: grid; gap: 5px; min-width: 0; }
.route-group-title { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; font-size: 14px; }
.route-group-title strong { overflow-wrap: anywhere; }
.route-group-meta { color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.route-group-body { padding: 0 16px 16px; }
.group-actions { flex-wrap: wrap; flex-shrink: 0; }
.group-empty { padding: 12px 0; font-size: 12px; color: var(--muted); }
@media (prefers-reduced-motion: reduce) {
  .route-group-toggle > svg { transition: none; }
}
.auth-fields {
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: rgba(255, 255, 255, 0.02);
  display: grid;
  gap: 14px;
  padding: 16px;
  min-width: 0;
}
.health-diagnostic-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border-radius: var(--radius-md);
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid var(--line);
}
.diagnostic-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.diagnostic-badge {
  font-size: 12px;
  font-weight: 600;
  padding: 3px 10px;
  border-radius: 999px;
}
.diagnostic-badge.status-ok {
  background: rgba(16, 185, 129, 0.15);
  color: var(--ok);
  border: 1px solid rgba(16, 185, 129, 0.3);
}
.diagnostic-badge.status-bad {
  background: rgba(244, 63, 94, 0.15);
  color: var(--bad);
  border: 1px solid rgba(244, 63, 94, 0.3);
}
.diagnostic-latency {
  font-size: 13px;
  color: var(--brand-cyan);
  font-weight: 600;
}
.diagnostic-msg {
  font-size: 13px;
  color: var(--ink);
  line-height: 1.5;
  margin: 0;
}
.diagnostic-meta {
  display: flex;
  gap: 12px;
  font-size: 11.5px;
  color: var(--faint);
}
.routes-page { display: flex; flex-direction: column; gap: 18px; container: routes / inline-size; }
.routes-description { color: var(--muted); font-size: 13px; margin: 5px 0 0; }
.proxy-live-summary {
  display: grid;
  gap: 7px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--card-bg);
}

.filter-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px 16px; flex-wrap: wrap; }
.filter-tools { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; min-width: 0; flex: 1 1 auto; justify-content: flex-end; }
.icon-only-btn { min-width: 36px; padding-inline: 10px; }
.chips-group { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.chip-btn {
  display: inline-flex; align-items: center; gap: 6px; padding: 5px 12px;
  border-radius: var(--radius-pill); background: var(--strip-bg);
  border: 1px solid var(--line); color: var(--muted); font-size: 12px; font-weight: 500;
}
.chip-btn.active {
  background: rgba(99, 102, 241, 0.18); border-color: rgba(99, 102, 241, 0.4);
  color: #fff; font-weight: 600;
}
.theme-light .chip-btn.active { color: var(--brand); }
.chip-count {
  font-family: var(--mono); font-size: 10px; background: rgba(148, 163, 184, 0.15);
  padding: 1px 5px; border-radius: 999px;
}

.search-box {
  display: flex; align-items: center; gap: 8px; padding: 6px 12px;
  background: var(--input-bg); border: 1px solid var(--line);
  border-radius: var(--radius-sm); width: 260px;
}
.search-box-icon { color: var(--faint); }
.search-input { border: none; background: transparent; color: var(--ink); font-size: 12.5px; flex: 1; min-width: 0; padding: 0; }
.clear-btn { color: var(--faint); padding: 2px; }

/* Grid */
.routes-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 295px), 1fr));
  gap: 16px;
}
.route-card {
  padding: 18px;
  display: flex;
  flex-direction: column;
  min-height: 218px;
}
.route-card :deep(.card-inner) {
  display: flex;
  flex-direction: column;
  height: 100%;
}
.route-card.inactive { opacity: 0.65; filter: grayscale(0.2); }

.card-head { display: flex; align-items: center; gap: 12px; margin-bottom: 14px; }
.app-icon-wrap {
  width: 36px; height: 36px; border-radius: var(--radius-sm);
  display: flex; align-items: center; justify-content: center;
  border: 1px solid var(--line); flex-shrink: 0;
}
.app-icon-wrap img { display: block; object-fit: contain; flex-shrink: 0; }
.app-icon-wrap.system { background: rgba(99, 102, 241, 0.12); color: var(--brand-light); }
.app-icon-wrap.storage { background: #1955c1; color: #fff; }
.app-icon-wrap.photo { background: #6734c4; color: #fff; }
.app-icon-wrap.download { background: #047655; color: #fff; }
.app-icon-wrap.security { background: rgba(245, 158, 11, 0.12); color: var(--warn); }
.app-icon-wrap.iot { background: rgba(16, 185, 129, 0.12); color: var(--ok); }
.app-icon-wrap.media { background: #bf235e; color: #fff; }
.app-icon-wrap.dev { background: rgba(168, 85, 247, 0.12); color: #c084fc; }
.app-icon-wrap.ops { background: rgba(56, 189, 248, 0.12); color: #38bdf8; }

.service-name { flex: 1; min-width: 0; font-size: 13.5px; font-weight: 600; color: var(--ink); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

.endpoint-info {
  background: var(--strip-bg); border: 1px solid var(--line);
  border-radius: var(--radius-sm); padding: 9px 11px; margin-bottom: 12px;
  display: flex; flex-direction: column; gap: 6px;
}
.info-row { display: flex; align-items: center; gap: 7px; font-size: 12px; }
.domain-row { cursor: pointer; color: var(--ink); }
.domain-row:hover .domain-text { color: var(--brand-light); }
.domain-row:hover .copy-icon { opacity: 1; }
.domain-text { font-weight: 500; flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.copy-icon { opacity: 0; color: var(--faint); transition: opacity 0.2s ease; }
.target-row { color: var(--muted); }
.target-arrow { color: var(--brand-cyan); }

.feature-badges { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-bottom: 10px; }
.feature-badge {
  display: inline-flex; align-items: center; gap: 4px; font-size: 10.5px; font-weight: 600;
  padding: 2px 7px; border-radius: 4px;
}
.feature-badge.protocol { background: var(--strip-bg); color: var(--muted); border: 1px solid var(--line); }
.feature-badge.fw { background: rgba(99, 102, 241, 0.12); color: var(--brand-light); border: 1px solid rgba(99, 102, 241, 0.2); }
.feature-badge.auth { background: rgba(245, 158, 11, 0.12); color: var(--warn); border: 1px solid rgba(245, 158, 11, 0.2); }
.feature-badge.maint { background: rgba(245, 158, 11, 0.16); color: var(--warn); border: 1px solid rgba(245, 158, 11, 0.35); }
.feature-badge.ws { background: rgba(6, 182, 212, 0.12); color: var(--brand-cyan); border: 1px solid rgba(6, 182, 212, 0.2); }

.service-heading { min-width: 0; flex: 1; display: grid; gap: 3px; }
.card-head .switch { flex: none; }
.service-group, .service-protocol { font-size: 12px; color: var(--muted); }
.service-facts { display: grid; gap: 7px; margin-bottom: 11px; }
.service-fact { display: grid; grid-template-columns: 15px 73px minmax(0, 1fr); align-items: center; gap: 8px; color: var(--muted); font-size: 12px; }
.service-fact > svg { display: block; }
.service-active { color: var(--ink); font-variant-numeric: tabular-nums; }
.service-counts, .service-counts > span { display: inline-flex; align-items: center; gap: 4px; color: var(--ink); }
.service-counts { flex-wrap: wrap; column-gap: 11px; }
.traffic-up { color: var(--ok); }
.traffic-down { color: var(--brand-cyan); }
.health-detail { cursor: pointer; white-space: normal; justify-self: start; text-align: center; }
.health-detail:hover { filter: brightness(1.2); }

.card-actions {
  margin-top: auto;
  display: flex; align-items: center; justify-content: space-between; gap: 6px; flex-wrap: wrap;
  border-top: 1px solid var(--line); padding-top: 8px;
}
.latency-indicator { display: flex; align-items: center; gap: 4px; font-size: 11.5px; }
.latency-val { color: var(--ok); font-family: var(--mono); font-weight: 600; }
.latency-val.zero { color: var(--faint); }
.action-btn-group { display: flex; gap: 4px; }
.text-bad { color: var(--bad) !important; }
.text-warn { color: var(--warn) !important; }

.empty-state {
  padding: 60px 20px; text-align: center; display: flex; flex-direction: column; align-items: center; gap: 10px;
}
.empty-icon { color: var(--faint); }
.empty-title { font-size: 15px; font-weight: 600; color: var(--ink); }
.empty-desc { font-size: 12.5px; color: var(--muted); }

.route-card { min-width: 0; }
.info-text { min-width: 0; overflow-wrap: anywhere; }
.domain-row { width: 100%; background: transparent; border: 0; text-align: left; }
.domain-row > svg { flex-shrink: 0; }
.domain-row:disabled { cursor: default; color: var(--muted); }

.toggles-panel {
  background: var(--strip-bg); border: 1px solid var(--line);
  border-radius: var(--radius-sm); padding: 12px 14px; display: flex; flex-direction: column; gap: 10px;
}
.toggle-info { display: flex; flex-direction: column; }
.toggle-title { font-size: 12.5px; font-weight: 600; color: var(--ink); }
.toggle-desc { font-size: 11px; color: var(--faint); }
.auth-sub-fields { padding: 8px 0; border-top: 1px dashed var(--line); margin-top: 4px; }
.delay-presets { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 6px; }
.delay-preset-btn {
  padding: 5px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: var(--transition-smooth);
}
.delay-preset-btn:hover { color: var(--ink); border-color: var(--card-border-hover); }
.delay-preset-btn.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: var(--brand);
  color: var(--brand);
  font-weight: 600;
}
.delay-warn-note { color: var(--warn); margin-top: 4px; }
.advanced-section {
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  padding: 10px 12px;
}
.advanced-section summary {
  cursor: pointer;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink);
  user-select: none;
}
.advanced-body {
  display: grid;
  gap: 12px;
  margin-top: 12px;
}
.diagnose-dialog { width: min(620px, 94vw); }
.diagnose-steps { display: grid; gap: 10px; }
.diagnose-step {
  padding: 12px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  display: grid;
  gap: 6px;
}
.diagnose-step.is-error { border-color: rgba(239, 68, 68, 0.45); }
.diagnose-step.is-warn { border-color: rgba(245, 158, 11, 0.45); }
.diagnose-step-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.diagnostic-badge.status-warn {
  background: rgba(245, 158, 11, 0.14);
  color: var(--warn);
}
.diagnose-detail { margin: 0; font-size: 13px; color: var(--ink-secondary); overflow-wrap: anywhere; }
.diagnose-suggestion { margin: 0; font-size: 12px; color: var(--brand-light); overflow-wrap: anywhere; }

@media (max-width: 640px) {
  .route-group-header { flex-wrap: wrap; padding: 10px 12px; }
  .route-group-toggle { flex-basis: 100%; }
  .group-actions { width: 100%; }
  .group-actions .btn { min-height: 44px; flex: 1; justify-content: center; }
  .route-group-body { padding: 0 12px 12px; }
  .domain-row { min-height: 44px; }
  .health-detail { min-height: 30px; position: relative; }
  .health-detail::before { content: ''; position: absolute; inset: -7px 0; }
  .service-facts { row-gap: 9px; }
  .service-fact { grid-template-columns: 15px minmax(60px, 28%) minmax(0, 1fr); column-gap: 7px; }
  .service-counts { min-width: 0; }
  .endpoint-info .info-row > svg { flex: none; }
  .action-btn-group { margin-inline-start: auto; flex-wrap: wrap; justify-content: end; }
  .routes-grid { grid-template-columns: 1fr; }
  .filter-bar { flex-direction: column; align-items: stretch; }
  .filter-tools { flex-direction: column; align-items: stretch; justify-content: flex-start; }
  .search-box { width: 100%; }
  .header-actions { width: 100%; }
  .header-actions .btn { flex: 1 1 calc(50% - 6px); justify-content: center; }
  .routes-embedded-actions .icon-only-btn { flex: 0 0 auto; width: 44px; min-height: 44px; }
  .routes-embedded-actions .btn-primary { flex-basis: 100%; }
}
</style>
