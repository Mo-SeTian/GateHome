import { createRouter, createWebHashHistory } from 'vue-router'
import { setUnauthorizedHandler } from '@/api/client'
import { useSession } from '@/composables/useSession'
import { useToast } from '@/composables/useToast'

const routes = [
  { path: '/', redirect: '/overview' },
  // Group 1: 工作空间
  {
    path: '/overview',
    name: 'Overview',
    component: () => import('@/views/OverviewView.vue'),
    meta: { title: '概览', icon: 'LayoutDashboard' }
  },
  {
    path: '/routes',
    name: 'Routes',
    component: () => import('@/views/GatewayAccessHubView.vue'),
    meta: { title: '网关接入', icon: 'Network', gatewayTab: 'routes' }
  },
  {
    path: '/routes/forwards',
    name: 'Forwards',
    component: () => import('@/views/GatewayAccessHubView.vue'),
    meta: { title: '端口转发', icon: 'ArrowLeftRight', gatewayTab: 'forwards' }
  },
  {
    path: '/routes/ddns',
    name: 'Ddns',
    component: () => import('@/views/GatewayAccessHubView.vue'),
    meta: { title: '动态域名', icon: 'Globe', gatewayTab: 'ddns' }
  },
  {
    path: '/routes/certificates',
    name: 'Certificates',
    component: () => import('@/views/GatewayAccessHubView.vue'),
    meta: { title: 'SSL 证书', icon: 'Lock', gatewayTab: 'certificates' }
  },
  {
    path: '/icons',
    name: 'Icons',
    component: () => import('@/views/IconsView.vue'),
    meta: { title: '图标库', icon: 'Images' }
  },
  {
    path: '/forwards',
    redirect: to => ({ path: '/routes/forwards', query: to.query })
  },
  {
    path: '/sunpanel',
    name: 'SunPanel',
    component: () => import('@/views/SunPanelView.vue'),
    meta: { title: '浏览器首页', icon: 'Compass' }
  },
  {
    path: '/remote-home', name: 'RemoteHome', component: () => import('@/views/RemoteHomeView.vue'),
    meta: { title: '远程回家', icon: 'House' }
  },
  {
    path: '/mihomo',
    name: 'Mihomo',
    component: () => import('@/views/MihomoView.vue'),
    meta: { title: '代理分流', icon: 'GitFork' }
  },
  {
    path: '/ddns',
    redirect: to => ({ path: '/routes/ddns', query: to.query })
  },
  {
    path: '/certificates',
    redirect: to => ({ path: '/routes/certificates', query: to.query })
  },
  {
    path: '/access',
    alias: '/firewall',
    name: 'Firewall',
    component: () => import('@/views/SecurityHubView.vue'),
    meta: { title: '访问安全', icon: 'ShieldAlert', securityTab: 'firewall' }
  },
  {
    path: '/access/subscriptions',
    name: 'Subscriptions',
    component: () => import('@/views/SecurityHubView.vue'),
    meta: { title: 'IP 规则订阅', icon: 'Download', securityTab: 'subscriptions' }
  },
  {
    path: '/subscriptions',
    redirect: to => ({ path: '/access/subscriptions', query: to.query })
  },

  // 监控与日志
  {
    path: '/runtime',
    name: 'Runtime',
    component: () => import('@/views/StatusAlertsHubView.vue'),
    meta: { title: '状态与告警', icon: 'Activity', statusTab: 'runtime' }
  },
  {
    path: '/runtime/notifications',
    name: 'Notifications',
    component: () => import('@/views/StatusAlertsHubView.vue'),
    meta: { title: '通知记录', icon: 'Bell', statusTab: 'notifications' }
  },
  {
    path: '/runtime/push',
    name: 'AlertPush',
    component: () => import('@/views/StatusAlertsHubView.vue'),
    meta: { title: '故障推送', icon: 'Bell', statusTab: 'push' }
  },
  {
    path: '/notifications',
    redirect: to => {
      const { tab, ...rest } = to.query || {}
      return { path: tab === 'push' ? '/runtime/push' : '/runtime/notifications', query: rest }
    }
  },
  {
    path: '/logs',
    name: 'Logs',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: '日志与拦截', icon: 'ScrollText', logTab: 'access' }
  },
  {
    path: '/logs/firewall',
    name: 'FirewallLogs',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: '防火墙拦截记录', icon: 'FileSearch', logTab: 'firewall' }
  },
  {
    path: '/logs/ip-blocks',
    name: 'IpBlocks',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: 'IP 拦截名单', icon: 'Ban', logTab: 'ip-blocks' }
  },
  {
    path: '/logs/system',
    name: 'SystemLogs',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: '系统日志', icon: 'ScrollText', logTab: 'system' }
  },
  {
    path: '/firewall-logs',
    redirect: to => ({ path: '/logs/firewall', query: to.query })
  },
  {
    path: '/ip-blocks',
    redirect: to => ({ path: '/logs/ip-blocks', query: to.query })
  },
  {
    path: '/statistics',
    name: 'Statistics',
    component: () => import('@/views/StatisticsHubView.vue'),
    meta: { title: '数据统计', icon: 'BarChart3', statTab: 'access' }
  },
  {
    path: '/statistics/traffic',
    name: 'Traffic',
    component: () => import('@/views/StatisticsHubView.vue'),
    meta: { title: '流量统计', icon: 'Activity', statTab: 'traffic' }
  },
  {
    path: '/traffic',
    redirect: to => ({ path: '/statistics/traffic', query: to.query })
  },
  {
    path: '/assistant',
    name: 'Assistant',
    component: () => import('@/views/AiHubView.vue'),
    meta: { title: 'AI 与集成', icon: 'Sparkles', aiTab: 'chat' }
  },
  {
    path: '/assistant/settings',
    name: 'AssistantSettings',
    component: () => import('@/views/AiHubView.vue'),
    meta: { title: '模型接入点', icon: 'Settings', aiTab: 'settings' }
  },
  {
    path: '/assistant/mcp',
    name: 'Mcp',
    component: () => import('@/views/AiHubView.vue'),
    meta: { title: 'MCP 授权', icon: 'Bot', aiTab: 'mcp' }
  },
  {
    path: '/mcp',
    redirect: to => ({ path: '/assistant/mcp', query: to.query })
  },
  {
    path: '/settings',
    name: 'Settings',
    component: () => import('@/views/SystemSettingsHubView.vue'),
    meta: { title: '系统设置', icon: 'Settings', settingsTab: 'settings' }
  },
  {
    path: '/settings/backups',
    name: 'Backups',
    component: () => import('@/views/SystemSettingsHubView.vue'),
    meta: { title: '备份与恢复', icon: 'HardDriveDownload', settingsTab: 'backups' }
  },
  {
    path: '/settings/updates',
    name: 'Updates',
    component: () => import('@/views/SystemSettingsHubView.vue'),
    meta: { title: '更新', icon: 'RefreshCw', settingsTab: 'updates' }
  },
  {
    path: '/backups',
    redirect: to => ({ path: '/settings/backups', query: to.query })
  },
  {
    path: '/updates',
    redirect: to => ({ path: '/settings/updates', query: to.query })
  },

  {
    path: '/settings/exposure',
    component: () => import('@/views/ExposureView.vue'),
    meta: { title: '入口暴露总览' }
  },
  {
    path: '/settings/security',
    component: () => import('@/views/AccountSecurityView.vue'),
    meta: { title: '账号安全' }
  },

  // Standalone
  {
    path: '/sunpanel-connect',
    name: 'SunPanelConnect',
    component: () => import('@/views/SunPanelConnectView.vue'),
    meta: { title: 'SunPanel 联动', hideLayout: true }
  },
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/LoginView.vue'),
    meta: { title: '登录', hideLayout: true }
  }
]

const router = createRouter({
  history: createWebHashHistory(),
  routes
})

const { isAuthenticated, restoreSession, endSession } = useSession()

function loginRoute(redirect) {
  return { name: 'Login', query: { redirect } }
}

export function postLoginPath(redirect) {
  if (typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')) {
    const target = router.resolve(redirect)
    if (target.matched.length && target.name !== 'Login') return target.fullPath
  }
  return '/overview'
}

setUnauthorizedHandler(message => {
  if (!isAuthenticated.value) return
  const current = router.currentRoute.value
  endSession()
  useToast().warn(message)
  if (current.name !== 'Login') router.replace(loginRoute(current.fullPath))
})

router.beforeEach(async to => {
  try {
    await restoreSession()
  } catch (err) {
    if (to.name !== 'Login') useToast().error(err.message)
  }

  if (to.name === 'Login' && isAuthenticated.value) return postLoginPath(to.query.redirect)
  if (to.name !== 'Login' && !isAuthenticated.value) return loginRoute(to.fullPath)
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · GateHome` : 'GateHome'
})

export default router
