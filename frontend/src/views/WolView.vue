<template>
  <div class="report-page wol-page animate-fade-in">
    <header class="page-head">
      <div class="page-head-row">
        <div class="page-head-title">
          <h1>局域网主机</h1>
          <p class="page-sub">
            远程 Wake-on-LAN 唤醒、Windows 托盘小软件汇报、在线时长与硬件状态监控
          </p>
        </div>
        <div class="wol-header-actions">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="arpLoading" @click="openArpImport">
            <Radar :size="15" aria-hidden="true" />
            <span>从局域网 ARP 导入</span>
          </button>
          <button type="button" class="btn btn-primary btn-sm" @click="openDevice()">
            <Plus :size="15" aria-hidden="true" />
            <span>新增主机</span>
          </button>
        </div>
      </div>
    </header>

    <div v-if="devices.length" class="wol-toolbar">
      <div class="wol-filters" role="group" aria-label="主机状态筛选">
        <button
          v-for="tab in filterTabs"
          :key="tab.id"
          type="button"
          class="wol-filter-pill"
          :class="{ active: statusFilter === tab.id }"
          @click="statusFilter = tab.id"
        >
          {{ tab.label }} <span class="mono">{{ tab.count }}</span>
        </button>
      </div>
      <div class="wol-toolbar-right">
        <span v-if="lastUpdatedAt" class="refresh-hint mono">最近刷新 {{ lastUpdatedAt }}</span>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="refreshing" @click="refreshTelemetry(true)">
          <RefreshCw :size="14" :class="{ spin: refreshing }" aria-hidden="true" />
          <span>{{ refreshing ? '刷新中…' : '立即刷新' }}</span>
        </button>
      </div>
    </div>

    <p v-if="error" class="report-error" role="alert">{{ error }}</p>

    <!-- Host Switcher Strip -->
    <section v-if="filteredDevices.length" class="host-strip" aria-label="局域网主机切换栏">
      <button
        v-for="dev in filteredDevices"
        :key="dev.id"
        type="button"
        class="host-tab"
        :class="{ active: activeDevice?.id === dev.id }"
        @click="activeHostId = dev.id"
      >
        <div class="host-tab-top">
          <span class="host-tab-name">
            <span class="status-dot" :class="`dot-${deviceState(dev)}`" aria-hidden="true"></span>
            <component :is="iconFor(dev.icon)" :size="15" aria-hidden="true" />
            <span class="host-name-ellipsis">{{ dev.name }}</span>
          </span>
          <span class="badge" :class="badgeClassFor(dev)">{{ statusLabelFor(dev) }}</span>
        </div>
        <div class="host-tab-meta">
          <span class="mono">{{ dev.ip || hostTele(dev.id)?.reported_ip || dev.mac }}</span>
          <span class="mono">{{ hostTabSummary(dev) }}</span>
        </div>
      </button>
    </section>

    <!-- Active Host Detail Dashboard -->
    <template v-if="activeDevice">
      <!-- KPI Row -->
      <section class="kpi-grid" aria-label="主机在线统计概览">
        <SpotlightCard class="kpi-card">
          <div class="kpi-label">
            <span>当前连续开机</span>
            <span>{{ activeTele.source === 'agent' ? 'Agent' : '探活' }}</span>
          </div>
          <div class="kpi-val" :class="activeState === 'online' ? 'ok' : 'warn'">
            {{ activeState === 'online' ? formatDuration(activeTele.uptime_seconds) : '已离线' }}
          </div>
          <div class="kpi-sub">
            <template v-if="activeState === 'online' && activeTele.boot_time">
              启动于 {{ formatShortTime(activeTele.boot_time) }}
            </template>
            <template v-else-if="activeDevice.last_woken_at">
              上次唤醒 {{ reportDate(activeDevice.last_woken_at) }}
            </template>
            <template v-else>等待开机或唤醒</template>
          </div>
        </SpotlightCard>

        <SpotlightCard class="kpi-card">
          <div class="kpi-label">
            <span>今日在线时长</span>
            <span class="mono">开机 {{ activeTele.today_boots || 0 }} 次</span>
          </div>
          <div class="kpi-val">{{ formatDuration(activeTele.today_online_sec) }}</div>
          <div class="kpi-sub">按自启心跳与探活自动累计</div>
        </SpotlightCard>

        <SpotlightCard class="kpi-card">
          <div class="kpi-label">
            <span>近 7 天累计</span>
            <span class="mono">共 {{ activeTele.week_boots || 0 }} 次</span>
          </div>
          <div class="kpi-val">{{ formatHoursTotal(activeTele.week_online_sec) }}</div>
          <div class="kpi-sub">日均开机 {{ formatAvgHours(activeTele.week_online_sec) }}</div>
        </SpotlightCard>

        <SpotlightCard class="kpi-card">
          <div class="kpi-label">
            <span>状态采集方式</span>
            <span class="mono">{{ activeDevice.monitor_mode === 'agent' ? 'Agent' : 'TCP 探测' }}</span>
          </div>
          <div class="kpi-val kpi-val-sm">
            {{ statusChannelHeadline(activeDevice, activeTele) }}
          </div>
          <div class="kpi-sub mono">{{ statusChannelSub(activeDevice, activeTele) }}</div>
        </SpotlightCard>
      </section>

      <!-- Hero + Hardware Metrics -->
      <SpotlightCard class="hero-panel">
        <div class="hero-top">
          <div class="hero-id">
            <div class="wol-icon-box" :class="`tone-${activeState}`">
              <component :is="iconFor(activeDevice.icon)" :size="20" aria-hidden="true" />
            </div>
            <div class="hero-title-col">
              <div class="hero-title">
                <h2>{{ activeDevice.name }}</h2>
                <span class="badge" :class="badgeClassFor(activeDevice)">{{ statusLabelFor(activeDevice) }}</span>
                <span class="badge badge-neutral">{{ activeDevice.monitor_mode === 'agent' ? 'Windows 小软件监控' : 'TCP 端口探测' }}</span>
              </div>
              <div class="hero-specs mono">
                <span v-if="activeTele.os">{{ activeTele.os }}</span>
                <span v-if="activeTele.hostname">主机名 {{ activeTele.hostname }}</span>
                <span>MAC {{ activeDevice.mac }}</span>
                <span v-if="activeDevice.ip || activeTele.reported_ip">IP {{ activeDevice.ip || activeTele.reported_ip }}</span>
                <span v-if="activeTele.agent_version">{{ activeTele.agent_version }}</span>
              </div>
            </div>
          </div>

          <div class="hero-actions">
            <button
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="waking[activeDevice.id]"
              @click="wakeDevice(activeDevice)"
            >
              <Power :size="14" aria-hidden="true" />
              <span>{{ waking[activeDevice.id] ? `唤醒中 (${wakeElapsed[activeDevice.id] || 0}s)` : '一键唤醒' }}</span>
            </button>
            <button type="button" class="btn btn-secondary btn-sm" @click="openAgentModal(activeDevice)">
              <Terminal :size="14" aria-hidden="true" />
              <span>Windows 小软件</span>
            </button>
            <a
              v-if="linkedURL(activeDevice)"
              :href="linkedURL(activeDevice)"
              target="_blank"
              rel="noopener noreferrer"
              class="btn btn-secondary btn-sm"
            >
              <ExternalLink :size="14" aria-hidden="true" />
              <span>打开服务</span>
            </a>
            <button type="button" class="btn btn-ghost btn-sm" aria-label="编辑主机" @click="openDevice(activeDevice)">
              <Edit3 :size="14" aria-hidden="true" />
            </button>
            <button type="button" class="btn btn-ghost btn-sm text-bad" aria-label="删除主机" @click="removeDevice(activeDevice)">
              <Trash2 :size="14" aria-hidden="true" />
            </button>
          </div>
        </div>

        <template v-if="hasAgentMetrics(activeTele)">
          <!-- 4 Hardware Metric Cards -->
          <div class="hw-grid">
            <!-- CPU -->
            <div class="hw-box">
              <div class="hw-head">
                <span class="hw-name">CPU 处理器</span>
                <span class="hw-big mono">{{ fmtPct(activeTele.cpu?.usage) }}%</span>
              </div>
              <div class="hw-model">{{ activeTele.cpu?.model || '处理器信息待识别' }}</div>
              <div class="meter-bar">
                <div class="meter-fill" :class="usageTone(activeTele.cpu?.usage)" :style="{ width: pctWidth(activeTele.cpu?.usage) }"></div>
              </div>
              <div class="hw-facts mono">
                <span v-if="activeTele.cpu?.cores">{{ activeTele.cpu.cores }} 核 / {{ activeTele.cpu.threads || activeTele.cpu.cores }} 线程</span>
                <span v-if="activeTele.cpu?.freq_ghz">主频 {{ activeTele.cpu.freq_ghz }} GHz</span>
                <span v-if="activeTele.cpu?.temp_c">温度 {{ activeTele.cpu.temp_c }} °C</span>
              </div>
            </div>

            <!-- GPU -->
            <div class="hw-box">
              <div class="hw-head">
                <span class="hw-name">GPU 显卡</span>
                <span class="hw-big mono">{{ activeTele.gpu?.vram_total_gb || activeTele.gpu?.usage ? `${fmtPct(activeTele.gpu?.usage)}%` : '待机/核显' }}</span>
              </div>
              <div class="hw-model">{{ activeTele.gpu?.model || '未检测到独立显卡传感器' }}</div>
              <div class="meter-bar">
                <div class="meter-fill orange" :style="{ width: pctWidth(activeTele.gpu?.usage) }"></div>
              </div>
              <div class="hw-facts mono">
                <span v-if="activeTele.gpu?.vram_total_gb">显存 {{ activeTele.gpu.vram_used_gb }} / {{ activeTele.gpu.vram_total_gb }} GB</span>
                <span v-if="activeTele.gpu?.temp_c">温度 {{ activeTele.gpu.temp_c }} °C</span>
                <span v-if="activeTele.gpu?.power_w">功耗 {{ activeTele.gpu.power_w }} W</span>
                <span v-if="!activeTele.gpu?.vram_total_gb && !activeTele.gpu?.temp_c">安装 NVIDIA 驱动后自动采集显存与功耗</span>
              </div>
            </div>

            <!-- RAM -->
            <div class="hw-box">
              <div class="hw-head">
                <span class="hw-name">内存 RAM</span>
                <span class="hw-big mono">{{ fmtPct(activeTele.ram?.usage) }}%</span>
              </div>
              <div class="hw-model mono">
                {{ activeTele.ram?.used_gb || 0 }} GB / {{ activeTele.ram?.total_gb || 0 }} GB
              </div>
              <div class="meter-bar">
                <div class="meter-fill ok" :style="{ width: pctWidth(activeTele.ram?.usage) }"></div>
              </div>
              <div class="hw-facts mono">
                <span>{{ activeTele.ram?.spec || '物理内存已用比率' }}</span>
              </div>
            </div>

            <!-- Disks & Network -->
            <div class="hw-box">
              <div class="hw-head">
                <span class="hw-name">磁盘与网络吞吐</span>
                <span class="hw-facts mono">↓ {{ fmtRate(activeTele.net?.rx_mbps) }} · ↑ {{ fmtRate(activeTele.net?.tx_mbps) }} MB/s</span>
              </div>
              <div v-if="activeTele.disks?.length" class="disk-rows">
                <div v-for="disk in activeTele.disks.slice(0, 4)" :key="disk.mount || disk.label" class="disk-row">
                  <div class="disk-row-top">
                    <span>{{ disk.label }}</span>
                    <span>{{ disk.used_gb }} / {{ disk.total_gb }} GB ({{ fmtPct(disk.usage) }}%)</span>
                  </div>
                  <div class="meter-bar">
                    <div class="meter-fill" :class="usageTone(disk.usage)" :style="{ width: pctWidth(disk.usage) }"></div>
                  </div>
                </div>
              </div>
              <p v-else class="form-note">暂无固定磁盘数据，等待下次 Agent 上报。</p>
            </div>
          </div>

          <!-- Real-Time Sparkline Chart -->
          <div class="spark-box">
            <div class="spark-head">
              <strong>近期负载曲线（最近 {{ activeTele.samples?.length || 0 }} 次心跳采样）</strong>
              <div class="spark-toggles">
                <button
                  type="button"
                  class="spark-pill"
                  :class="{ off: !seriesVisible.cpu }"
                  @click="seriesVisible.cpu = !seriesVisible.cpu"
                >
                  <span class="dot-sm" style="background: #6366f1"></span>
                  <span>CPU {{ fmtPct(activeTele.cpu?.usage) }}%</span>
                </button>
                <button
                  type="button"
                  class="spark-pill"
                  :class="{ off: !seriesVisible.gpu }"
                  @click="seriesVisible.gpu = !seriesVisible.gpu"
                >
                  <span class="dot-sm" style="background: #f97316"></span>
                  <span>GPU {{ fmtPct(activeTele.gpu?.usage) }}%</span>
                </button>
                <button
                  type="button"
                  class="spark-pill"
                  :class="{ off: !seriesVisible.ram }"
                  @click="seriesVisible.ram = !seriesVisible.ram"
                >
                  <span class="dot-sm" style="background: #10b981"></span>
                  <span>内存 {{ fmtPct(activeTele.ram?.usage) }}%</span>
                </button>
              </div>
            </div>
            <svg v-if="(activeTele.samples?.length || 0) >= 2" viewBox="0 0 600 120" preserveAspectRatio="none" class="spark-svg" role="img" aria-label="CPU GPU 内存占用趋势图">
              <line x1="0" y1="30" x2="600" y2="30" class="spark-grid-line" vector-effect="non-scaling-stroke" />
              <line x1="0" y1="60" x2="600" y2="60" class="spark-grid-line" vector-effect="non-scaling-stroke" />
              <line x1="0" y1="90" x2="600" y2="90" class="spark-grid-line" vector-effect="non-scaling-stroke" />
              <polyline
                v-if="seriesVisible.cpu"
                :points="sparkPoints(activeTele.samples, 'cpu')"
                fill="none"
                stroke="#6366f1"
                stroke-width="2.4"
                stroke-linecap="round"
                stroke-linejoin="round"
                vector-effect="non-scaling-stroke"
              />
              <polyline
                v-if="seriesVisible.gpu"
                :points="sparkPoints(activeTele.samples, 'gpu')"
                fill="none"
                stroke="#f97316"
                stroke-width="2.2"
                stroke-linecap="round"
                stroke-linejoin="round"
                vector-effect="non-scaling-stroke"
              />
              <polyline
                v-if="seriesVisible.ram"
                :points="sparkPoints(activeTele.samples, 'ram')"
                fill="none"
                stroke="#10b981"
                stroke-width="2.2"
                stroke-linecap="round"
                stroke-linejoin="round"
                vector-effect="non-scaling-stroke"
              />
            </svg>
            <p v-else class="form-note">已记录 {{ activeTele.samples?.length || 0 }} 个采样点，收到 2 次以上心跳后自动绘制实时折线图。</p>
          </div>
        </template>

        <!-- Agent / Probe Fallback Banner -->
        <div v-else class="fallback-banner">
          <div>
            <h3>{{ activeDevice.monitor_mode === 'agent' ? 'Windows 小软件尚未连接（等待首次上报）' : '当前主机使用无侵入 TCP 探活模式' }}</h3>
            <p>
              {{ activeDevice.monitor_mode === 'agent'
                ? '请在目标 Windows 电脑运行下方小软件并完成令牌配置；运行后会在右下角系统托盘显示图标，支持右键手动勾选开机自启，并持续汇报 CPU、GPU、内存、磁盘与在线时长。'
                : 'GateHome 会持续探测端口并记录开机时长与次数；如需查看 CPU、GPU 温度功耗、内存与磁盘详情，可在目标 Windows 电脑安装托盘小软件。' }}
            </p>
          </div>
          <button type="button" class="btn btn-primary btn-sm" @click="openAgentModal(activeDevice)">
            <Terminal :size="14" aria-hidden="true" />
            <span>部署 Windows 小软件</span>
          </button>
        </div>
      </SpotlightCard>

      <!-- Bottom Split: Year/Month Bar Chart + Power Sessions Timeline -->
      <section class="split-grid">
        <SpotlightCard class="split-card">
          <div class="sec-head">
            <div class="sec-title-wrap">
              <h3>在线时长与开机次数</h3>
              <span class="sum-pill mono">{{ monthSummary.label }} {{ formatHoursTotal(monthSummary.totalSec) }} · {{ monthSummary.totalBoots }}次</span>
            </div>
            <div class="ym-bar" role="group" aria-label="选择统计年月">
              <button type="button" class="ym-btn" aria-label="上个月" @click="prevMonth">‹</button>
              <select v-model.number="selectedYear" class="ym-select" aria-label="选择年份">
                <option v-for="y in yearOptions" :key="y" :value="y">{{ y }}年</option>
              </select>
              <select v-model.number="selectedMonth" class="ym-select" aria-label="选择月份">
                <option v-for="m in 12" :key="m" :value="m">{{ m }}月</option>
              </select>
              <button type="button" class="ym-btn" aria-label="下个月" :disabled="isCurrentMonth" @click="nextMonth">›</button>
              <button type="button" class="ym-btn ym-today" @click="goCurrentMonth">本月</button>
            </div>
          </div>

          <div class="bar-chart-box compact">
            <div class="bar-yaxis mono" aria-hidden="true">
              <span v-for="tick in barYTicks" :key="tick">{{ tick }}</span>
            </div>
            <div class="bar-plot">
              <div class="bar-gridlines" aria-hidden="true">
                <span></span>
                <span></span>
                <span></span>
              </div>
              <div class="bar-chart compact" role="group" aria-label="按日在线时长柱状图">
                <button
                  v-for="(bar, idx) in monthBars"
                  :key="bar.date"
                  type="button"
                  class="bar-col"
                  :class="{ sel: inspectedDayBar?.date === bar.date, 'user-sel': selectedDate === bar.date }"
                  :title="`${bar.date} · 在线 ${formatDuration(bar.online_seconds)} · 开机 ${bar.boot_count} 次（点击查看当日记录）`"
                  :aria-pressed="selectedDate === bar.date"
                  @click="selectChartDay(bar)"
                >
                  <span class="bar-track">
                    <span class="bar-pill" :style="{ height: barHeightPct(bar) }"></span>
                  </span>
                  <span class="bar-lbl">{{ barLabelText(bar, idx) }}</span>
                </button>
              </div>
            </div>
          </div>

          <div v-if="inspectedDayBar" class="sel-summary">
            <span class="mono">
              {{ inspectedDayBar.date }}{{ inspectedDayBar.isToday ? '（今日）' : '' }}
              <span v-if="selectedDate === inspectedDayBar.date" class="sel-hint">· 已筛选右侧记录</span>
            </span>
            <span class="mono">
              在线 <strong>{{ formatDuration(inspectedDayBar.online_seconds) }}</strong> · 开机 <strong>{{ inspectedDayBar.boot_count }}</strong> 次
            </span>
          </div>
        </SpotlightCard>

        <SpotlightCard class="split-card">
          <div class="sec-head">
            <h3>开关机记录</h3>
            <div class="sess-badges">
              <template v-if="selectedDate">
                <span class="badge badge-brand mono">{{ selectedDate.slice(5) }} 当日 ({{ displayedSessions.length }})</span>
                <button type="button" class="ym-btn ym-clear" @click="selectedDate = ''">查看全部</button>
              </template>
              <span v-else class="badge badge-neutral">最近 {{ activeTele.sessions?.length || 0 }} 次</span>
            </div>
          </div>
          <div v-if="displayedSessions.length" class="timeline">
            <div v-for="(sess, idx) in displayedSessions" :key="sess.started_at + idx" class="tl-row">
              <span class="tl-dot" :class="{ on: sess.running }" aria-hidden="true"></span>
              <div class="tl-main">
                <div class="tl-time">
                  {{ formatShortTime(sess.started_at) }} → {{ sess.running ? '运行中' : formatShortTime(sess.ended_at) }}
                </div>
                <div class="tl-sub">{{ sess.via }}</div>
              </div>
              <span class="tl-dur">{{ formatDuration(sess.duration_sec) }}</span>
            </div>
          </div>
          <div v-else class="empty-sessions">
            <p class="form-note">
              {{ selectedDate ? `${selectedDate} 暂无开关机记录。` : '暂无开关机历史记录，主机上线后会自动生成时间线。' }}
            </p>
            <button v-if="selectedDate" type="button" class="ym-btn" @click="selectedDate = ''">显示最近记录</button>
          </div>

          <label class="notify-row toggle-row">
            <span>开机 / 关机离线时推送告警通知</span>
            <input
              type="checkbox"
              :checked="Boolean(activeDevice.notify_power)"
              :disabled="togglingNotify"
              @change="togglePowerNotify(activeDevice, $event.target.checked)"
            />
          </label>
        </SpotlightCard>
      </section>
    </template>

    <!-- Empty State -->
    <SpotlightCard v-else class="report-panel wol-empty">
      <Power :size="32" class="empty-icon" aria-hidden="true" />
      <p class="empty-title">{{ devices.length ? '当前筛选条件下没有主机' : '尚未添加任何局域网主机' }}</p>
      <p class="report-note">点击右上角「从局域网 ARP 导入」或「新增主机」，填入 MAC 地址或部署 Windows 小软件即可开始管理。</p>
      <div class="wol-empty-actions">
        <button type="button" class="btn btn-secondary btn-sm" @click="openArpImport">从 ARP 导入</button>
        <button type="button" class="btn btn-primary btn-sm" @click="openDevice()">新增主机</button>
      </div>
    </SpotlightCard>

    <!-- Windows Agent Deploy Modal -->
    <dialog ref="agentDialog" class="modal-dialog agent-dialog" aria-labelledby="agent-dialog-title">
      <div class="modal-header">
        <div>
          <h2 id="agent-dialog-title" class="modal-title">Windows 小软件部署与托盘自启</h2>
          <p class="form-note">纯 Go 单文件系统托盘程序（无黑框），支持桌面右下角显示状态图标，并可右键随时勾选或取消「开机自动启动」</p>
        </div>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="agentDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <div v-if="agentDevice" class="modal-body">
        <div class="form-row-2">
          <label class="form-group">
            目标主机
            <input class="form-input" :value="agentDevice.name" readonly />
          </label>
          <label class="form-group">
            GateHome 上报地址（Windows 需可访问此地址）
            <input v-model.trim="agentServerURL" class="form-input mono" placeholder="https://your-gatehome:18443" />
          </label>
        </div>

        <div class="token-row">
          <div class="token-meta">
            <span class="token-label">主机通讯令牌（Agent Token）</span>
            <code class="mono token-val">{{ agentDevice.agent_token || '尚未生成' }}</code>
          </div>
          <div class="token-actions">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="!agentDevice.agent_token" @click="copyValue(agentDevice.agent_token, '已复制主机令牌')">
              <Copy :size="13" aria-hidden="true" /> 复制
            </button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="rotatingToken" @click="rotateToken(agentDevice)">
              <RefreshCw :size="13" :class="{ spin: rotatingToken }" aria-hidden="true" /> {{ rotatingToken ? '重置中…' : '重置令牌' }}
            </button>
          </div>
        </div>

        <div class="form-group">
          <span>方式一：在 Windows PowerShell 中一键安装并设置开机自启</span>
          <div class="code-box mono">{{ powershellOneLiner }}</div>
          <div class="inline-actions">
            <button type="button" class="btn btn-primary btn-sm" @click="copyValue(powershellOneLiner, '已复制 PowerShell 一键安装命令')">
              <Copy :size="13" aria-hidden="true" /> 复制安装命令
            </button>
            <a :href="adminApi.wolAgentInstallScriptURL(agentDevice.id, agentServerURL)" class="btn btn-secondary btn-sm">
              <Download :size="13" aria-hidden="true" /> 下载 install.ps1
            </a>
            <a :href="adminApi.wolAgentDownloadURL()" class="btn btn-secondary btn-sm">
              <Download :size="13" aria-hidden="true" /> 下载 .exe 程序
            </a>
          </div>
        </div>

        <div class="form-group">
          <span>方式二：手动放置同级配置文件 agent.json（下载上方 .exe 后双击前放入同目录）</span>
          <div class="code-box mono">{{ agentJsonPreview }}</div>
          <div class="inline-actions">
            <button type="button" class="btn btn-secondary btn-sm" @click="copyValue(agentJsonPreview, '已复制 agent.json 配置')">
              <Copy :size="13" aria-hidden="true" /> 复制 agent.json
            </button>
            <span class="form-note">手动设置自启命令：<code>gatehome-agent-windows-amd64.exe -install</code></span>
          </div>
        </div>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-primary" @click="agentDialog?.close()">完成</button>
      </footer>
    </dialog>

    <!-- Add / Edit Device Dialog -->
    <dialog ref="editDialog" class="modal-dialog wol-dialog" aria-labelledby="wol-dialog-title">
      <div class="modal-header">
        <h2 id="wol-dialog-title" class="modal-title">{{ editingId ? '编辑主机' : '新增主机' }}</h2>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="editDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <form id="wol-device-form" class="modal-body" @submit.prevent="saveDevice">
        <p v-if="formError" class="report-error" role="alert">{{ formError }}</p>
        <div class="form-row-2">
          <label class="form-group">
            主机名称
            <input v-model.trim="draft.name" name="name" class="form-input" required maxlength="100" placeholder="例如：书房主力 PC / 主力 PVE" />
          </label>
          <label class="form-group">
            设备类型
            <select v-model="draft.icon" name="icon" class="form-select">
              <option value="desktop">Windows 台式机 / PC</option>
              <option value="server">服务器 / PVE</option>
              <option value="nas">NAS 存储</option>
              <option value="vm">工控机 / 其他</option>
            </select>
          </label>
        </div>

        <div class="form-row-2">
          <label class="form-group">
            网卡 MAC 地址
            <input v-model.trim="draft.mac" name="mac" class="form-input mono" required maxlength="32" placeholder="AA:BB:CC:DD:EE:FF" />
          </label>
          <label class="form-group">
            广播地址（可选）
            <input v-model.trim="draft.broadcast" name="broadcast" class="form-input mono" maxlength="64" placeholder="默认 255.255.255.255:9" />
          </label>
        </div>

        <div class="form-row-2">
          <label class="form-group">
            局域网 IP（可选，用于探活或标识）
            <input v-model.trim="draft.ip" name="ip" class="form-input mono" maxlength="64" placeholder="例如：192.168.2.88" />
          </label>
          <label class="form-group">
            探测 TCP 端口（留空自动探测常用端口）
            <input v-model.number="draft.probe_port" name="probe_port" type="number" class="form-input mono" min="0" max="65535" placeholder="例如：3389 / 8006 / 22" />
          </label>
        </div>

        <div class="port-presets">
          <span class="preset-label">快捷端口：</span>
          <button v-for="p in portPresets" :key="p.port" type="button" class="preset-chip" @click="draft.probe_port = p.port">
            {{ p.label }} ({{ p.port }})
          </button>
          <button type="button" class="preset-chip" @click="draft.probe_port = 0">自动</button>
        </div>

        <div class="form-row-2">
          <label class="form-group">
            状态监控模式
            <select v-model="draft.monitor_mode" name="monitor_mode" class="form-select">
              <option value="agent">Windows 小软件自启汇报（硬件 + 精确在线时长）</option>
              <option value="probe">TCP 端口无侵入探活（PVE / NAS 等适用）</option>
            </select>
          </label>
          <label class="form-group">
            Agent 上报周期（秒，10–300）
            <input v-model.number="draft.report_interval" name="report_interval" type="number" class="form-input mono" min="10" max="300" />
          </label>
        </div>

        <label class="form-group">
          关联反代服务（可选，在线后可直接打开）
          <select v-model="draft.route_id" name="route_id" class="form-select">
            <option value="">不关联</option>
            <option v-for="r in routeOptions" :key="r.id" :value="r.id">{{ r.label }}</option>
          </select>
        </label>

        <label class="form-group">
          备注（可选）
          <input v-model.trim="draft.notes" name="notes" class="form-input" maxlength="300" placeholder="例如：BIOS 已开启 Wake on PCI-E" />
        </label>

        <label class="notify-row toggle-row inline-check">
          <span>开关机状态变化时推送告警通知</span>
          <input v-model="draft.notify_power" type="checkbox" />
        </label>
      </form>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="editDialog?.close()">取消</button>
        <button type="submit" form="wol-device-form" class="btn btn-primary" :disabled="saving">
          {{ saving ? '保存中…' : '保存主机' }}
        </button>
      </footer>
    </dialog>

    <!-- ARP Import Dialog -->
    <dialog ref="arpDialog" class="modal-dialog arp-dialog" aria-labelledby="arp-dialog-title">
      <div class="modal-header">
        <div>
          <h2 id="arp-dialog-title" class="modal-title">从局域网 ARP 邻居表导入</h2>
          <p class="form-note">读取 GateHome 所在宿主机的近期局域网 ARP 缓存，点击即可快速导入 MAC</p>
        </div>
        <button type="button" class="close-modal-btn" aria-label="关闭" @click="arpDialog?.close()">
          <X :size="18" />
        </button>
      </div>
      <div class="modal-body">
        <p v-if="arpError" class="report-error" role="alert">{{ arpError }}</p>
        <p v-if="arpLoading" class="form-note" role="status">正在读取局域网 ARP 邻居表…</p>
        <ReportTableScroll v-else-if="neighbors.length" label="ARP 邻居列表">
          <table class="report-table">
            <thead>
              <tr>
                <th>局域网 IP</th>
                <th>MAC 地址</th>
                <th>网卡接口</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="n in neighbors" :key="n.mac + n.ip">
                <td class="mono">{{ n.ip }}</td>
                <td class="mono">{{ n.mac }}</td>
                <td class="mono muted-val">{{ n.interface || '—' }}</td>
                <td>
                  <span v-if="knownMACs.has(n.mac.toUpperCase())" class="badge badge-neutral">已添加</span>
                  <button v-else type="button" class="btn btn-secondary btn-sm" @click="importNeighbor(n)">
                    导入配置
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </ReportTableScroll>
        <p v-else class="report-empty">未检测到局域网 ARP 记录（主机离线或尚未与网关通信过）。</p>
      </div>
      <footer class="modal-footer">
        <button type="button" class="btn btn-secondary" :disabled="arpLoading" @click="fetchArpNeighbors">刷新 ARP</button>
        <button type="button" class="btn btn-primary" @click="arpDialog?.close()">完成</button>
      </footer>
    </dialog>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { Copy, Cpu, Download, Edit3, ExternalLink, HardDrive, Monitor, Plus, Power, Radar, RefreshCw, Server, Terminal, Trash2, X } from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import ReportTableScroll from '@/components/ReportTableScroll.vue'
import { adminApi } from '@/api/admin'
import { copyText } from '@/api/clipboard'
import { routeAccessURL } from '@/api/configuration'
import { reportDate } from '@/api/reports'
import { useGatewayStatus } from '@/composables/useGatewayStatus'
import { useToast } from '@/composables/useToast'
import '@/styles/reports.css'

const toast = useToast()
const { gatewayConfig, refreshConfig } = useGatewayStatus()
const controller = new AbortController()

const devices = ref([])
const telemetry = ref({})
const error = ref('')
const statusFilter = ref('all')
const refreshing = ref(false)
const lastUpdatedAt = ref('')
const activeHostId = ref('')
const nowRef = new Date()
const selectedYear = ref(nowRef.getFullYear())
const selectedMonth = ref(nowRef.getMonth() + 1)
const selectedDate = ref('')
const togglingNotify = ref(false)

const seriesVisible = reactive({ cpu: true, gpu: true, ram: true })

const editDialog = ref(null)
const editingId = ref('')
const saving = ref(false)
const formError = ref('')
const draft = reactive({
  name: '',
  icon: 'desktop',
  mac: '',
  broadcast: '',
  ip: '',
  probe_port: 0,
  route_id: '',
  notes: '',
  monitor_mode: 'agent',
  report_interval: 30,
  notify_power: true
})

const agentDialog = ref(null)
const agentDeviceId = ref('')
const agentServerURL = ref(typeof window !== 'undefined' ? window.location.origin : 'https://192.168.1.1:18443')
const rotatingToken = ref(false)

const arpDialog = ref(null)
const arpLoading = ref(false)
const arpError = ref('')
const neighbors = ref([])

const waking = reactive({})
const wakeElapsed = reactive({})
const wakeTimers = new Map()
let pollTimer = null

const portPresets = [
  { label: 'RDP', port: 3389 },
  { label: 'PVE', port: 8006 },
  { label: 'SSH', port: 22 },
  { label: 'SMB', port: 445 },
  { label: 'HTTP', port: 80 }
]

const knownMACs = computed(() => new Set(devices.value.map(d => String(d.mac || '').toUpperCase())))

const routeOptions = computed(() => {
  const cfg = gatewayConfig.value
  if (!cfg?.routes?.length) return []
  return cfg.routes.map(r => ({
    id: r.id,
    label: `${r.name || r.host} (${r.host})`
  }))
})

function hostTele(id) {
  return telemetry.value?.[id] || {}
}

function deviceState(device) {
  if (waking[device.id]) return 'waking'
  return hostTele(device.id)?.state || (device.ip ? 'offline' : 'unknown')
}

const filterTabs = computed(() => {
  let online = 0
  let offline = 0
  for (const d of devices.value) {
    const st = hostTele(d.id)?.state || (d.ip ? 'offline' : 'unknown')
    if (st === 'online') online += 1
    else if (st === 'offline') offline += 1
  }
  return [
    { id: 'all', label: '全部主机', count: devices.value.length },
    { id: 'online', label: '在线', count: online },
    { id: 'offline', label: '离线', count: offline }
  ]
})

const filteredDevices = computed(() => {
  if (statusFilter.value === 'all') return devices.value
  return devices.value.filter(d => {
    const st = hostTele(d.id)?.state || (d.ip ? 'offline' : 'unknown')
    return st === statusFilter.value
  })
})

watch(filteredDevices, (list) => {
  if (!list.length) {
    activeHostId.value = ''
    return
  }
  if (!list.some(d => d.id === activeHostId.value)) {
    activeHostId.value = list[0].id
  }
}, { immediate: true })

const activeDevice = computed(() => {
  if (!filteredDevices.value.length) return null
  return filteredDevices.value.find(d => d.id === activeHostId.value) || filteredDevices.value[0]
})

const activeTele = computed(() => (activeDevice.value ? hostTele(activeDevice.value.id) : {}))
const activeState = computed(() => (activeDevice.value ? deviceState(activeDevice.value) : 'unknown'))

watch(activeHostId, () => {
  selectedDate.value = ''
})

const agentDevice = computed(() => devices.value.find(d => d.id === agentDeviceId.value) || null)

const powershellOneLiner = computed(() => {
  if (!agentDevice.value) return ''
  const base = (agentServerURL.value || '').replace(/\/+$/, '')
  const tok = agentDevice.value.agent_token || '<待生成>'
  return `irm "${base}/api/agent/install.ps1?token=${encodeURIComponent(tok)}&server=${encodeURIComponent(base)}" | iex`
})

const agentJsonPreview = computed(() => {
  if (!agentDevice.value) return ''
  return JSON.stringify({
    server: (agentServerURL.value || '').replace(/\/+$/, ''),
    token: agentDevice.value.agent_token || '',
    interval_seconds: Number(agentDevice.value.report_interval) || 30
  }, null, 2)
})

function toLocalDateKey(input) {
  const d = input instanceof Date ? input : new Date(input)
  if (Number.isNaN(d.getTime())) return ''
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

const isCurrentMonth = computed(() => {
  const n = new Date()
  return selectedYear.value === n.getFullYear() && selectedMonth.value === n.getMonth() + 1
})

const yearOptions = computed(() => {
  const curY = new Date().getFullYear()
  const set = new Set([curY - 2, curY - 1, curY, selectedYear.value])
  const daily = activeTele.value?.daily || {}
  for (const k of Object.keys(daily)) {
    const y = Number(k.slice(0, 4))
    if (y >= 2020 && y <= curY + 1) set.add(y)
  }
  return Array.from(set).sort((a, b) => a - b)
})

const monthBars = computed(() => {
  const t = activeTele.value
  const dailyMap = { ...(t.daily || {}) }
  for (const b of t.bars_30d || []) {
    if (b?.date && !dailyMap[b.date]) {
      dailyMap[b.date] = { date: b.date, online_seconds: b.online_seconds || 0, boot_count: b.boot_count || 0 }
    }
  }
  const y = selectedYear.value
  const m = selectedMonth.value
  const days = new Date(y, m, 0).getDate()
  const todayKey = toLocalDateKey(new Date())
  const out = []
  for (let d = 1; d <= days; d++) {
    const dateKey = `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`
    const stat = dailyMap[dateKey]
    out.push({
      day: d,
      date: dateKey,
      label: String(d).padStart(2, '0'),
      online_seconds: Number(stat?.online_seconds || 0),
      boot_count: Number(stat?.boot_count || 0),
      isToday: dateKey === todayKey
    })
  }
  return out
})

const monthSummary = computed(() => {
  let totalSec = 0
  let totalBoots = 0
  for (const b of monthBars.value) {
    totalSec += b.online_seconds
    totalBoots += b.boot_count
  }
  const label = isCurrentMonth.value
    ? '本月'
    : `${selectedYear.value}-${String(selectedMonth.value).padStart(2, '0')}`
  return { totalSec, totalBoots, label }
})

const inspectedDayBar = computed(() => {
  const list = monthBars.value
  if (!list.length) return null
  if (selectedDate.value) {
    const found = list.find(b => b.date === selectedDate.value)
    if (found) return found
  }
  const today = list.find(b => b.isToday)
  if (today) return today
  for (let i = list.length - 1; i >= 0; i--) {
    if (list[i].online_seconds > 0 || list[i].boot_count > 0) return list[i]
  }
  return list[0]
})

const displayedSessions = computed(() => {
  const list = activeTele.value?.sessions || []
  if (!selectedDate.value) return list.slice(0, 8)
  const todayKey = toLocalDateKey(new Date())
  return list.filter(s => {
    const startDay = toLocalDateKey(s.started_at)
    const endDay = s.ended_at ? toLocalDateKey(s.ended_at) : (s.running ? todayKey : '')
    return startDay === selectedDate.value || endDay === selectedDate.value
  })
})

const barScaleMax = computed(() => {
  let maxHours = 0
  for (const b of monthBars.value) {
    const h = Number(b.online_seconds || 0) / 3600
    if (h > maxHours) maxHours = h
  }
  if (maxHours <= 1) return 1
  if (maxHours <= 2) return 2
  if (maxHours <= 4) return 4
  if (maxHours <= 8) return 8
  if (maxHours <= 12) return 12
  return 24
})

const barYTicks = computed(() => {
  const max = barScaleMax.value
  const mid = max / 2
  const fmt = v => (Number.isInteger(v) ? `${v}h` : `${v.toFixed(1)}h`)
  return [fmt(max), fmt(mid), '0h']
})

function prevMonth() {
  selectedDate.value = ''
  if (selectedMonth.value <= 1) {
    selectedYear.value -= 1
    selectedMonth.value = 12
  } else {
    selectedMonth.value -= 1
  }
}

function nextMonth() {
  if (isCurrentMonth.value) return
  selectedDate.value = ''
  if (selectedMonth.value >= 12) {
    selectedYear.value += 1
    selectedMonth.value = 1
  } else {
    selectedMonth.value += 1
  }
}

function goCurrentMonth() {
  const n = new Date()
  selectedYear.value = n.getFullYear()
  selectedMonth.value = n.getMonth() + 1
  selectedDate.value = ''
}

function selectChartDay(bar) {
  if (!bar?.date) return
  selectedDate.value = selectedDate.value === bar.date ? '' : bar.date
}

function linkedURL(device) {
  if (!device.route_id || !gatewayConfig.value) return ''
  const route = gatewayConfig.value.routes?.find(r => r.id === device.route_id)
  if (!route) return ''
  const group = gatewayConfig.value.groups?.find(g => g.id === route.group_id)
  return routeAccessURL(route, group, typeof window !== 'undefined' ? window.location : null) || ''
}

function iconFor(kind) {
  if (kind === 'nas') return HardDrive
  if (kind === 'desktop') return Monitor
  if (kind === 'vm') return Cpu
  return Server
}

function badgeClassFor(device) {
  const st = deviceState(device)
  if (st === 'online') return 'badge-ok'
  if (st === 'waking') return 'badge-brand'
  if (st === 'offline') return 'badge-warn'
  return 'badge-neutral'
}

function statusLabelFor(device) {
  const st = deviceState(device)
  if (st === 'online') return '在线'
  if (st === 'waking') return '唤醒中…'
  if (st === 'offline') return '离线'
  return '未配置探测'
}

function hostTabSummary(dev) {
  const t = hostTele(dev.id)
  if (t.state === 'online' && t.source === 'agent') {
    return `CPU ${fmtPct(t.cpu?.usage)}% · 今日 ${formatDuration(t.today_online_sec)}`
  }
  if (t.state === 'online') {
    return `今日 ${formatDuration(t.today_online_sec)}`
  }
  return dev.monitor_mode === 'agent' ? 'Agent 离线' : 'TCP 探测'
}

function hasAgentMetrics(tele) {
  if (!tele) return false
  return tele.source === 'agent' || Boolean(tele.cpu?.model || tele.ram?.total_gb || tele.samples?.length)
}

function formatDuration(sec) {
  const s = Math.max(0, Math.floor(Number(sec) || 0))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (h >= 24) {
    const d = Math.floor(h / 24)
    return `${d}天 ${String(h % 24).padStart(2, '0')}h`
  }
  if (h > 0) return `${h}h ${String(m).padStart(2, '0')}m`
  if (m > 0) return `${m}m`
  return s > 0 ? `${s}s` : '0m'
}

function formatHoursTotal(sec) {
  const h = (Number(sec) || 0) / 3600
  return `${h.toFixed(1)}h`
}

function formatAvgHours(sec) {
  const avg = ((Number(sec) || 0) / 3600) / 7
  return `${avg.toFixed(1)}h / 天`
}

function formatShortTime(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  const hh = String(d.getHours()).padStart(2, '0')
  const mi = String(d.getMinutes()).padStart(2, '0')
  return `${mm}-${dd} ${hh}:${mi}`
}

function statusChannelHeadline(dev, tele) {
  if (tele.source === 'agent') {
    return tele.heartbeat_ago_sec >= 0 ? `${tele.heartbeat_ago_sec}s 前上报` : '等待小软件连接'
  }
  if (dev.monitor_mode === 'agent') {
    return '等待小软件连接'
  }
  if (tele.state === 'online' && tele.probe_latency_ms) {
    return `${tele.probe_latency_ms} ms`
  }
  return dev.ip ? 'TCP 端口探测' : '仅发 WOL 包'
}

function statusChannelSub(dev, tele) {
  if (tele.source === 'agent' || dev.monitor_mode === 'agent') {
    return `周期 ${dev.report_interval || 30}s · 支持托盘自启`
  }
  if (dev.ip) {
    const port = tele.probe_port || dev.probe_port
    return port ? `${dev.ip}:${port}` : `${dev.ip} 自动端口`
  }
  return '可点击右侧配置 Windows 小软件'
}

function fmtPct(v) {
  const n = Number(v) || 0
  return Math.round(n * 10) / 10
}

function fmtRate(v) {
  const n = Number(v) || 0
  return n.toFixed(1)
}

function pctWidth(v) {
  const n = Math.min(100, Math.max(0, Number(v) || 0))
  return `${n}%`
}

function usageTone(v) {
  const n = Number(v) || 0
  if (n >= 85) return 'warn'
  if (n >= 65) return 'orange'
  return ''
}

function sparkPoints(samples, key) {
  const list = samples || []
  if (list.length < 2) return ''
  const w = 600
  const h = 112
  const padY = 6
  return list.map((pt, i) => {
    const x = (i / (list.length - 1)) * w
    const val = Math.min(100, Math.max(0, Number(pt[key]) || 0))
    const y = h - padY - (val / 100) * (h - padY * 2)
    return `${x.toFixed(1)},${y.toFixed(1)}`
  }).join(' ')
}

function barHeightPct(bar) {
  const hours = (Number(bar.online_seconds) || 0) / 3600
  if (hours <= 0) return '3%'
  const pct = Math.max(4, Math.min(100, (hours / barScaleMax.value) * 100))
  return `${pct.toFixed(1)}%`
}

function barLabelText(bar, idx) {
  const d = Number(bar.day || (idx + 1))
  const total = monthBars.value.length
  if (d === 1 || d === total || (d % 5 === 0 && total - d >= 2)) {
    return String(d).padStart(2, '0')
  }
  return ''
}

async function loadDevices() {
  error.value = ''
  try {
    const [res] = await Promise.all([
      adminApi.wolDevices(controller.signal),
      refreshConfig().catch(() => {})
    ])
    devices.value = Array.isArray(res.devices) ? res.devices : []
    if (devices.value.length) await refreshTelemetry(false)
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401) {
      error.value = err.message || '加载局域网主机列表失败'
    }
  }
}

async function refreshTelemetry(showToastOnError = true) {
  if (refreshing.value || !devices.value.length) return
  refreshing.value = true
  try {
    const res = await adminApi.wolHostsTelemetry(controller.signal)
    telemetry.value = res.hosts || {}
    const now = new Date()
    lastUpdatedAt.value = `${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}:${String(now.getSeconds()).padStart(2, '0')}`
  } catch (err) {
    if (!controller.signal.aborted && err.status !== 401 && showToastOnError) {
      toast.error(err.message || '刷新主机状态失败')
    }
  } finally {
    refreshing.value = false
  }
}

function openDevice(device = null) {
  formError.value = ''
  editingId.value = device?.id || ''
  draft.name = device?.name || ''
  draft.icon = device?.icon || 'desktop'
  draft.mac = device?.mac || ''
  draft.broadcast = device?.broadcast || ''
  draft.ip = device?.ip || ''
  draft.probe_port = Number(device?.probe_port || 0)
  draft.route_id = device?.route_id || ''
  draft.notes = device?.notes || ''
  draft.monitor_mode = device?.monitor_mode || 'agent'
  draft.report_interval = Number(device?.report_interval || 30)
  draft.notify_power = Boolean(device ? device.notify_power : true)
  editDialog.value?.showModal()
}

async function saveDevice() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    const payload = {
      name: draft.name,
      icon: draft.icon,
      mac: draft.mac,
      broadcast: draft.broadcast,
      ip: draft.ip,
      probe_port: Number(draft.probe_port) || 0,
      route_id: draft.route_id,
      notes: draft.notes,
      monitor_mode: draft.monitor_mode,
      report_interval: Number(draft.report_interval) || 30,
      notify_power: Boolean(draft.notify_power)
    }
    const res = editingId.value
      ? await adminApi.updateWOLDevice(editingId.value, payload)
      : await adminApi.createWOLDevice(payload)
    devices.value = Array.isArray(res.devices) ? res.devices : devices.value
    if (res.device?.id) activeHostId.value = res.device.id
    editDialog.value?.close()
    toast.success(editingId.value ? '主机配置已更新' : '主机已添加')
    await refreshTelemetry(false)
  } catch (err) {
    formError.value = err.message || '保存失败'
  } finally {
    saving.value = false
  }
}

async function togglePowerNotify(device, enabled) {
  if (togglingNotify.value) return
  togglingNotify.value = true
  try {
    const res = await adminApi.updateWOLDevice(device.id, {
      ...device,
      notify_power: enabled
    })
    devices.value = Array.isArray(res.devices) ? res.devices : devices.value
    toast.success(enabled ? '已开启开关机推送通知' : '已关闭开关机推送通知')
  } catch (err) {
    toast.error(err.message || '更新通知设置失败')
  } finally {
    togglingNotify.value = false
  }
}

async function removeDevice(device) {
  if (!confirm(`确定删除主机「${device.name}」？`)) return
  try {
    const res = await adminApi.deleteWOLDevice(device.id)
    devices.value = Array.isArray(res.devices) ? res.devices : []
    toast.success('主机已删除')
  } catch (err) {
    toast.error(err.message || '删除失败')
  }
}

function stopWakePoll(id) {
  const timer = wakeTimers.get(id)
  if (timer) {
    clearInterval(timer)
    wakeTimers.delete(id)
  }
  waking[id] = false
}

async function wakeDevice(device) {
  if (waking[device.id]) return
  stopWakePoll(device.id)
  waking[device.id] = true
  wakeElapsed[device.id] = 0
  try {
    const res = await adminApi.wakeWOLDevice(device.id)
    if (res.last_woken_at) device.last_woken_at = res.last_woken_at
    toast.success(res.message || `已向 ${device.mac} 发送唤醒魔术包`)
    if (!device.ip && device.monitor_mode !== 'agent') {
      waking[device.id] = false
      return
    }
    const started = Date.now()
    const timer = setInterval(async () => {
      wakeElapsed[device.id] = Math.round((Date.now() - started) / 1000)
      await refreshTelemetry(false)
      if (hostTele(device.id)?.state === 'online') {
        stopWakePoll(device.id)
        toast.success(`「${device.name}」已唤醒上线！`)
        return
      }
      if (wakeElapsed[device.id] >= 60) {
        stopWakePoll(device.id)
      }
    }, 3000)
    wakeTimers.set(device.id, timer)
  } catch (err) {
    stopWakePoll(device.id)
    toast.error(err.message || '唤醒包发送失败')
  }
}

async function openAgentModal(device) {
  agentDeviceId.value = device.id
  agentDialog.value?.showModal()
  if (!device.agent_token) {
    await rotateToken(device, true)
  }
}

async function rotateToken(device, silent = false) {
  if (rotatingToken.value) return
  rotatingToken.value = true
  try {
    const res = await adminApi.rotateWOLAgentToken(device.id)
    if (Array.isArray(res.devices)) devices.value = res.devices
    if (!silent) toast.success('已生成新的 Agent 通讯令牌')
  } catch (err) {
    toast.error(err.message || '生成令牌失败')
  } finally {
    rotatingToken.value = false
  }
}

async function copyValue(text, message) {
  try {
    await copyText(text)
    toast.success(message)
  } catch {
    toast.error('复制失败，请手动选中复制')
  }
}

async function openArpImport() {
  arpDialog.value?.showModal()
  await fetchArpNeighbors()
}

async function fetchArpNeighbors() {
  arpLoading.value = true
  arpError.value = ''
  try {
    const res = await adminApi.wolARPNeighbors(controller.signal)
    neighbors.value = Array.isArray(res.neighbors) ? res.neighbors : []
  } catch (err) {
    if (!controller.signal.aborted) {
      arpError.value = err.message || '读取 ARP 邻居表失败'
    }
  } finally {
    arpLoading.value = false
  }
}

function importNeighbor(n) {
  arpDialog.value?.close()
  openDevice({
    name: `主机 ${n.ip}`,
    icon: 'desktop',
    mac: n.mac,
    ip: n.ip,
    probe_port: 0,
    monitor_mode: 'probe',
    report_interval: 30,
    notify_power: true
  })
}

onMounted(async () => {
  await loadDevices()
  pollTimer = setInterval(() => {
    if (!controller.signal.aborted && devices.value.length) {
      refreshTelemetry(false)
    }
  }, 10000)
})

onBeforeUnmount(() => {
  if (pollTimer) clearInterval(pollTimer)
  for (const timer of wakeTimers.values()) clearInterval(timer)
  wakeTimers.clear()
  controller.abort()
})
</script>

<style scoped>
.wol-page {
  min-width: 0;
  display: grid;
  gap: 16px;
  align-content: start;
}
.wol-page .page-head-row {
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px 18px;
}
.wol-page .page-head-title {
  flex: 1 1 340px;
  min-width: 0;
}
.wol-header-actions { display: flex; flex-wrap: wrap; gap: 8px; flex-shrink: 0; }
.wol-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}
.wol-filters { display: flex; flex-wrap: wrap; gap: 8px; }
.wol-toolbar-right { display: flex; align-items: center; gap: 10px; }
.refresh-hint { font-size: 12px; color: var(--muted); }
.wol-filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  padding: 6px 12px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}
.wol-filter-pill.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: var(--brand);
  color: var(--brand-light);
  font-weight: 600;
}

/* Host Switcher */
.host-strip {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr));
  gap: 10px;
}
.host-tab {
  text-align: left;
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--card-bg);
  border: 1px solid var(--card-border);
  box-shadow: var(--shadow-card);
  color: var(--ink);
  cursor: pointer;
  display: grid;
  gap: 6px;
  font: inherit;
  min-width: 0;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}
.host-tab:hover { border-color: var(--card-border-hover); }
.host-tab.active {
  border-color: var(--brand);
  box-shadow: 0 0 0 1px rgba(99, 102, 241, 0.35), var(--shadow-card);
}
.host-tab-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.host-tab-name { display: flex; align-items: center; gap: 7px; font-weight: 650; font-size: 13.5px; min-width: 0; }
.host-name-ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.host-tab-meta { display: flex; justify-content: space-between; gap: 8px; font-size: 11.5px; color: var(--muted); }
.status-dot { width: 8px; height: 8px; border-radius: 50%; flex-shrink: 0; background: var(--faint); }
.status-dot.dot-online { background: var(--ok); box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.2); }
.status-dot.dot-waking { background: var(--brand); box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.22); }
.status-dot.dot-offline { background: var(--warn); }

/* KPI Grid */
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}
.kpi-card :deep(.card-inner) { display: grid; gap: 5px; padding: 15px 18px; }
.kpi-label { font-size: 12px; color: var(--muted); display: flex; justify-content: space-between; gap: 6px; }
.kpi-val { font-size: 22px; font-weight: 700; font-family: var(--mono); color: var(--ink); letter-spacing: -0.02em; }
.kpi-val.kpi-val-sm { font-size: 18px; }
.kpi-val.ok { color: var(--ok); }
.kpi-val.warn { color: var(--warn); }
.kpi-sub { font-size: 11.5px; color: var(--muted); }

/* Hero Panel */
.hero-panel :deep(.card-inner) { display: grid; gap: 14px; padding: 18px 20px; }
.hero-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--line);
}
.hero-id { display: flex; align-items: center; gap: 12px; flex: 1 1 360px; min-width: 0; }
.hero-title-col { min-width: 0; }
.hero-title { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.hero-title h2 { margin: 0; font-size: 16.5px; color: var(--ink); }
.hero-specs { margin-top: 5px; font-size: 12px; color: var(--muted); display: flex; flex-wrap: wrap; gap: 10px; }
.hero-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; flex-shrink: 0; }

.wol-icon-box {
  width: 42px;
  height: 42px;
  border-radius: 11px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  color: var(--ink-secondary);
}
.wol-icon-box.tone-online { background: rgba(16, 185, 129, 0.12); border-color: rgba(16, 185, 129, 0.35); color: var(--ok); }
.wol-icon-box.tone-waking { background: rgba(99, 102, 241, 0.14); border-color: var(--brand); color: var(--brand-light); }
.wol-icon-box.tone-offline { background: rgba(245, 158, 11, 0.12); border-color: rgba(245, 158, 11, 0.35); color: var(--warn); }

/* Hardware Cards */
.hw-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.hw-box {
  padding: 13px 14px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: grid;
  gap: 9px;
  min-width: 0;
}
.hw-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.hw-name { font-size: 12px; font-weight: 700; color: var(--muted); letter-spacing: 0.02em; }
.hw-model { font-size: 13px; font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
.hw-big { font-size: 18px; font-weight: 700; color: var(--ink); }
.meter-bar { height: 7px; border-radius: 99px; background: rgba(148, 163, 184, 0.18); overflow: hidden; }
.meter-fill { height: 100%; border-radius: 99px; background: var(--brand-gradient); transition: width 0.25s ease; }
.meter-fill.ok { background: linear-gradient(90deg, #10b981, #34d399); }
.meter-fill.orange { background: linear-gradient(90deg, #f97316, #fb923c); }
.meter-fill.warn { background: linear-gradient(90deg, #f59e0b, #fbbf24); }
.hw-facts { display: flex; flex-wrap: wrap; gap: 10px; font-size: 11.5px; color: var(--muted); }
.disk-rows { display: grid; gap: 7px; }
.disk-row { display: grid; gap: 4px; font-size: 11.5px; }
.disk-row-top { display: flex; justify-content: space-between; gap: 8px; font-family: var(--mono); color: var(--ink-secondary); }

/* Sparkline */
.spark-box {
  padding: 12px 14px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: grid;
  gap: 8px;
}
.spark-head { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; font-size: 12.5px; color: var(--ink); }
.spark-toggles { display: flex; flex-wrap: wrap; gap: 8px; }
.spark-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: transparent;
  color: var(--ink-secondary);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;
}
.spark-pill.off { opacity: 0.42; }
.dot-sm { width: 8px; height: 8px; border-radius: 50%; }
.spark-svg { width: 100%; height: 116px; display: block; }
.spark-grid-line { stroke: var(--line); stroke-dasharray: 4 4; stroke-width: 1; }

/* Probe Fallback Banner */
.fallback-banner {
  padding: 16px;
  border-radius: var(--radius-sm);
  border: 1px dashed rgba(99, 102, 241, 0.35);
  background: rgba(99, 102, 241, 0.06);
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
}
.fallback-banner h3 { margin: 0 0 4px; font-size: 14px; color: var(--ink); }
.fallback-banner p { margin: 0; font-size: 12.5px; color: var(--muted); }

/* Bottom Split */
.split-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr);
  gap: 14px;
}
.split-grid > * { min-width: 0; }
.split-card :deep(.card-inner) {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
}
.sec-head { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px; margin-bottom: 10px; }
.sec-head h3 { margin: 0; font-size: 14.5px; color: var(--ink); }
.sec-title-wrap { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.sum-pill {
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  font-size: 11.5px;
  color: var(--ink-secondary);
  white-space: nowrap;
}
.ym-bar, .sess-badges { display: inline-flex; align-items: center; flex-wrap: wrap; gap: 5px; }
.ym-btn, .wol-page .ym-select {
  width: auto !important;
  min-width: 0 !important;
  min-height: 28px !important;
  height: 28px !important;
  border-radius: 7px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  font: inherit;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  flex: 0 0 auto;
}
.ym-btn { padding: 0 8px; display: inline-flex; align-items: center; justify-content: center; }
.ym-btn:disabled { opacity: 0.45; cursor: not-allowed; }
.wol-page .ym-select { padding: 0 24px 0 8px !important; line-height: 26px !important; font-family: var(--mono); }
.ym-today { color: var(--brand-light); background: rgba(99, 102, 241, 0.12); border-color: rgba(99, 102, 241, 0.35); }
.ym-clear { height: 24px; font-size: 11px; padding: 0 8px; }

.bar-chart-box {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr);
  gap: 6px;
  height: 164px;
  max-width: 100%;
  padding: 10px 8px 6px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.bar-yaxis {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  align-items: flex-end;
  padding: 0 0 18px;
  font-size: 10px;
  line-height: 1;
  color: var(--muted);
  user-select: none;
}
.bar-yaxis span:first-child { transform: translateY(-2px); }
.bar-yaxis span:last-child { transform: translateY(3px); }
.bar-plot {
  position: relative;
  min-width: 0;
  height: 100%;
  overflow-x: auto;
  overflow-y: hidden;
}
.bar-gridlines {
  position: absolute;
  inset: 0;
  padding: 0 0 18px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  pointer-events: none;
}
.bar-gridlines span {
  display: block;
  width: 100%;
  border-top: 1px dashed var(--line);
}
.bar-chart {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: flex-end;
  gap: 2px;
  height: 100%;
  min-width: 100%;
  padding: 0 4px;
}
.bar-col {
  flex: 1;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}
.bar-track { width: 100%; max-width: 16px; flex: 1; display: flex; align-items: flex-end; justify-content: center; }
.bar-pill {
  display: block;
  width: 100%;
  border-radius: 4px 4px 1.5px 1.5px;
  background: var(--brand-gradient);
  opacity: 0.72;
  transition: height 0.2s ease, opacity 0.15s ease, box-shadow 0.15s ease;
}
.bar-col:hover .bar-pill { opacity: 0.95; }
.bar-col.sel .bar-pill, .bar-col.user-sel .bar-pill {
  opacity: 1;
  box-shadow: 0 0 0 1.5px rgba(99, 102, 241, 0.65);
}
.bar-col.user-sel .bar-lbl { color: var(--brand-light); font-weight: 700; }
.bar-lbl { font-size: 9px; font-family: var(--mono); color: var(--muted); white-space: nowrap; height: 14px; line-height: 14px; flex-shrink: 0; }
.sel-summary {
  margin-top: 8px;
  padding: 6px 10px;
  border-radius: 8px;
  background: var(--strip-bg);
  border: 1px solid var(--line);
  font-size: 11.5px;
  color: var(--ink-secondary);
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.sel-hint { color: var(--brand-light); }
.empty-sessions { display: grid; gap: 8px; justify-items: start; margin-bottom: 10px; }

.timeline { display: grid; gap: 8px; }
.tl-row {
  display: grid;
  grid-template-columns: 12px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: center;
  padding: 9px 11px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  font-size: 12px;
}
.tl-dot { width: 8px; height: 8px; border-radius: 50%; background: var(--faint); }
.tl-dot.on { background: var(--ok); box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22); }
.tl-time { font-family: var(--mono); font-weight: 600; color: var(--ink); }
.tl-sub { font-size: 11px; color: var(--muted); margin-top: 2px; }
.tl-dur { font-family: var(--mono); font-weight: 600; color: var(--brand-light); white-space: nowrap; }

.notify-row {
  margin-top: auto;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 12.5px;
  color: var(--ink-secondary);
}
.split-card .notify-row { margin-top: 14px; }
.notify-row.inline-check { margin-top: 4px; }

/* Modals & Helpers */
.wol-empty :deep(.card-inner) {
  display: grid;
  justify-items: center;
  text-align: center;
  gap: 10px;
  padding: 40px 20px;
}
.empty-icon { color: var(--faint); }
.empty-title { margin: 0; font-size: 15px; font-weight: 600; color: var(--ink); }
.wol-empty-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 6px; }
.wol-dialog { width: min(600px, 94vw); }
.agent-dialog { width: min(680px, 94vw); }
.arp-dialog { width: min(640px, 94vw); }

.token-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
}
.token-meta { display: grid; gap: 3px; min-width: 0; }
.token-label { font-size: 11.5px; color: var(--muted); }
.token-val { font-size: 12.5px; color: var(--ink); overflow-wrap: anywhere; }
.token-actions, .inline-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.code-box {
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--strip-bg);
  border: 1px solid var(--line);
  color: var(--ink);
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.port-presets { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.preset-label { font-size: 12px; color: var(--muted); }
.preset-chip {
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink-secondary);
  font-size: 12px;
  cursor: pointer;
}
.preset-chip:hover { border-color: var(--brand); color: var(--ink); }
.muted-val { color: var(--muted); }
.text-bad { color: var(--bad) !important; }
.mono { font-family: var(--mono); }
.spin { animation: wol-spin 1s linear infinite; }
@keyframes wol-spin { to { transform: rotate(360deg); } }

@media (max-width: 1020px) {
  .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .hw-grid, .split-grid { grid-template-columns: minmax(0, 1fr); }
}

@media (max-width: 640px) {
  .wol-header-actions { width: 100%; }
  .wol-header-actions .btn { flex: 1 1 calc(50% - 4px); min-height: 44px; justify-content: center; }
  .wol-toolbar .btn { min-height: 40px; }
  .kpi-grid { grid-template-columns: minmax(0, 1fr); }
  .hero-actions { width: 100%; gap: 6px; }
  .hero-actions .btn { min-height: 38px; padding: 6px 10px; }
}
</style>
