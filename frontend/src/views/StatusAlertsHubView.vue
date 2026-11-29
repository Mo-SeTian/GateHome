<template>
  <div class="report-page status-alerts-hub animate-fade-in">
    <header class="hub-header">
      <div class="hub-heading">
        <h1>状态与告警</h1>
        <p>统一监控系统资源、监听端口、服务端通知记录与故障告警推送</p>
      </div>
      <nav class="hub-tabs hub-tabs-3" role="tablist" aria-label="状态与告警子页面">
        <router-link
          to="/runtime"
          role="tab"
          :aria-selected="activeTab === 'runtime'"
          class="hub-tab"
          :class="{ active: activeTab === 'runtime' }"
        >
          运行状态
        </router-link>
        <router-link
          to="/runtime/notifications"
          role="tab"
          :aria-selected="activeTab === 'notifications'"
          class="hub-tab"
          :class="{ active: activeTab === 'notifications' }"
        >
          通知记录
          <span v-if="unreadCount" class="hub-tab-badge">{{ unreadCount }}</span>
        </router-link>
        <router-link
          to="/runtime/push"
          role="tab"
          :aria-selected="activeTab === 'push'"
          class="hub-tab"
          :class="{ active: activeTab === 'push' }"
        >
          故障推送
        </router-link>
      </nav>
    </header>

    <RuntimeView v-if="activeTab === 'runtime'" embedded />
    <NotificationsView v-else embedded :mode="activeTab === 'push' ? 'push' : 'history'" />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import RuntimeView from '@/views/RuntimeView.vue'
import NotificationsView from '@/views/NotificationsView.vue'
import { useToast } from '@/composables/useToast'
import '@/styles/reports.css'

const route = useRoute()
const { unreadCount } = useToast()

const activeTab = computed(() => {
  const tab = route.meta.statusTab
  if (tab === 'notifications' || tab === 'push') return tab
  return 'runtime'
})
</script>
