<template>
  <div class="report-page security-hub animate-fade-in">
    <header class="hub-header">
      <div class="hub-heading">
        <h1>访问安全</h1>
        <p>统一管理来源 IP 防火墙策略、WAF Web 防护、速率冻结与远程 IP 规则订阅</p>
      </div>
      <nav class="hub-tabs hub-tabs-2" role="tablist" aria-label="访问安全子页面">
        <router-link
          to="/access"
          role="tab"
          :aria-selected="activeTab === 'firewall'"
          class="hub-tab"
          :class="{ active: activeTab === 'firewall' }"
        >
          防火墙与 WAF
        </router-link>
        <router-link
          to="/access/subscriptions"
          role="tab"
          :aria-selected="activeTab === 'subscriptions'"
          class="hub-tab"
          :class="{ active: activeTab === 'subscriptions' }"
        >
          IP 规则订阅
        </router-link>
      </nav>
    </header>

    <FirewallView v-if="activeTab === 'firewall'" embedded />
    <SubscriptionsView v-else embedded />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import FirewallView from '@/views/FirewallView.vue'
import SubscriptionsView from '@/views/SubscriptionsView.vue'
import '@/styles/reports.css'

const route = useRoute()
const activeTab = computed(() => (route.meta.securityTab === 'subscriptions' ? 'subscriptions' : 'firewall'))
</script>
