<template>
  <div class="report-page nav-icons-hub animate-fade-in">
    <header class="hub-header">
      <div class="hub-heading">
        <h1>导航与图标</h1>
        <p>统一管理 SunPanel 浏览器首页服务、登录密码与站点图标素材库</p>
      </div>
      <nav class="hub-tabs hub-tabs-2" role="tablist" aria-label="导航与图标子页面">
        <router-link
          to="/sunpanel"
          role="tab"
          :aria-selected="activeTab === 'sunpanel'"
          class="hub-tab"
          :class="{ active: activeTab === 'sunpanel' }"
        >
          浏览器首页
        </router-link>
        <router-link
          to="/sunpanel/icons"
          role="tab"
          :aria-selected="activeTab === 'icons'"
          class="hub-tab"
          :class="{ active: activeTab === 'icons' }"
        >
          图标库
        </router-link>
      </nav>
    </header>

    <SunPanelView v-if="activeTab === 'sunpanel'" embedded />
    <IconsView v-else embedded />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import SunPanelView from '@/views/SunPanelView.vue'
import IconsView from '@/views/IconsView.vue'
import '@/styles/reports.css'

const route = useRoute()
const activeTab = computed(() => (route.meta.navTab === 'icons' ? 'icons' : 'sunpanel'))
</script>
