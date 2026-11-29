<template>
  <div class="report-page gateway-access-hub animate-fade-in">
    <header class="hub-header">
      <div class="hub-heading">
        <h1>网关接入</h1>
        <p>统一管理 HTTP/HTTPS 反向代理、TCP/UDP 端口转发、动态域名解析与 SSL/TLS 证书</p>
      </div>
      <nav class="hub-tabs hub-tabs-4" role="tablist" aria-label="网关接入子页面">
        <router-link
          to="/routes"
          role="tab"
          :aria-selected="activeTab === 'routes'"
          class="hub-tab"
          :class="{ active: activeTab === 'routes' }"
        >
          反向代理
        </router-link>
        <router-link
          to="/routes/forwards"
          role="tab"
          :aria-selected="activeTab === 'forwards'"
          class="hub-tab"
          :class="{ active: activeTab === 'forwards' }"
        >
          端口转发
        </router-link>
        <router-link
          to="/routes/ddns"
          role="tab"
          :aria-selected="activeTab === 'ddns'"
          class="hub-tab"
          :class="{ active: activeTab === 'ddns' }"
        >
          动态域名
        </router-link>
        <router-link
          to="/routes/certificates"
          role="tab"
          :aria-selected="activeTab === 'certificates'"
          class="hub-tab"
          :class="{ active: activeTab === 'certificates' }"
        >
          SSL 证书
          <span v-if="certificatesExpiring" class="hub-tab-badge" title="30 天内到期或已过期">{{
            certificatesExpiring
          }}</span>
        </router-link>
      </nav>
    </header>

    <RoutesView v-if="activeTab === 'routes'" embedded />
    <ForwardsView v-else-if="activeTab === 'forwards'" embedded />
    <DdnsView v-else-if="activeTab === 'ddns'" embedded />
    <CertificatesView v-else embedded />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import RoutesView from '@/views/RoutesView.vue'
import ForwardsView from '@/views/ForwardsView.vue'
import DdnsView from '@/views/DdnsView.vue'
import CertificatesView from '@/views/CertificatesView.vue'
import { useGatewayStatus } from '@/composables/useGatewayStatus'
import '@/styles/reports.css'

const route = useRoute()
const { gatewayStatus } = useGatewayStatus()

const activeTab = computed(() => {
  const tab = route.meta.gatewayTab
  if (tab === 'forwards' || tab === 'ddns' || tab === 'certificates') return tab
  return 'routes'
})

const certificatesExpiring = computed(() =>
  (gatewayStatus.value?.certificates ?? []).filter(
    (cert) => cert.ready && Date.parse(cert.not_after) <= Date.now() + 30 * 86400000
  ).length
)
</script>
