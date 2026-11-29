<template>
  <div class="report-page system-settings-hub animate-fade-in">
    <header class="hub-header">
      <div class="hub-heading">
        <h1>系统设置</h1>
        <p>统一管理系统参数、备份恢复与版本更新</p>
      </div>
      <nav class="hub-tabs hub-tabs-3" role="tablist" aria-label="系统设置子页面">
        <router-link
          to="/settings"
          role="tab"
          :aria-selected="activeTab === 'settings'"
          class="hub-tab"
          :class="{ active: activeTab === 'settings' }"
        >
          设置
        </router-link>
        <router-link
          to="/settings/backups"
          role="tab"
          :aria-selected="activeTab === 'backups'"
          class="hub-tab"
          :class="{ active: activeTab === 'backups' }"
        >
          备份与恢复
        </router-link>
        <router-link
          to="/settings/updates"
          role="tab"
          :aria-selected="activeTab === 'updates'"
          class="hub-tab"
          :class="{ active: activeTab === 'updates' }"
        >
          更新
        </router-link>
      </nav>
    </header>

    <SettingsView v-if="activeTab === 'settings'" embedded />
    <BackupsView v-else-if="activeTab === 'backups'" embedded />
    <UpdatesView v-else embedded />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import SettingsView from '@/views/SettingsView.vue'
import BackupsView from '@/views/BackupsView.vue'
import UpdatesView from '@/views/UpdatesView.vue'
import '@/styles/reports.css'

const route = useRoute()
const activeTab = computed(() => {
  const tab = route.meta.settingsTab
  if (tab === 'backups' || tab === 'updates') return tab
  return 'settings'
})
</script>
