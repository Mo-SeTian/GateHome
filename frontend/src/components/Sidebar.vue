<template>
  <div>
    <!-- Mobile Backdrop Overlay -->
    <transition name="fade">
      <div 
        v-if="isSidebarOpen" 
        class="mobile-backdrop"
        @click="dismissSidebar"
      />
    </transition>

    <!-- Sidebar Container -->
    <aside 
      id="app-sidebar"
      class="app-sidebar"
      :class="{ 'mobile-open': isSidebarOpen }"
      :inert="isMobile && !isSidebarOpen"
      @keydown.esc="isSidebarOpen && dismissSidebar()"
    >
      <!-- Brand Logo Section -->
      <div class="sidebar-brand">
        <img class="brand-icon" src="/favicon.svg" width="32" height="32" alt="" />
        <div class="brand-info">
          <span class="brand-title">GateHome</span>
          <span class="brand-version">{{ gatewayVersion }}</span>
        </div>
        <button ref="closeButton" class="mobile-close-btn" type="button" aria-label="关闭侧边栏导航" @click="dismissSidebar">
          <X :size="18" />
        </button>
      </div>

      <nav class="sidebar-nav" aria-label="主导航">
        <template v-for="(items, index) in sections" :key="index">
          <div v-if="index > 0" class="nav-divider" role="separator" aria-hidden="true" />
          <router-link v-for="[path, label, icon] in items" :key="path" :to="path" class="nav-link"
            :class="{ active: path === activeNav.path }"
            :aria-current="path === activeNav.path ? (activeNav.exact ? 'page' : 'location') : undefined"
            :aria-label="path === '/routes' && certificatesExpiring ? `网关接入，${certificatesExpiring} 张 SSL 证书即将到期或已过期` : undefined"
            @click="closeSidebar">
            <component :is="icon" :size="15" class="nav-icon" />
            <span class="nav-text">{{ label }}</span>
            <span v-if="path === '/routes' && certificatesExpiring" class="nav-badge" title="30 天内到期或已过期">{{ certificatesExpiring }}</span>
            <span v-if="path === '/runtime' && unreadCount" class="nav-badge">{{ unreadCount }}</span>
          </router-link>
        </template>
      </nav>
    </aside>
  </div>
</template>

<script setup>
import { useToast } from '@/composables/useToast'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  House, GitFork, Power, Box, X, LayoutDashboard, Network, Compass,
  ShieldAlert, ScrollText, Activity, Settings, Share2
} from 'lucide-vue-next'
import { useAppStore } from '@/composables/useAppStore'
import { useGatewayStatus } from '@/composables/useGatewayStatus'

const route = useRoute()
const sections = [
  [
    ['/overview', '概览', LayoutDashboard],
    ['/topology', '网络拓扑', Share2],
    ['/sunpanel', '导航与图标', Compass]
  ],
  [
    ['/routes', '网关接入', Network],
    ['/access', '访问安全', ShieldAlert],
    ['/remote-home', '远程回家', House],
    ['/wol', '局域网主机', Power],
    ['/mihomo', '代理分流', GitFork],
    ['/docker', '容器管理', Box]
  ],
  [
    ['/runtime', '状态与告警', Activity],
    ['/logs', '日志与统计', ScrollText]
  ],
  [
    ['/settings', '系统设置', Settings]
  ]
]

const activeNav = computed(() => {
  const current = route.matched.at(-1)?.aliasOf?.path ?? route.path
  let path = ''
  for (const items of sections) {
    for (const [target] of items) {
      if ((current === target || current.startsWith(target + '/')) && target.length > path.length) {
        path = target
      }
    }
  }
  return { path, exact: path === current }
})

const { unreadCount } = useToast()
const { isSidebarOpen, closeSidebar } = useAppStore()
const closeButton = ref(null)
const mobileLayout = window.matchMedia('(max-width: 1023px)')
const isMobile = ref(mobileLayout.matches)
const onLayoutChange = ({ matches }) => {
  isMobile.value = matches
  if (!matches) closeSidebar()
}
onMounted(() => mobileLayout.addEventListener('change', onLayoutChange))
onUnmounted(() => mobileLayout.removeEventListener('change', onLayoutChange))
watch(() => route.path, closeSidebar)
watch(isSidebarOpen, open => {
  if (open) requestAnimationFrame(() => {
    if (isSidebarOpen.value) closeButton.value?.focus({ preventScroll: true })
  })
}, { flush: 'post' })
function dismissSidebar() {
  closeSidebar()
  document.getElementById('mobile-nav-toggle')?.focus()
}
const { gatewayStatus, gatewayVersion } = useGatewayStatus()
const certificatesExpiring = computed(() => (gatewayStatus.value?.certificates ?? []).filter(cert =>
  cert.ready && Date.parse(cert.not_after) <= Date.now() + 30 * 86400000
).length)
</script>

<style scoped>
.mobile-backdrop {
  display: none;
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.65);
  backdrop-filter: blur(8px);
  -webkit-backdrop-filter: blur(8px);
  z-index: 990;
}

.app-sidebar {
  width: var(--sidebar-w);
  height: 100vh;
  height: 100dvh;
  position: fixed;
  top: 0;
  left: 0;
  z-index: 1000;
  background: var(--sidebar-bg);
  backdrop-filter: blur(25px);
  -webkit-backdrop-filter: blur(25px);
  border-right: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  transition: transform 0.3s cubic-bezier(0.16, 1, 0.3, 1);
}

.sidebar-brand {
  height: var(--topbar-h);
  padding: 0 12px;
  display: flex;
  align-items: center;
  gap: 10px;
  border-bottom: 1px solid var(--line);
  flex-shrink: 0;
}

.brand-icon {
  flex-shrink: 0;
}

.brand-info {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.brand-title {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--ink);
  letter-spacing: -0.2px;
  line-height: 1.25;
}

.brand-version {
  font-size: 10.5px;
  color: var(--faint);
  font-family: var(--mono);
  line-height: 1.3;
  white-space: nowrap;
}

.mobile-close-btn {
  display: none;
  color: var(--muted);
  padding: 4px;
}

.sidebar-nav {
  flex: 1;
  overflow-y: auto;
  padding: 12px 12px 16px;
}
.nav-divider {
  height: 1px;
  background: var(--line);
  margin: 8px 6px;
}
.nav-link {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  min-height: 36px;
  border-radius: var(--radius-sm);
  color: var(--muted);
  font-size: 13px;
  font-weight: 500;
  line-height: 1.4;
  transition: var(--transition-smooth);
  position: relative;
  text-decoration: none;
  box-sizing: border-box;
}

.nav-link:hover {
  background: rgba(148, 163, 184, 0.1);
  color: var(--ink);
}

.nav-link.active {
  background: rgba(99, 102, 241, 0.15);
  color: #ffffff;
  font-weight: 600;
}

.theme-light .nav-link.active {
  background: rgba(99, 102, 241, 0.12);
  color: var(--brand);
}

.nav-icon {
  width: 15px;
  height: 15px;
  color: var(--faint);
  transition: color 0.2s ease;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}
.nav-link:hover .nav-icon,
.nav-link.active .nav-icon {
  color: var(--brand-light);
}

.nav-text {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  letter-spacing: -0.1px;
}

.nav-badge {
  font-size: 10.5px;
  line-height: 1.2;
  padding: 1.5px 6.5px;
  border-radius: var(--radius-pill);
  background: rgba(245, 158, 11, 0.2);
  color: var(--warn);
  border: 1px solid rgba(245, 158, 11, 0.35);
  font-family: var(--mono);
  font-weight: 600;
  flex-shrink: 0;
}

/* ================= Mobile Breakpoints ================= */
@media (max-width: 1023px) {
  .mobile-backdrop {
    display: block;
  }
  .app-sidebar {
    transform: translateX(-105%);
    box-shadow: none;
  }
  .app-sidebar.mobile-open {
    transform: translateX(0);
    box-shadow: 25px 0 60px rgba(0, 0, 0, 0.7);
  }
  .mobile-close-btn {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 44px;
    height: 44px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    border: none;
    color: var(--muted);
    cursor: pointer;
    transition: var(--transition-smooth);
  }
  .mobile-close-btn:hover {
    color: var(--ink);
    background: rgba(148, 163, 184, 0.12);
  }
  .nav-link {
    min-height: 44px;
  }
}
</style>
