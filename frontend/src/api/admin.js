import { request, requestStream } from './client'

function queryPath(path, params) {
  const query = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== '' && value != null))
  return `${path}?${query}`
}

export const adminApi = {
  health: (signal) => request('/healthz', { signal }),
  account: () => request('/api/account', { notifyUnauthorized: false }),
  login: (username, password) => request('/api/login', {
    method: 'POST', body: { username, password }, notifyUnauthorized: false
  }),
  logout: () => request('/api/logout', { method: 'POST', body: {}, notifyUnauthorized: false }),
  exposure: signal => request('/api/exposure', { signal }),
  sessions: signal => request('/api/account/sessions', { signal }),
  revokeSession: (id, signal) => request('/api/account/sessions/' + encodeURIComponent(id), { method: 'DELETE', body: {}, signal }),
  verifyAdmin: (password, signal) => request('/api/account/verify', { method: 'POST', body: { password }, signal }),
  updateAccount: (body) => request('/api/account', { method: 'PUT', body }),
  status: (signal) => request('/api/status', { signal }),
  config: (signal) => request('/api/config', { signal }),
  saveConfig: (body) => request('/api/config', { method: 'PUT', body }),
  topology: (signal) => request('/api/topology', { signal }),
  saveTopology: (body) => request('/api/topology', { method: 'PUT', body }),
  assistantSettings: (signal) => request('/api/assistant/settings', { signal }),
  topologyAIStream: (body, { onEvent, signal } = {}) => requestStream('/api/topology/ai', {
    method: 'POST', body, onEvent, signal
  }),
  configSnapshots: (signal) => request('/api/config/snapshots', { signal }),
  configSnapshotDiff: (id, signal) => request(`/api/config/snapshots/${encodeURIComponent(id)}/diff`, { signal }),
  rollbackConfigSnapshot: (id) => request(`/api/config/snapshots/${encodeURIComponent(id)}/rollback`, { method: 'POST', body: {} }),
  wakeRoute: (id) => request(`/api/routes/${encodeURIComponent(id)}/wol`, { method: 'POST', body: {} }),
  diagnoseRoute: (id) => request(`/api/routes/${encodeURIComponent(id)}/diagnose`, { method: 'POST', body: {} }),
  wolDevices: (signal) => request('/api/wol/devices', { signal }),
  createWOLDevice: (body) => request('/api/wol/devices', { method: 'POST', body }),
  updateWOLDevice: (id, body) => request(`/api/wol/devices/${encodeURIComponent(id)}`, { method: 'PUT', body }),
  deleteWOLDevice: (id) => request(`/api/wol/devices/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  wakeWOLDevice: (id) => request(`/api/wol/devices/${encodeURIComponent(id)}/wake`, { method: 'POST', body: {} }),
  wolStatus: (signal) => request('/api/wol/status', { signal }),
  wolARPNeighbors: (signal) => request('/api/wol/arp', { signal }),
  wolHostsTelemetry: (signal) => request('/api/wol/hosts/telemetry', { signal }),
  wolHostHistory: (id, params = {}, signal) => request(queryPath(`/api/wol/hosts/${encodeURIComponent(id)}/history`, params), { signal }),
  wolHostHistoryExportURL: (id, params = {}) => queryPath(`/api/wol/hosts/${encodeURIComponent(id)}/history/export`, params),
  rotateWOLAgentToken: (id) => request(`/api/wol/devices/${encodeURIComponent(id)}/agent-token`, { method: 'POST', body: {} }),
  wolAgentInstallScriptURL: (id, server) => {
    const qs = server ? `?server=${encodeURIComponent(server)}` : ''
    return `/api/wol/devices/${encodeURIComponent(id)}/agent-install.ps1${qs}`
  },
  wolAgentDownloadURL: () => '/api/wol/agent/download',
  revealCredential: (body, signal) => request('/api/credentials/reveal', { method: 'POST', body, signal }),
  restart: () => request('/api/maintenance/restart', { method: 'POST', body: {} }),
  maintenance: (signal) => request('/api/maintenance', { signal }),
  pendingSunPanelAdmins: (signal) => request('/api/sunpanel/admin-setup', { signal }),
  initializeSunPanelAdmin: (id, password, signal) => request('/api/sunpanel/admin-setup', {
    method: 'POST', body: { id, password }, signal
  }),
  sunPanelRoutes: (signal) => request('/api/sunpanel/routes', { signal }),
  connectSunPanel: (origin, signal) => request('/api/sunpanel/connect', { method: 'POST', body: { origin }, signal }),
  mcp: (signal) => request('/api/mcp', { signal }),
  mcpUsers: (signal) => request('/api/mcp/sunpanel-users', { signal }),
  saveMCP: (body) => request('/api/mcp', { method: 'PUT', body }),
  rotateMCPToken: (revision) => request('/api/mcp/rotate-token', { method: 'POST', body: { revision } }),
  saveMCPClient: (body) => request('/api/mcp/clients', { method: 'POST', body }),
  dashboard: (signal) => request('/api/dashboard', { signal }),
  runtime: signal => request('/api/runtime', { signal }),
  routeHistory: (id, signal) => request('/api/service-health/' + encodeURIComponent(id) + '/history', { signal }),
  notificationHistory: signal => request('/api/notifications/history', { signal }),
  notificationPolicy: signal => request('/api/notifications/policy', { signal }),
  saveNotificationPolicy: (body, signal) => request('/api/notifications/policy', { method: 'PUT', body, signal }),
  sendNotificationDigest: signal => request('/api/notifications/digest/send', { method: 'POST', body: {}, signal }),
  wxPusher: signal => request('/api/notifications/wxpusher', { signal }),
  saveWxPusher: (body, signal) => request('/api/notifications/wxpusher', { method: 'PUT', body, signal }),
  testWxPusher: signal => request('/api/notifications/wxpusher/test', { method: 'POST', body: {}, signal }),
  webhook: signal => request('/api/notifications/webhook', { signal }),
  saveWebhook: (body, signal) => request('/api/notifications/webhook', { method: 'PUT', body, signal }),
  testWebhook: signal => request('/api/notifications/webhook/test', { method: 'POST', body: {}, signal }),
  serviceHealth: (signal) => request('/api/service-health', { signal }),
  ddnsRecords: (refresh, signal) => request(`/api/ddns/records${refresh ? '?refresh=1' : ''}`, { signal }),
  ddnsNetwork: (input, force, signal) => request(force ? '/api/ddns/network' : queryPath('/api/ddns/network', input), { method: force ? 'POST' : 'GET', body: force ? input : undefined, signal }),
  syncDDNS: (id) => request(`/api/ddns/${encodeURIComponent(id)}/run`, { method: 'POST', body: {} }),
  runJobs: (kind) => request(`/api/jobs/${encodeURIComponent(kind)}`, { method: 'POST', body: {} }),
  logs: (params, signal) => request(queryPath('/api/logs', params), { signal }),
  statistics: (params, signal) => request(queryPath('/api/statistics', params), { signal }),
  traffic: (params, signal) => request(queryPath('/api/statistics/traffic', params), { signal }),
  refreshSubscription: (id) => request(`/api/subscriptions/${encodeURIComponent(id)}/refresh`, { method: 'POST', body: {} }),
  ipBlocks: (signal) => request('/api/ip-blocks', { signal }),
  freezeIP: (body) => request('/api/ip-blocks', { method: 'POST', body }),
  releaseIP: (body) => request('/api/ip-blocks', { method: 'DELETE', body }),
  uploadRouteImage: (file) => {
    const body = new FormData()
    body.append('file', file)
    return request('/api/route-images/upload', { method: 'POST', body })
  },
  importRouteImage: (body) => request('/api/route-images/import', { method: 'POST', body }),
  discoverServices: (body) => request('/api/service-discovery', { method: 'POST', body }),
  discoveryStatus: (id, signal) => request(`/api/service-discovery/${encodeURIComponent(id)}`, { signal }),
  cancelDiscovery: (id) => request(`/api/service-discovery/${encodeURIComponent(id)}/cancel`, { method: 'POST', body: {} }),

  // Mihomo (代理分流)
  mihomoStatus: (signal) => request('/api/mihomo/status', { signal }),
  mihomoTelemetry: (signal) => request('/api/mihomo/telemetry', { signal }),
  mihomoAnalytics: (params = {}, signal) => request(queryPath('/api/mihomo/analytics', params), { signal }),
  clearMihomoAnalytics: () => request('/api/mihomo/analytics', { method: 'DELETE', body: {} }),
  saveMihomoSettings: (body) => request('/api/mihomo/settings', { method: 'PUT', body }),
  startMihomo: () => request('/api/mihomo/start', { method: 'POST', body: {} }),
  stopMihomo: () => request('/api/mihomo/stop', { method: 'POST', body: {} }),
  restartMihomo: () => request('/api/mihomo/restart', { method: 'POST', body: {} }),
  reloadMihomo: () => request('/api/mihomo/reload', { method: 'POST', body: {} }),
  setMihomoMode: (mode) => request('/api/mihomo/mode', { method: 'PATCH', body: { mode } }),
  mihomoGroups: (signal) => request('/api/mihomo/groups', { signal }),
  saveMihomoGroup: (body) => request('/api/mihomo/groups', { method: 'POST', body }),
  deleteMihomoGroup: (id) => request(`/api/mihomo/groups/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  selectMihomoProxy: (group, node) => request('/api/mihomo/select', { method: 'PUT', body: { group, node } }),
  testMihomoGroupDelay: (group, body = {}) => request('/api/mihomo/delay', { method: 'POST', body: { group, ...body } }),
  testMihomoNodeDelay: (node, body = {}) => request('/api/mihomo/node-delay', { method: 'POST', body: { node, ...body } }),
  addMihomoRule: (body) => request('/api/mihomo/rules', { method: 'POST', body }),
  saveMihomoRules: (rules) => request('/api/mihomo/rules', { method: 'PUT', body: { rules } }),
  deleteMihomoRule: (id) => request(`/api/mihomo/rules/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  mihomoRuleSetStats: (signal) => request('/api/mihomo/rule-sets/stats', { signal }),
  updateMihomoRuleSets: (names = []) =>
    request('/api/mihomo/rule-sets/update', { method: 'POST', body: names.length ? { names } : {} }),
  saveMihomoRuleSet: (body) => request('/api/mihomo/rule-sets', { method: 'POST', body }),
  toggleMihomoRuleSet: (id) => request(`/api/mihomo/rule-sets/${encodeURIComponent(id)}/toggle`, { method: 'PUT', body: {} }),
  deleteMihomoRuleSet: (id) => request(`/api/mihomo/rule-sets/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  addMihomoDNSPolicy: (body) => request('/api/mihomo/dns-policies', { method: 'POST', body }),
  saveMihomoDNSPolicies: (policies) => request('/api/mihomo/dns-policies', { method: 'PUT', body: { policies } }),
  deleteMihomoDNSPolicy: (id) => request(`/api/mihomo/dns-policies/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  addMihomoSubscription: (body) => request('/api/mihomo/subscriptions', { method: 'POST', body }),
  updateMihomoSubscription: (id, body) => request(`/api/mihomo/subscriptions/${encodeURIComponent(id)}`, { method: 'PUT', body }),
  activateMihomoSubscription: (id) => request(`/api/mihomo/subscriptions/${encodeURIComponent(id)}/activate`, { method: 'PUT', body: {} }),
  refreshMihomoSubscription: (id) => request(`/api/mihomo/subscriptions/${encodeURIComponent(id)}/refresh`, { method: 'POST', body: {} }),
  deleteMihomoSubscription: (id) => request(`/api/mihomo/subscriptions/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  mihomoYaml: (kind = 'runtime', signal) => request(queryPath('/api/mihomo/config/yaml', { kind }), { signal }),
  validateMihomoYaml: (content) => request('/api/mihomo/config/validate', { method: 'POST', body: { content } }),
  saveMihomoYaml: (content) => request('/api/mihomo/config/yaml', { method: 'PUT', body: { content } }),
  resyncMihomoYaml: () => request('/api/mihomo/config/resync', { method: 'POST', body: {} }),
  checkMihomoCoreUpdate: () => request('/api/mihomo/core/check-update', { method: 'POST', body: {} }),
  downloadMihomoCore: () => request('/api/mihomo/core/download', { method: 'POST', body: {} }),
  exportMihomoBackup: () => request('/api/mihomo/backup', { method: 'POST', body: {} }),
  restoreMihomoBackup: (payload) => request('/api/mihomo/restore', { method: 'POST', body: payload }),
  downloadMihomoZashboard: () => request('/api/mihomo/zashboard/download', { method: 'POST', body: {} }),
  downloadMihomoMMDB: () => request('/api/mihomo/geodata/download', { method: 'POST', body: {} }),
  updateMihomoGeoData: (signal) => request('/api/mihomo/geodata/update', { method: 'POST', body: {}, signal }),
  uploadMihomoMMDB: (file) => {
    const body = new FormData()
    body.append('file', file)
    return request('/api/mihomo/geodata/upload', { method: 'POST', body })
  },
  mihomoLogs: (signal) => request('/api/mihomo/logs', { signal }),
  mihomoConnections: (signal) => request('/api/mihomo/connections', { signal }),
  closeMihomoConnection: (id) => request(`/api/mihomo/connections/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  closeAllMihomoConnections: () => request('/api/mihomo/connections', { method: 'DELETE', body: {} }),
  mihomoCustomYaml: (kind, signal) => request(`/api/mihomo/custom/${encodeURIComponent(kind)}/yaml`, { signal }),
  saveMihomoCustomYaml: (kind, content, validateOnly = false, signal) => request(`/api/mihomo/custom/${encodeURIComponent(kind)}/yaml`, {
    method: 'PUT', body: { content, validate_only: validateOnly }, signal
  }),
  clearMihomoLogs: () => request('/api/mihomo/logs', { method: 'DELETE', body: {} }),
  uploadMihomoCore: (file) => {
    const body = new FormData()
    body.append('file', file)
    return request('/api/mihomo/core/upload', { method: 'POST', body })
  },
  // Docker management
  dockerStatus: (signal) => request('/api/docker/status', { signal }),
  dockerConfig: (signal) => request('/api/docker/config', { signal }),
  saveDockerConfig: (body) => request('/api/docker/config', { method: 'PUT', body }),
  testDockerConnection: (endpoint) => request('/api/docker/test', { method: 'POST', body: { endpoint } }),
  dockerTestProxy: (proxy_url) => request('/api/docker/proxy/test', { method: 'POST', body: { proxy_url } }),
  dockerApplyProxy: (body) => request('/api/docker/proxy/apply', { method: 'POST', body }),
  dockerContainers: (signal) => request('/api/docker/containers', { signal }),
  dockerContainersStats: (signal) => request('/api/docker/containers/stats', { signal }),
  dockerInspectContainer: (id, signal) => request(`/api/docker/containers/${encodeURIComponent(id)}`, { signal }),
  dockerCreateContainer: (body) => request('/api/docker/containers', { method: 'POST', body }),
  dockerRecreateContainer: (id, body) => request(`/api/docker/containers/${encodeURIComponent(id)}/recreate`, { method: 'POST', body }),
  dockerUpgradeContainerStream: (id, { onEvent, signal } = {}) => requestStream(`/api/docker/containers/${encodeURIComponent(id)}/upgrade`, {
    method: 'POST', body: {}, onEvent, signal
  }),
  dockerExecStart: (id, body) => request(`/api/docker/containers/${encodeURIComponent(id)}/exec/start`, { method: 'POST', body }),
  dockerExecStream: (sid, { onEvent, signal } = {}) => requestStream(`/api/docker/exec/${encodeURIComponent(sid)}/stream`, {
    method: 'GET', onEvent, signal
  }),
  dockerExecInput: (sid, data) => request(`/api/docker/exec/${encodeURIComponent(sid)}/input`, { method: 'POST', body: { data } }),
  dockerExecResize: (sid, cols, rows) => request(`/api/docker/exec/${encodeURIComponent(sid)}/resize`, { method: 'POST', body: { cols, rows } }),
  dockerExecClose: (sid) => request(`/api/docker/exec/${encodeURIComponent(sid)}`, { method: 'DELETE', body: {} }),
  dockerContainerAction: (id, action) => {
    if (action === 'remove') return request(`/api/docker/containers/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} })
    return request(`/api/docker/containers/${encodeURIComponent(id)}/${encodeURIComponent(action)}`, { method: 'POST', body: {} })
  },
  dockerContainerLogs: (id, tail = 200, signal) => request(queryPath(`/api/docker/containers/${encodeURIComponent(id)}/logs`, { tail }), { signal }),
  dockerComposeStacks: (signal) => request('/api/docker/compose', { signal }),
  dockerReadComposeFile: (path, signal) => request(queryPath('/api/docker/compose/file', { path }), { signal }),
  dockerSaveCompose: (body) => request('/api/docker/compose', { method: 'POST', body }),
  dockerValidateCompose: (yaml) => request('/api/docker/compose/validate', { method: 'POST', body: { yaml } }),
  dockerComposeAction: (body) => request('/api/docker/compose/action', { method: 'POST', body }),
  dockerImages: (signal) => request('/api/docker/images', { signal }),
  dockerInspectImage: (image, signal) => request(queryPath('/api/docker/images/inspect', { image }), { signal }),
  dockerPullImage: (image) => request('/api/docker/images/pull', { method: 'POST', body: { image } }),
  dockerPullImageStream: (image, { onEvent, signal } = {}) => requestStream('/api/docker/images/pull', {
    method: 'POST', body: { image }, onEvent, signal
  }),
  dockerPruneImages: () => request('/api/docker/images/prune', { method: 'POST', body: {} }),
  dockerRemoveImage: (id) => request(`/api/docker/images/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  dockerNetworks: (signal) => request('/api/docker/networks', { signal }),
  dockerCreateNetwork: (name, driver = 'bridge') => request('/api/docker/networks', { method: 'POST', body: { name, driver } }),
  dockerRemoveNetwork: (id) => request(`/api/docker/networks/${encodeURIComponent(id)}`, { method: 'DELETE', body: {} }),
  dockerVolumes: (signal) => request('/api/docker/volumes', { signal }),
  dockerRemoveVolume: (name) => request(`/api/docker/volumes/${encodeURIComponent(name)}`, { method: 'DELETE', body: {} }),
  dockerHostInstall: (body) => request('/api/docker/host/install', { method: 'POST', body }),
  dockerHostInstallStatus: (signal) => request('/api/docker/host/install/status', { signal })
}
