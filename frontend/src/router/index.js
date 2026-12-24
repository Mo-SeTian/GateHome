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
    path: '/topology',
    name: 'Topology',
    component: () => import('@/views/TopologyView.vue'),
    meta: { title: '网络拓扑', icon: 'Share2', fullWidth: true }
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
    redirect: to => ({ path: '/sunpanel/icons', query: to.query })
  },
  {
    path: '/forwards',
    redirect: to => ({ path: '/routes/forwards', query: to.query })
  },
  {
    path: '/sunpanel',
    name: 'SunPanel',
    component: () => import('@/views/NavIconsHubView.vue'),
    meta: { title: '导航与图标', icon: 'Compass', navTab: 'sunpanel' }
  },
  {
    path: '/sunpanel/icons',
    name: 'Icons',
    component: () => import('@/views/NavIconsHubView.vue'),
    meta: { title: '图标库', icon: 'Images', navTab: 'icons' }
  },
  {
    path: '/remote-home', name: 'RemoteHome', component: () => import('@/views/RemoteHomeView.vue'),
    meta: { title: '远程回家', icon: 'House' }
  },
  {
    path: '/wol', name: 'Wol', component: () => import('@/views/WolView.vue'),
    meta: { title: '局域网主机', icon: 'Power' }
  },
  {
    path: '/mihomo',
    name: 'Mihomo',
    component: () => import('@/views/MihomoView.vue'),
    meta: { title: '代理分流', icon: 'GitFork' }
  },
  {
    path: '/docker',
    name: 'Docker',
    component: () => import('@/views/DockerView.vue'),
    meta: { title: '容器管理', icon: 'Box', dockerTab: 'containers' }
  },
  {
    path: '/docker/compose',
    name: 'DockerCompose',
    component: () => import('@/views/DockerView.vue'),
    meta: { title: 'Compose 编排', icon: 'Box', dockerTab: 'compose' }
  },
  {
    path: '/docker/resources',
    name: 'DockerResources',
    component: () => import('@/views/DockerView.vue'),
    meta: { title: '镜像与资源', icon: 'Box', dockerTab: 'resources' }
  },
  {
    path: '/docker/settings',
    name: 'DockerSettings',
    component: () => import('@/views/DockerView.vue'),
    meta: { title: 'Docker 接入配置', icon: 'Box', dockerTab: 'settings' }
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
    meta: { title: '日志与统计', icon: 'ScrollText', logTab: 'access' }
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
    path: '/logs/statistics',
    name: 'Statistics',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: '访问统计', icon: 'BarChart3', logTab: 'statistics' }
  },
  {
    path: '/logs/traffic',
    name: 'Traffic',
    component: () => import('@/views/LogsView.vue'),
    meta: { title: '流量统计', icon: 'Activity', logTab: 'traffic' }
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
    redirect: to => ({ path: '/logs/statistics', query: to.query })
  },
  {
    path: '/statistics/traffic',
    redirect: to => ({ path: '/logs/traffic', query: to.query })
  },
  {
    path: '/traffic',
    redirect: to => ({ path: '/logs/traffic', query: to.query })
  },
  {
    path: '/assistant',
    name: 'Assistant',
    component: () => import('@/components/AssistantChat.vue'),
    props: { full: true },
    meta: { title: '网关助手', icon: 'Sparkles' }
  },
  {
    path: '/assistant/settings',
    redirect: to => ({ path: '/settings/ai', query: to.query })
  },
  {
    path: '/assistant/mcp',
    redirect: to => ({ path: '/settings/ai', query: to.query })
  },
  {
    path: '/mcp',
    redirect: to => ({ path: '/settings/ai', query: to.query })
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
    path: '/settings/ai',
    name: 'AssistantSettings',
    component: () => import('@/views/SystemSettingsHubView.vue'),
    meta: { title: 'AI 与 MCP', icon: 'Sparkles', settingsTab: 'ai' }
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
