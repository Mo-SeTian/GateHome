<template>
  <div class="docker-page">
    <!-- Hub Header -->
    <div class="hub-head">
      <div class="hub-heading">
        <h1>容器管理</h1>
        <p>统一管理 Linux 宿主机与挂载 <span class="mono-text">docker.sock</span> 的容器、Compose 编排、镜像资源与一键反代</p>
      </div>
      <div class="head-right">
        <button
          type="button"
          class="engine-pill"
          :class="status?.connected ? 'ok' : 'warn'"
          @click="goTab('settings')"
        >
          <span class="status-dot" />
          <span>{{ engineBadgeText }}</span>
        </button>
      </div>
    </div>

    <!-- Hub Tabs -->
    <nav class="hub-tabs hub-tabs-4" role="tablist" aria-label="容器管理子页面">
      <RouterLink
        v-for="item in hubTabs"
        :key="item.key"
        :to="item.to"
        class="hub-tab"
        :class="{ active: activeTab === item.key }"
        role="tab"
        :aria-selected="activeTab === item.key"
      >
        <span>{{ item.label }}</span>
      </RouterLink>
    </nav>

    <!-- ==================== LINUX UNINSTALLED: ONE-CLICK INSTALLER ==================== -->
    <SpotlightCard
      v-if="showLinuxInstaller"
      class="install-panel"
    >
      <div class="install-head">
        <div class="install-title-row">
          <div class="install-icon"><Download :size="20" /></div>
          <div>
            <h2>当前 Linux 宿主机尚未安装 Docker</h2>
            <p class="muted-text">
              未检测到 <span class="mono-text">/var/run/docker.sock</span> 或运行中的 Docker 服务。可直接一键安装 Docker Engine 与 Compose v2 插件，完成后自动接入容器管理。
            </p>
          </div>
        </div>
        <span class="badge" :class="status?.host?.can_install_docker ? 'badge-ok' : 'badge-warn'">
          {{ status?.host?.can_install_docker ? `✓ ${status.host.distro} · ${status.host.arch}` : '需要手动安装或授权' }}
        </span>
      </div>

      <div class="install-grid">
        <div class="install-options">
          <label class="field-label">
            <span>软件包安装源</span>
            <select v-model="installForm.mirror" class="form-input">
              <option value="aliyun">国内镜像源 · 阿里云（推荐）</option>
              <option value="tuna">国内镜像源 · Azure China / 镜像加速</option>
              <option value="official">Docker 官方源（get.docker.com）</option>
            </select>
          </label>

          <div class="toggle-list">
            <div class="toggle-item">
              <div>
                <div class="toggle-title">同步安装 Docker Compose v2 插件</div>
                <div class="toggle-desc">启用 Compose 编排发现、在线编辑与一键部署能力</div>
              </div>
              <label class="switch">
                <input v-model="installForm.install_compose" type="checkbox" />
                <span class="switch-slider" />
              </label>
            </div>
            <div class="toggle-item">
              <div>
                <div class="toggle-title">写入默认 daemon.json 日志轮转</div>
                <div class="toggle-desc">限制单容器日志最大 50MB（保留 3 份），避免占满宿主机磁盘</div>
              </div>
              <label class="switch">
                <input v-model="installForm.configure_daemon" type="checkbox" />
                <span class="switch-slider" />
              </label>
            </div>
            <div class="toggle-item">
              <div>
                <div class="toggle-title">设置开机自启动（systemd）</div>
                <div class="toggle-desc">执行 <span class="mono-text">systemctl enable --now docker</span></div>
              </div>
              <label class="switch">
                <input v-model="installForm.enable_systemd" type="checkbox" />
                <span class="switch-slider" />
              </label>
            </div>
          </div>

          <p v-if="!status?.host?.can_install_docker && status?.host?.install_reason" class="warn-note">
            {{ status.host.install_reason }}
          </p>

          <div class="install-actions">
            <button
              type="button"
              class="btn btn-primary"
              :disabled="!status?.host?.can_install_docker || installStatus.running || status?.read_only"
              @click="startHostInstall"
            >
              <Download :size="15" />
              {{ installStatus.running ? '正在安装 Docker…' : '一键安装 Docker & Compose' }}
            </button>
            <button type="button" class="btn btn-secondary" @click="copyManualInstall">
              <Copy :size="14" /> 复制手动安装命令
            </button>
            <button type="button" class="btn btn-secondary" @click="goTab('settings')">
              连接远程 Docker
            </button>
          </div>
        </div>

        <div class="install-terminal-col">
          <div class="install-steps">
            <div
              v-for="(lbl, idx) in ['1. 环境检测', '2. 配置源', '3. 安装引擎', '4. 启动验证']"
              :key="lbl"
              class="install-step"
              :class="{ done: installStatus.step > idx + 1 || installStatus.success, active: installStatus.running && installStatus.step === idx + 1 }"
            >
              {{ lbl }}
            </div>
          </div>
          <pre ref="installLogEl" class="terminal-box">{{ installLogText }}</pre>
        </div>
      </div>
    </SpotlightCard>

    <!-- ==================== DISCONNECTED BANNER (Docker Container / Remote) ==================== -->
    <SpotlightCard
      v-else-if="status && !status.connected && activeTab !== 'settings'"
      class="disconnected-panel"
    >
      <div class="disconnected-row">
        <div>
          <h2>{{ status.host?.in_container ? '未检测到挂载的 docker.sock' : '无法连接到 Docker 引擎' }}</h2>
          <p class="muted-text">{{ status.error || '请检查 Docker 服务状态或前往接入配置页面修改 Socket / TCP 地址。' }}</p>
        </div>
        <div class="action-row">
          <button type="button" class="btn btn-secondary" @click="refreshAll">重新检测</button>
          <button type="button" class="btn btn-primary" @click="goTab('settings')">前往接入与 Sock 配置</button>
        </div>
      </div>
      <div v-if="status.host?.in_container" class="mount-snippet-box">
        <div class="snippet-head">
          <span>在宿主机 <span class="mono-text">compose.yaml</span> 中挂载 <span class="mono-text">docker.sock</span> 示例：</span>
          <button type="button" class="btn btn-ghost btn-sm" @click="copyMountSnippet"><Copy :size="13" /> 复制</button>
        </div>
        <pre class="code-preview">{{ dockerMountSnippet }}</pre>
      </div>
    </SpotlightCard>

    <!-- ==================== TAB 1: CONTAINERS ==================== -->
    <section v-if="activeTab === 'containers' && status?.connected" class="tab-body">
      <!-- 4-segment summary bar -->
      <SpotlightCard class="summary-strip">
        <div class="summary-item">
          <div class="summary-icon ok"><Box :size="18" /></div>
          <div>
            <div class="summary-label">运行中 / 容器总数</div>
            <div class="summary-val mono-text">
              <span class="text-ok">{{ runningCount }}</span>
              <span class="summary-sub">/ {{ containers.length }}</span>
            </div>
          </div>
        </div>
        <div class="summary-item">
          <div class="summary-icon brand"><Layers :size="18" /></div>
          <div>
            <div class="summary-label">本地镜像</div>
            <div class="summary-val mono-text">{{ status.images_count }}</div>
          </div>
        </div>
        <div class="summary-item">
          <div class="summary-icon cyan"><Cpu :size="18" /></div>
          <div>
            <div class="summary-label">宿主引擎资源</div>
            <div class="summary-val mono-text">{{ status.ncpu }} 核 · {{ formatBytes(status.mem_total || 0) }}</div>
          </div>
        </div>
        <div class="summary-item">
          <div class="summary-icon purple"><Server :size="18" /></div>
          <div>
            <div class="summary-label">Docker 引擎版本</div>
            <div class="summary-val mono-text">v{{ status.engine_version || '—' }}</div>
          </div>
        </div>
      </SpotlightCard>

      <!-- Filter & Actions Bar -->
      <div class="filter-bar">
        <div class="filter-pills">
          <button type="button" class="pill-btn" :class="{ active: containerFilter === 'all' }" @click="containerFilter = 'all'">
            全部容器 <span class="pill-count">{{ containers.length }}</span>
          </button>
          <button type="button" class="pill-btn" :class="{ active: containerFilter === 'running' }" @click="containerFilter = 'running'">
            运行中 <span class="pill-count">{{ runningCount }}</span>
          </button>
          <button type="button" class="pill-btn" :class="{ active: containerFilter === 'stopped' }" @click="containerFilter = 'stopped'">
            已停止 <span class="pill-count">{{ containers.length - runningCount }}</span>
          </button>
          <button type="button" class="pill-btn" :class="{ active: containerFilter === 'compose' }" @click="containerFilter = 'compose'">
            Compose 纳管 <span class="pill-count">{{ composeManagedCount }}</span>
          </button>
        </div>
        <div class="filter-tools">
          <div class="search-box">
            <Search :size="14" />
            <input v-model.trim="searchQuery" type="text" placeholder="搜索容器名、镜像或端口" />
          </div>
          <button type="button" class="btn btn-secondary icon-only-btn" :disabled="loading" title="刷新" @click="refreshAll">
            <RefreshCw :size="14" :class="{ spinning: loading }" />
          </button>
          <button type="button" class="btn btn-secondary" :disabled="status.read_only" @click="openNewCompose">
            <FileCode :size="14" /> 新建 Compose
          </button>
          <button type="button" class="btn btn-primary" :disabled="status.read_only" @click="openNewContainer">
            <Plus :size="14" /> 新建容器
          </button>
        </div>
      </div>

      <!-- Containers Grid -->
      <div v-if="filteredContainers.length" class="containers-grid">
        <SpotlightCard
          v-for="c in filteredContainers"
          :key="c.id"
          class="container-card"
          :class="{ inactive: c.state !== 'running' }"
        >
          <div class="card-head">
            <div class="app-icon-wrap" :class="c.state === 'running' ? 'running' : 'stopped'">
              {{ containerAbbr(c.name) }}
            </div>
            <div class="service-heading">
              <span class="service-name" :title="c.name">{{ c.name }}</span>
              <span class="service-group">
                {{ c.compose_project ? `编排组 ${c.compose_project}` : '独立容器' }} · {{ c.short_id }}
              </span>
            </div>
            <label class="switch" :title="c.state === 'running' ? '停止容器' : '启动容器'">
              <input
                type="checkbox"
                :checked="c.state === 'running'"
                :disabled="busyId === c.id || status.read_only"
                @change="toggleContainer(c)"
              />
              <span class="switch-slider" />
            </label>
          </div>

          <div class="endpoint-info">
            <div class="info-row">
              <Box :size="13" />
              <span class="info-text mono-text" :title="c.image">{{ c.image }}</span>
            </div>
            <div class="info-row target-row">
              <ArrowRight :size="13" />
              <span class="info-text mono-text" :title="(c.port_strings || []).join(', ')">
                {{ c.port_strings?.length ? c.port_strings.join(', ') : `网络模式：${c.network_mode || 'bridge'}` }}
              </span>
            </div>
          </div>

          <div class="service-facts">
            <div class="service-fact">
              <span>运行状态</span>
              <span class="badge" :class="c.state === 'running' ? 'badge-ok' : 'badge-neutral'">
                {{ c.status || c.state }}
              </span>
            </div>
            <div v-if="c.state === 'running' && containerStats[c.id]" class="service-fact">
              <span>资源占用</span>
              <span class="mono-text fact-val">
                CPU {{ containerStats[c.id].cpu_percent.toFixed(1) }}% · {{ formatBytes(containerStats[c.id].mem_usage) }}
              </span>
            </div>
            <div v-else class="service-fact">
              <span>网络模式</span>
              <span class="mono-text fact-val">{{ c.network_mode || 'bridge' }}</span>
            </div>
          </div>

          <div class="card-actions">
            <div class="action-btn-group">
              <button
                v-if="c.state === 'running'"
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="status.read_only"
                title="打开交互式 Shell 终端"
                @click="openExecTerminal(c)"
              >
                <Terminal :size="13" /> 终端
              </button>
              <button type="button" class="btn btn-ghost btn-sm" @click="openLogs(c)">
                <FileCode :size="13" /> 日志
              </button>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="busyId === c.id || status.read_only"
                @click="runContainerAction(c, 'restart')"
              >
                <RotateCw :size="13" /> 重启
              </button>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="busyId === c.id || upgradeModal.active || status.read_only"
                title="拉取最新镜像并平滑重建容器"
                @click="confirmUpgradeContainer(c)"
              >
                <Download :size="13" /> 更新
              </button>
              <button
                v-if="firstPublicPort(c)"
                type="button"
                class="btn btn-ghost btn-sm text-brand"
                @click="openQuickProxy(c)"
              >
                <Globe :size="13" /> 反代
              </button>
              <button
                type="button"
                class="btn btn-ghost btn-sm"
                :disabled="status.read_only"
                @click="openEditContainer(c)"
              >
                <Edit3 :size="13" /> 编辑
              </button>
              <button
                type="button"
                class="btn btn-ghost btn-sm text-bad"
                :disabled="busyId === c.id || status.read_only"
                :aria-label="`删除 ${c.name}`"
                @click="confirmRemoveContainer(c)"
              >
                <Trash2 :size="13" />
              </button>
            </div>
          </div>
        </SpotlightCard>
      </div>
      <SpotlightCard v-else class="empty-card">
        <Box :size="28" class="muted-icon" />
        <p>{{ searchQuery ? '没有匹配的容器' : '当前宿主机暂无容器，可点击右上角「新建容器」或「新建 Compose」部署服务' }}</p>
      </SpotlightCard>
    </section>

    <!-- ==================== TAB 2: COMPOSE STACKS ==================== -->
    <section v-if="activeTab === 'compose' && status?.connected" class="tab-body">
      <div class="section-bar">
        <p class="muted-text">
          扫描白名单目录（<span class="mono-text">{{ (status.compose_roots || []).join(', ') }}</span>）与运行中容器编排标签，支持在线编辑 <span class="mono-text">compose.yaml</span> 与 <span class="mono-text">.env</span>
        </p>
        <div class="action-row">
          <button type="button" class="btn btn-secondary" @click="loadComposeStacks">
            <RefreshCw :size="14" /> 重新扫描
          </button>
          <button type="button" class="btn btn-primary" :disabled="status.read_only" @click="openNewCompose">
            <Plus :size="14" /> 新建 Compose 编排
          </button>
        </div>
      </div>

      <div class="compose-layout">
        <div class="compose-list">
          <button
            v-for="st in stacks"
            :key="st.file_path || st.project"
            type="button"
            class="stack-item"
            :class="{ active: selectedStack?.project === st.project && selectedStack?.file_path === st.file_path }"
            @click="selectStack(st)"
          >
            <div class="stack-item-head">
              <strong>{{ st.project }}</strong>
              <span class="badge" :class="st.running > 0 ? 'badge-ok' : 'badge-neutral'">
                {{ st.running }}/{{ st.total || st.services?.length || 0 }} 运行
              </span>
            </div>
            <div class="stack-path mono-text">{{ st.file_path || '未关联本地配置文件' }}</div>
            <div class="stack-meta">
              <span>{{ (st.services || []).join(' · ') || '暂无服务' }}</span>
              <span v-if="!st.editable" class="tag-readonly">白名单外只读</span>
            </div>
          </button>
          <div v-if="!stacks.length" class="stack-empty">
            暂未发现 Compose 项目，可点击「新建 Compose 编排」创建。
          </div>
        </div>

        <SpotlightCard class="compose-editor-card">
          <template v-if="selectedStack">
            <div class="editor-head">
              <div class="editor-title">
                <h2>{{ selectedStack.project }}</h2>
                <div class="mono-text muted-small">{{ editorTab === 'yaml' ? editorFile.path : envFilePath }}</div>
              </div>
              <div class="editor-tabs">
                <button type="button" class="pill-btn" :class="{ active: editorTab === 'yaml' }" @click="editorTab = 'yaml'">compose.yaml</button>
                <button type="button" class="pill-btn" :class="{ active: editorTab === 'env' }" @click="editorTab = 'env'">.env 环境变量</button>
              </div>
            </div>

            <div class="compose-lifecycle-bar">
              <button type="button" class="btn btn-secondary btn-sm" :disabled="composeBusy || status.read_only" @click="runComposeAction('up')">启动</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="composeBusy || status.read_only" @click="runComposeAction('restart')">重启</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="composeBusy || status.read_only" @click="runComposeAction('stop')">停止</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="composeBusy || status.read_only" @click="runComposeAction('pull_up')">
                <Download :size="13" /> 拉取最新并重建
              </button>
              <button type="button" class="btn btn-ghost btn-sm" :disabled="composeBusy" @click="runComposeAction('logs')">
                <Terminal :size="13" /> 查看编排日志
              </button>
            </div>

            <div v-if="!selectedStack.editable" class="warn-note">
              该编排文件路径不在白名单根目录内，暂无法直接编辑。如需编辑，请前往「接入与 Sock 配置」将其父目录加入白名单。
            </div>

            <textarea
              v-if="editorTab === 'yaml'"
              v-model="editorFile.yaml"
              rows="16"
              spellcheck="false"
              class="code-editor mono-text"
              :disabled="!selectedStack.editable || status.read_only"
              placeholder="输入 compose.yaml 内容…"
            />
            <textarea
              v-else
              v-model="editorFile.env"
              rows="16"
              spellcheck="false"
              class="code-editor mono-text"
              :disabled="!selectedStack.editable || status.read_only"
              placeholder="KEY=VALUE（每行一条环境变量）"
            />

            <div class="editor-foot">
              <span class="muted-small">保存前自动校验 YAML 语法并在同目录保留 .bak 备份</span>
              <div class="action-row">
                <button type="button" class="btn btn-secondary" :disabled="composeBusy" @click="validateEditorYAML">校验语法</button>
                <button
                  type="button"
                  class="btn btn-secondary"
                  :disabled="!selectedStack.editable || composeBusy || status.read_only"
                  @click="saveEditorStack(false)"
                >
                  仅保存配置
                </button>
                <button
                  type="button"
                  class="btn btn-primary"
                  :disabled="!selectedStack.editable || composeBusy || status.read_only"
                  @click="saveEditorStack(true)"
                >
                  {{ composeBusy ? '部署中…' : '保存并重建生效' }}
                </button>
              </div>
            </div>

            <div v-if="composeOutput" class="compose-output-box">
              <div class="snippet-head">
                <span class="muted-small">编排执行输出 / 日志</span>
                <button type="button" class="btn btn-ghost btn-sm" @click="composeOutput = ''"><X :size="13" /> 收起</button>
              </div>
              <pre class="log-pre mono-text compose-log-pre">{{ composeOutput }}</pre>
            </div>
          </template>
          <div v-else class="empty-card">
            <FileCode :size="26" class="muted-icon" />
            <p>请从左侧选择一个 Compose 项目查看或编辑配置</p>
          </div>
        </SpotlightCard>
      </div>
    </section>

    <!-- ==================== TAB 3: IMAGES / NETWORKS / VOLUMES ==================== -->
    <section v-if="activeTab === 'resources' && status?.connected" class="tab-body">
      <div class="resources-grid">
        <!-- Images -->
        <SpotlightCard class="res-card">
          <div class="res-head">
            <h2>本地镜像 <span class="mono-text muted-small">{{ images.length }} · {{ formatBytes(totalImageSize) }}</span></h2>
            <div class="action-row">
              <button type="button" class="btn btn-secondary btn-sm" :disabled="status.read_only || resBusy" @click="pruneImages">
                清理悬空
              </button>
            </div>
          </div>
          <div class="pull-row">
            <input v-model.trim="pullImageName" type="text" class="form-input mono-text" placeholder="输入镜像名，如 gitea/gitea:latest" />
            <button type="button" class="btn btn-primary btn-sm" :disabled="!pullImageName || pullState.active || resBusy || status.read_only" @click="pullImage(pullImageName)">
              {{ pullState.active ? (pullState.percent > 0 ? `${pullState.percent}%` : '拉取中…') : '拉取' }}
            </button>
          </div>
          <div class="pull-proxy-bar">
            <span v-if="activeDaemonProxy" class="muted-small">
              网络代理：<span class="mono-text proxy-tag">{{ activeDaemonProxy }}</span>
            </span>
            <span v-else-if="status.pull_proxy" class="muted-small">
              镜像加速：<span class="mono-text proxy-tag">{{ status.pull_proxy }}</span>
            </span>
            <span v-else class="muted-small">当前直连拉取</span>
            <button type="button" class="link-btn" @click="goTab('settings')">
              {{ activeDaemonProxy || status.pull_proxy ? '修改代理' : '配置 Mihomo / 代理' }}
            </button>
          </div>
          <div v-if="pullState.active || pullState.error" class="pull-progress-box" :class="{ 'is-error': !!pullState.error }">
            <div class="pull-progress-head">
              <div class="pull-progress-title">
                <span class="mono-text pull-image-name" :title="pullState.image">{{ pullState.image }}</span>
                <span v-if="pullState.usedProxy" class="badge badge-info">经由 {{ pullState.usedProxy }}</span>
              </div>
              <div class="pull-progress-right">
                <span v-if="!pullState.error" class="mono-text pull-pct">{{ pullState.percent }}%</span>
                <button v-if="pullState.active" type="button" class="btn btn-ghost btn-sm" @click="cancelPullImage">取消</button>
                <button v-else type="button" class="btn btn-ghost btn-sm" @click="clearPullState"><X :size="13" /></button>
              </div>
            </div>
            <div v-if="!pullState.error" class="pull-bar-track">
              <div
                class="pull-bar-fill"
                :class="{ 'is-indeterminate': pullState.active && pullState.percent === 0 }"
                :style="{ width: `${pullState.percent}%` }"
              />
            </div>
            <div class="pull-progress-meta">
              <span :class="pullState.error ? 'text-bad' : 'muted-small'">{{ pullState.error || pullState.message }}</span>
              <span v-if="!pullState.error && pullState.totalBytes > 0" class="mono-text muted-small">
                {{ formatBytes(pullState.downloadedBytes) }} / {{ formatBytes(pullState.totalBytes) }}
              </span>
            </div>
            <div v-if="!pullState.error && pullState.layers.length" class="pull-layers">
              <div v-for="layer in pullState.layers" :key="layer.id" class="pull-layer-row">
                <span class="mono-text layer-id">{{ layer.id.slice(0, 12) }}</span>
                <span class="layer-status">{{ layer.status }}</span>
                <div class="layer-bar-track">
                  <div class="layer-bar-fill" :style="{ width: `${layer.percent}%` }" />
                </div>
                <span class="mono-text layer-pct">{{ layer.percent }}%</span>
              </div>
            </div>
          </div>
          <div class="res-list">
            <div v-for="img in images" :key="img.id" class="res-row">
              <div class="res-info">
                <div class="res-name mono-text" :title="img.repo_tags.join(', ')">{{ img.repo_tags[0] }}</div>
                <div class="muted-small mono-text">{{ formatBytes(img.size) }} · {{ img.short_id }}</div>
              </div>
              <div class="action-row">
                <span v-if="img.dangling" class="badge badge-warn">悬空</span>
                <button
                  type="button"
                  class="btn btn-ghost btn-sm text-bad"
                  :disabled="status.read_only || resBusy"
                  title="删除镜像"
                  @click="removeImage(img)"
                >
                  <Trash2 :size="13" />
                </button>
              </div>
            </div>
            <div v-if="!images.length" class="res-empty">暂无本地镜像，可在上方输入镜像名拉取（未写标签默认拉取 :latest）</div>
          </div>
        </SpotlightCard>

        <!-- Networks -->
        <SpotlightCard class="res-card">
          <div class="res-head">
            <h2>Docker 网络 <span class="mono-text muted-small">{{ networks.length }}</span></h2>
          </div>
          <div class="pull-row">
            <input v-model.trim="newNetworkName" type="text" class="form-input mono-text" placeholder="新建 bridge 网络名称" />
            <button type="button" class="btn btn-secondary btn-sm" :disabled="!newNetworkName || resBusy || status.read_only" @click="createNetwork">
              新建
            </button>
          </div>
          <div class="res-list">
            <div v-for="net in networks" :key="net.id" class="res-row">
              <div class="res-info">
                <div class="res-name mono-text">{{ net.name }}</div>
                <div class="muted-small mono-text">{{ net.subnet || net.scope }} · {{ net.containers }} 容器</div>
              </div>
              <div class="action-row">
                <span class="badge badge-neutral">{{ net.driver }}</span>
                <button
                  v-if="!['bridge', 'host', 'none'].includes(net.name)"
                  type="button"
                  class="btn btn-ghost btn-sm text-bad"
                  :disabled="status.read_only || resBusy"
                  @click="removeNetwork(net)"
                >
                  <Trash2 :size="13" />
                </button>
              </div>
            </div>
          </div>
        </SpotlightCard>

        <!-- Volumes -->
        <SpotlightCard class="res-card">
          <div class="res-head">
            <h2>数据卷 <span class="mono-text muted-small">{{ volumes.length }}</span></h2>
          </div>
          <div class="res-list">
            <div v-for="vol in volumes" :key="vol.name" class="res-row">
              <div class="res-info">
                <div class="res-name mono-text" :title="vol.name">{{ vol.name }}</div>
                <div class="muted-small mono-text" :title="vol.mountpoint">{{ vol.mountpoint }}</div>
              </div>
              <button
                type="button"
                class="btn btn-ghost btn-sm text-bad"
                :disabled="status.read_only || resBusy"
                @click="removeVolume(vol)"
              >
                <Trash2 :size="13" />
              </button>
            </div>
            <div v-if="!volumes.length" class="res-empty">暂无数据卷</div>
          </div>
        </SpotlightCard>
      </div>
    </section>

    <!-- ==================== TAB 4: CONNECTION & SOCK SETTINGS ==================== -->
    <section v-if="activeTab === 'settings'" class="tab-body">
      <div class="settings-grid">
        <SpotlightCard class="settings-card">
          <div class="res-head">
            <h2>Docker 引擎接入配置</h2>
            <span class="badge" :class="status?.connected ? 'badge-ok' : 'badge-warn'">
              {{ status?.connected ? `已连接 · v${status.engine_version}` : '未连接' }}
            </span>
          </div>
          <form class="settings-form" @submit.prevent="saveDockerConfig">
            <label class="field-label">
              <span>Docker Socket / API 接入地址</span>
              <input v-model.trim="cfgDraft.endpoint" class="form-input mono-text" required placeholder="unix:///var/run/docker.sock" />
              <span class="muted-small">支持本地 <span class="mono-text">unix:///var/run/docker.sock</span> 或 <span class="mono-text">http(s)://</span>（如 docker-socket-proxy）</span>
            </label>
            <label class="field-label">
              <span>镜像拉取加速代理（Registry Mirror，可选）</span>
              <input v-model.trim="cfgDraft.pull_proxy" class="form-input mono-text" placeholder="留空直连 Docker Hub，例如 https://docker.1ms.run" />
              <div class="proxy-presets">
                <span class="muted-small">快捷填入：</span>
                <button
                  v-for="preset in pullProxyPresets"
                  :key="preset.value"
                  type="button"
                  class="preset-chip mono-text"
                  :class="{ active: cfgDraft.pull_proxy === preset.value }"
                  @click="cfgDraft.pull_proxy = preset.value"
                >
                  {{ preset.label }}
                </button>
              </div>
              <span class="muted-small">仅对 Docker Hub 镜像（如 <span class="mono-text">nginx</span>、<span class="mono-text">gitea/gitea:latest</span>）自动走代理加速，拉取完成后自动回标原镜像名；不影响 <span class="mono-text">ghcr.io</span> 等第三方或私有仓库。</span>
            </label>
            <label class="field-label">
              <span>Compose 配置文件白名单根目录（每行一个绝对路径）</span>
              <textarea v-model="cfgDraft.rootsText" rows="3" class="form-input mono-text" placeholder="/opt/stacks" />
              <span class="muted-small">用于扫描与在线编辑 compose.yaml / .env，后端会严格校验路径白名单防止越权访问</span>
            </label>
            <div class="toggle-item">
              <div>
                <div class="toggle-title">安全只读模式</div>
                <div class="toggle-desc">开启后仅可查看状态与日志，禁止启停、新建、删除与编辑配置</div>
              </div>
              <label class="switch">
                <input v-model="cfgDraft.read_only" type="checkbox" />
                <span class="switch-slider" />
              </label>
            </div>
            <div class="action-row">
              <button type="button" class="btn btn-secondary" :disabled="cfgBusy" @click="testDockerConfig">测试连接</button>
              <button type="submit" class="btn btn-primary" :disabled="cfgBusy">
                {{ cfgBusy ? '保存中…' : '保存接入配置' }}
              </button>
            </div>
          </form>
        </SpotlightCard>

        <SpotlightCard class="settings-card">
          <div class="res-head">
            <h2>网络代理（Mihomo / HTTP / SOCKS5）</h2>
            <span class="badge" :class="activeDaemonProxy ? 'badge-ok' : 'badge-neutral'">
              {{ activeDaemonProxy ? '守护进程已生效' : '未启用代理' }}
            </span>
          </div>
          <p class="muted-text">
            为 Docker 守护进程配置 <span class="mono-text">HTTP_PROXY / HTTPS_PROXY</span>，拉取 Docker Hub、GHCR、Quay 等所有镜像均直接走 Mihomo 或其他 HTTP/SOCKS5 代理。
          </p>
          <div v-if="activeDaemonProxy" class="proxy-active-banner mono-text">
            当前 Docker 引擎生效代理：<strong>{{ activeDaemonProxy }}</strong>
          </div>
          <form class="settings-form" @submit.prevent="applyDaemonProxy">
            <label class="field-label">
              <span>代理地址（支持 http://、https://、socks5://）</span>
              <input
                v-model.trim="proxyDraft.proxyUrl"
                class="form-input mono-text"
                placeholder="例如 http://127.0.0.1:7890 或 socks5://192.168.1.2:7890"
              />
              <div class="proxy-presets">
                <button
                  v-if="status?.mihomo_proxy_url"
                  type="button"
                  class="preset-chip mono-text"
                  :class="{ active: proxyDraft.proxyUrl === status.mihomo_proxy_url }"
                  @click="proxyDraft.proxyUrl = status.mihomo_proxy_url"
                >
                  使用内置 Mihomo ({{ status.mihomo_proxy_url }} · {{ status.mihomo_running ? '运行中' : '未启动' }})
                </button>
                <button
                  v-if="status?.mihomo_proxy_url !== 'http://127.0.0.1:7890'"
                  type="button"
                  class="preset-chip mono-text"
                  :class="{ active: proxyDraft.proxyUrl === 'http://127.0.0.1:7890' }"
                  @click="proxyDraft.proxyUrl = 'http://127.0.0.1:7890'"
                >
                  http://127.0.0.1:7890
                </button>
                <button
                  type="button"
                  class="preset-chip"
                  :class="{ active: proxyDraft.proxyUrl === '' }"
                  @click="proxyDraft.proxyUrl = ''"
                >
                  清空（直连）
                </button>
              </div>
            </label>
            <label class="field-label">
              <span>免代理白名单（NO_PROXY，逗号分隔）</span>
              <input
                v-model.trim="proxyDraft.noProxy"
                class="form-input mono-text"
                placeholder="localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"
              />
            </label>
            <div v-if="proxyTestResult" class="proxy-test-box" :class="proxyTestResult.ok ? 'is-ok' : 'is-bad'">
              <span>{{ proxyTestResult.message }}</span>
            </div>
            <div class="action-row">
              <button
                type="button"
                class="btn btn-secondary"
                :disabled="!proxyDraft.proxyUrl || proxyBusy"
                @click="testNetworkProxy"
              >
                {{ proxyTesting ? '测试中…' : '测试代理连通性' }}
              </button>
              <button
                type="submit"
                class="btn btn-primary"
                :disabled="proxyBusy || status?.read_only"
              >
                {{ proxyApplying ? '应用中…' : (status?.can_apply_daemon_proxy ? '保存并应用到 Docker' : '保存并生成宿主机命令') }}
              </button>
            </div>
          </form>
          <div v-if="proxyManualCmd" class="mount-snippet-box">
            <div class="snippet-head">
              <span class="muted-small">在宿主机 SSH 终端执行以下命令使 Docker 代理生效：</span>
              <button type="button" class="btn btn-ghost btn-sm" @click="copyProxyManualCmd"><Copy :size="13" /> 复制命令</button>
            </div>
            <pre class="code-preview">{{ proxyManualCmd }}</pre>
          </div>
          <div v-else-if="!status?.can_apply_daemon_proxy" class="tip-box">
            <strong>提示：</strong>当前 GateHome 运行在容器或无免密 sudo 环境，点击上方「保存并生成宿主机命令」后，将自动生成 systemd 代理配置命令供宿主机一键执行。
          </div>
        </SpotlightCard>

        <SpotlightCard class="settings-card settings-card-wide">
          <div class="res-head">
            <h2>Docker 版 GateHome 挂载指引</h2>
            <button type="button" class="btn btn-ghost btn-sm" @click="copyMountSnippet"><Copy :size="13" /> 复制配置</button>
          </div>
          <p class="muted-text">
            Linux 原生部署的 GateHome 可直接读取宿主机 <span class="mono-text">/var/run/docker.sock</span>；若 GateHome 以 Docker 容器方式运行，请在 <span class="mono-text">compose.yaml</span> 中添加以下挂载与组权限：
          </p>
          <pre class="code-preview">{{ dockerMountSnippet }}</pre>
          <div class="tip-box">
            <strong>安全说明：</strong>GateHome 容器默认使用非 root UID <span class="mono-text">10001</span> 运行，通过 <span class="mono-text">group_add</span> 附加宿主机 <span class="mono-text">docker</span> 组 GID（可执行 <span class="mono-text">stat -c %g /var/run/docker.sock</span> 查看）即可无须特权模式访问 Socket。
          </div>
        </SpotlightCard>
      </div>
    </section>

    <!-- ==================== MODAL: CREATE CONTAINER (Form + docker run parser) ==================== -->
    <div v-if="createModal.open" class="modal-backdrop" @click.self="createModal.open = false">
      <div class="modal-box">
        <header class="modal-head">
          <div>
            <h2>新建 Docker 容器</h2>
            <p class="muted-small">支持表单填写，或直接粘贴 <span class="mono-text">docker run</span> 命令一键解析</p>
          </div>
          <button type="button" class="btn btn-ghost btn-sm" @click="createModal.open = false"><X :size="16" /></button>
        </header>
        <div class="modal-tabs">
          <button type="button" class="pill-btn" :class="{ active: createModal.mode === 'form' }" @click="createModal.mode = 'form'">可视化表单</button>
          <button type="button" class="pill-btn" :class="{ active: createModal.mode === 'cmd' }" @click="createModal.mode = 'cmd'">粘贴 docker run 解析</button>
        </div>
        <div class="modal-body">
          <div v-if="createModal.mode === 'cmd'" class="cmd-parse-box">
            <label class="field-label">
              <span>粘贴 docker run 命令</span>
              <textarea
                v-model="createModal.cmdText"
                rows="5"
                class="form-input mono-text"
                placeholder="docker run -d --name uptime-kuma -p 3001:3001 -e TZ=Asia/Shanghai -v /opt/uptime-kuma:/app/data --restart unless-stopped louislam/uptime-kuma:1"
              />
            </label>
            <button type="button" class="btn btn-primary" @click="parseDockerRunCommand">解析并填充表单</button>
          </div>
          <div v-else class="form-grid-2">
            <div v-if="!createModal.imagesLoading && !localImageOptions.length" class="warn-note span-2 missing-image-bar">
              <span>当前暂无已下载的本地镜像，请先拉取镜像后再新建容器。</span>
              <button type="button" class="btn btn-secondary btn-sm" @click="goPullImageFromCreate('')">前往拉取镜像</button>
            </div>
            <div v-else-if="createModal.missingImage" class="warn-note span-2 missing-image-bar">
              <span>镜像 <strong class="mono-text">{{ createModal.missingImage }}</strong> 尚未下载到本地，请先拉取后再新建容器。</span>
              <button type="button" class="btn btn-secondary btn-sm" @click="goPullImageFromCreate(createModal.missingImage)">去拉取该镜像</button>
            </div>
            <label class="field-label">
              <span>容器名称</span>
              <input v-model.trim="createModal.name" class="form-input mono-text" placeholder="my-service" />
            </label>
            <label class="field-label">
              <span class="label-inline">
                <span>选择已下载镜像 *</span>
                <button type="button" class="link-btn" @click="goPullImageFromCreate('')">去拉取新镜像</button>
              </span>
              <select
                v-model="createModal.image"
                class="form-input mono-text"
                :disabled="createModal.imagesLoading || !localImageOptions.length"
                required
                @change="createModal.missingImage = ''"
              >
                <option value="" disabled>
                  {{ createModal.imagesLoading ? '正在加载本地镜像…' : (localImageOptions.length ? '请选择本地已下载镜像' : '暂无本地镜像，请先下载') }}
                </option>
                <option v-for="opt in localImageOptions" :key="opt.tag" :value="opt.tag">
                  {{ opt.tag }} ({{ formatBytes(opt.size) }})
                </option>
              </select>
            </label>
            <label class="field-label">
              <span>网络模式</span>
              <input v-model.trim="createModal.network_mode" class="form-input mono-text" placeholder="bridge / host" />
            </label>
            <label class="field-label">
              <span>重启策略</span>
              <select v-model="createModal.restart_policy" class="form-input">
                <option value="unless-stopped">unless-stopped（推荐）</option>
                <option value="always">always</option>
                <option value="on-failure">on-failure</option>
                <option value="no">no</option>
              </select>
            </label>
            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">端口映射</div>
                  <div class="muted-small">分别填写宿主机端口与容器内部端口，无需手写冒号和协议</div>
                </div>
                <div class="action-row">
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm"
                    :disabled="!createModal.image || createModal.inspectingPorts"
                    @click="importImageExposedPorts(createModal)"
                  >
                    {{ createModal.inspectingPorts ? '读取中…' : '自动填入镜像端口' }}
                  </button>
                  <button type="button" class="btn btn-secondary btn-sm" @click="addPortRow(createModal)">
                    <Plus :size="13" /> 添加端口
                  </button>
                </div>
              </div>
              <div v-if="createModal.network_mode === 'host'" class="warn-note">
                当前为 <span class="mono-text">host</span> 网络模式，容器直接使用宿主机端口，端口映射不会生效。
              </div>
              <div v-if="createModal.ports.length" class="struct-cols struct-cols-port">
                <span>宿主机端口</span>
                <span />
                <span>容器端口</span>
                <span>协议</span>
                <span />
              </div>
              <div v-if="createModal.ports.length" class="struct-list" :class="{ 'is-muted': createModal.network_mode === 'host' }">
                <div v-for="(row, idx) in createModal.ports" :key="idx" class="struct-row struct-cols-port">
                  <input v-model.trim="row.host" type="text" class="form-input form-input-sm mono-text" placeholder="如 8080" />
                  <span class="struct-arrow">→</span>
                  <input v-model.trim="row.container" type="text" class="form-input form-input-sm mono-text" placeholder="如 80" />
                  <select v-model="row.proto" class="form-input form-input-sm mono-text">
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                  </select>
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removePortRow(createModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未添加端口映射，点击右上角「添加端口」或「自动填入镜像端口」</div>
            </div>

            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">目录挂载（数据卷）</div>
                  <div class="muted-small">左侧填宿主机绝对路径（或卷名），右侧填容器内目录</div>
                </div>
                <div class="action-row">
                  <button
                    type="button"
                    class="btn btn-ghost btn-sm"
                    :disabled="!createModal.image || createModal.inspectingVolumes"
                    @click="importImageDefaultVolumes(createModal)"
                  >
                    {{ createModal.inspectingVolumes ? '读取中…' : '自动填入镜像卷' }}
                  </button>
                  <button type="button" class="btn btn-secondary btn-sm" @click="addBindRow(createModal)">
                    <Plus :size="13" /> 添加挂载
                  </button>
                </div>
              </div>
              <div v-if="createModal.binds.length" class="struct-cols struct-cols-bind">
                <span>宿主机目录 / 卷名</span>
                <span />
                <span>容器内目录</span>
                <span>权限</span>
                <span />
              </div>
              <div v-if="createModal.binds.length" class="struct-list">
                <div v-for="(row, idx) in createModal.binds" :key="idx" class="struct-row struct-cols-bind">
                  <input v-model.trim="row.host" type="text" class="form-input form-input-sm mono-text" placeholder="如 /opt/app/data" />
                  <span class="struct-arrow">→</span>
                  <input v-model.trim="row.container" type="text" class="form-input form-input-sm mono-text" placeholder="如 /data" />
                  <select v-model="row.mode" class="form-input form-input-sm">
                    <option value="rw">读写 (rw)</option>
                    <option value="ro">只读 (ro)</option>
                  </select>
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removeBindRow(createModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未添加目录挂载，点击右上角「添加挂载」或「自动填入镜像卷」</div>
            </div>
            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">环境变量</div>
                  <div class="muted-small">逐行填写变量名与变量值</div>
                </div>
                <button type="button" class="btn btn-secondary btn-sm" @click="addEnvRow(createModal)">
                  <Plus :size="13" /> 添加变量
                </button>
              </div>
              <div v-if="createModal.envs.length" class="struct-cols struct-cols-env">
                <span>变量名 (KEY)</span>
                <span />
                <span>变量值 (VALUE)</span>
                <span />
              </div>
              <div v-if="createModal.envs.length" class="struct-list">
                <div v-for="(row, idx) in createModal.envs" :key="idx" class="struct-row struct-cols-env">
                  <input v-model.trim="row.key" type="text" class="form-input form-input-sm mono-text" placeholder="如 TZ" />
                  <span class="struct-arrow">=</span>
                  <input v-model="row.value" type="text" class="form-input form-input-sm mono-text" placeholder="如 Asia/Shanghai" />
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removeEnvRow(createModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未添加环境变量，点击右上角「添加变量」新增</div>
            </div>
          </div>
        </div>
        <footer class="modal-foot">
          <button type="button" class="btn btn-secondary" @click="createModal.open = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="createModal.busy || !selectedCreateImageValid" @click="submitCreateContainer">
            {{ createModal.busy ? '创建启动中…' : '创建并启动容器' }}
          </button>
        </footer>
      </div>
    </div>

    <!-- ==================== MODAL: EDIT / RECREATE CONTAINER ==================== -->
    <div v-if="editModal.open" class="modal-backdrop" @click.self="editModal.open = false">
      <div class="modal-box">
        <header class="modal-head">
          <div>
            <h2>编辑容器配置 · {{ editModal.name }}</h2>
            <p class="muted-small">修改镜像、端口、环境变量或卷挂载后将平滑重建容器（失败自动回滚）</p>
          </div>
          <button type="button" class="btn btn-ghost btn-sm" @click="editModal.open = false"><X :size="16" /></button>
        </header>
        <div class="modal-body">
          <div class="form-grid-2">
            <label class="field-label">
              <span>镜像标签</span>
              <input v-model.trim="editModal.image" class="form-input mono-text" />
            </label>
            <label class="field-label">
              <span>重启策略</span>
              <select v-model="editModal.restart_policy" class="form-input">
                <option value="unless-stopped">unless-stopped</option>
                <option value="always">always</option>
                <option value="on-failure">on-failure</option>
                <option value="no">no</option>
              </select>
            </label>
            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">端口映射</div>
                </div>
                <button type="button" class="btn btn-secondary btn-sm" @click="addPortRow(editModal)">
                  <Plus :size="13" /> 添加端口
                </button>
              </div>
              <div v-if="editModal.network_mode === 'host'" class="warn-note">
                当前为 <span class="mono-text">host</span> 网络模式，端口映射不会生效。
              </div>
              <div v-if="editModal.ports.length" class="struct-cols struct-cols-port">
                <span>宿主机端口</span>
                <span />
                <span>容器端口</span>
                <span>协议</span>
                <span />
              </div>
              <div v-if="editModal.ports.length" class="struct-list" :class="{ 'is-muted': editModal.network_mode === 'host' }">
                <div v-for="(row, idx) in editModal.ports" :key="idx" class="struct-row struct-cols-port">
                  <input v-model.trim="row.host" type="text" class="form-input form-input-sm mono-text" placeholder="如 8080" />
                  <span class="struct-arrow">→</span>
                  <input v-model.trim="row.container" type="text" class="form-input form-input-sm mono-text" placeholder="如 80" />
                  <select v-model="row.proto" class="form-input form-input-sm mono-text">
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                  </select>
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removePortRow(editModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未配置端口映射</div>
            </div>
            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">目录挂载（数据卷）</div>
                </div>
                <button type="button" class="btn btn-secondary btn-sm" @click="addBindRow(editModal)">
                  <Plus :size="13" /> 添加挂载
                </button>
              </div>
              <div v-if="editModal.binds.length" class="struct-cols struct-cols-bind">
                <span>宿主机目录 / 卷名</span>
                <span />
                <span>容器内目录</span>
                <span>权限</span>
                <span />
              </div>
              <div v-if="editModal.binds.length" class="struct-list">
                <div v-for="(row, idx) in editModal.binds" :key="idx" class="struct-row struct-cols-bind">
                  <input v-model.trim="row.host" type="text" class="form-input form-input-sm mono-text" placeholder="如 /opt/app/data" />
                  <span class="struct-arrow">→</span>
                  <input v-model.trim="row.container" type="text" class="form-input form-input-sm mono-text" placeholder="如 /data" />
                  <select v-model="row.mode" class="form-input form-input-sm">
                    <option value="rw">读写 (rw)</option>
                    <option value="ro">只读 (ro)</option>
                  </select>
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removeBindRow(editModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未配置目录挂载</div>
            </div>
            <div class="struct-section span-2">
              <div class="struct-head">
                <div>
                  <div class="struct-title">环境变量</div>
                </div>
                <button type="button" class="btn btn-secondary btn-sm" @click="addEnvRow(editModal)">
                  <Plus :size="13" /> 添加变量
                </button>
              </div>
              <div v-if="editModal.envs.length" class="struct-cols struct-cols-env">
                <span>变量名 (KEY)</span>
                <span />
                <span>变量值 (VALUE)</span>
                <span />
              </div>
              <div v-if="editModal.envs.length" class="struct-list">
                <div v-for="(row, idx) in editModal.envs" :key="idx" class="struct-row struct-cols-env">
                  <input v-model.trim="row.key" type="text" class="form-input form-input-sm mono-text" placeholder="如 TZ" />
                  <span class="struct-arrow">=</span>
                  <input v-model="row.value" type="text" class="form-input form-input-sm mono-text" placeholder="如 Asia/Shanghai" />
                  <button type="button" class="btn btn-ghost btn-sm text-bad struct-del" title="删除" @click="removeEnvRow(editModal, idx)">
                    <X :size="13" />
                  </button>
                </div>
              </div>
              <div v-else class="struct-empty">暂未配置环境变量</div>
            </div>
          </div>
        </div>
        <footer class="modal-foot">
          <button type="button" class="btn btn-secondary" @click="editModal.open = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="editModal.busy" @click="submitEditContainer">
            {{ editModal.busy ? '重建中…' : '保存并重建容器' }}
          </button>
        </footer>
      </div>
    </div>

    <!-- ==================== MODAL: NEW COMPOSE STACK ==================== -->
    <div v-if="composeModal.open" class="modal-backdrop" @click.self="composeModal.open = false">
      <div class="modal-box">
        <header class="modal-head">
          <div>
            <h2>新建 Docker Compose 编排</h2>
            <p class="muted-small">保存至白名单根目录并自动部署启动编排内服务</p>
          </div>
          <button type="button" class="btn btn-ghost btn-sm" @click="composeModal.open = false"><X :size="16" /></button>
        </header>
        <div class="modal-body">
          <div class="form-grid-2">
            <label class="field-label">
              <span>项目名称 *</span>
              <input v-model.trim="composeModal.project" class="form-input mono-text" placeholder="my-stack" />
            </label>
            <label class="field-label">
              <span>保存根目录</span>
              <select v-model="composeModal.root" class="form-input mono-text">
                <option v-for="r in status?.compose_roots || ['/opt/stacks']" :key="r" :value="r">{{ r }}</option>
              </select>
            </label>
            <div class="tpl-bar span-2">
              <span class="muted-small">快捷模板：</span>
              <button type="button" class="btn btn-secondary btn-sm" @click="applyComposeTemplate('nginx')">Nginx</button>
              <button type="button" class="btn btn-secondary btn-sm" @click="applyComposeTemplate('redis')">Redis</button>
              <button type="button" class="btn btn-secondary btn-sm" @click="applyComposeTemplate('memos')">Memos</button>
            </div>
            <label class="field-label span-2">
              <span>compose.yaml 内容 *</span>
              <textarea v-model="composeModal.yaml" rows="9" spellcheck="false" class="form-input mono-text" />
            </label>
            <label class="field-label span-2">
              <span>.env 环境变量（可选）</span>
              <textarea v-model="composeModal.env" rows="2" spellcheck="false" class="form-input mono-text" placeholder="TZ=Asia/Shanghai" />
            </label>
          </div>
        </div>
        <footer class="modal-foot">
          <button type="button" class="btn btn-secondary" @click="composeModal.open = false">取消</button>
          <button type="button" class="btn btn-secondary" :disabled="composeModal.busy" @click="submitNewCompose(false)">仅保存</button>
          <button type="button" class="btn btn-primary" :disabled="composeModal.busy" @click="submitNewCompose(true)">
            {{ composeModal.busy ? '部署中…' : '保存并部署启动' }}
          </button>
        </footer>
      </div>
    </div>

    <!-- ==================== MODAL: EXEC WEB TERMINAL ==================== -->
    <div v-if="execModal.open" class="modal-backdrop" @click.self="closeExecModal">
      <div class="modal-box modal-wide">
        <header class="modal-head">
          <div>
            <h2>容器终端 · {{ execModal.name }}</h2>
            <p class="muted-small">
              {{ execModal.connected ? `已连接 (${execModal.shell})` : (execModal.connecting ? '正在连接终端…' : '终端已断开') }}
            </p>
          </div>
          <div class="action-row">
            <select v-model="execModal.shell" class="form-input form-input-sm mono-text" @change="reconnectExecTerminal">
              <option value="/bin/sh">/bin/sh</option>
              <option value="/bin/bash">/bin/bash</option>
              <option value="/bin/ash">/bin/ash</option>
            </select>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="execModal.connecting" @click="reconnectExecTerminal">重连</button>
            <button type="button" class="btn btn-ghost btn-sm" @click="execModal.output = ''">清屏</button>
            <button type="button" class="btn btn-ghost btn-sm" @click="closeExecModal"><X :size="16" /></button>
          </div>
        </header>
        <div class="modal-body">
          <pre ref="execOutputEl" class="terminal-box exec-terminal-pre">{{ execModal.output || '等待终端输出…' }}</pre>
          <div class="exec-input-bar">
            <span class="mono-text exec-prompt">$</span>
            <input
              ref="execInputEl"
              v-model="execModal.cmd"
              type="text"
              class="form-input mono-text exec-cmd-input"
              :disabled="!execModal.connected"
              placeholder="输入命令后按回车执行（支持 ↑/↓ 历史记录）"
              @keydown.enter.prevent="sendExecCommand"
              @keydown.up.prevent="browseExecHistory(-1)"
              @keydown.down.prevent="browseExecHistory(1)"
            />
            <button type="button" class="btn btn-primary btn-sm" :disabled="!execModal.connected" @click="sendExecCommand">发送</button>
            <button type="button" class="btn btn-secondary btn-sm mono-text" :disabled="!execModal.connected" title="发送中断信号 SIGINT" @click="sendExecControl('\x03')">Ctrl+C</button>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== MODAL: UPGRADE CONTAINER PROGRESS ==================== -->
    <div v-if="upgradeModal.open" class="modal-backdrop">
      <div class="modal-box modal-sm">
        <header class="modal-head">
          <div>
            <h2>更新容器镜像 · {{ upgradeModal.name }}</h2>
            <p class="muted-small mono-text">{{ upgradeModal.image }}</p>
          </div>
          <button v-if="!upgradeModal.active" type="button" class="btn btn-ghost btn-sm" @click="upgradeModal.open = false"><X :size="16" /></button>
        </header>
        <div class="modal-body">
          <div class="pull-progress-box" :class="{ 'is-error': !!upgradeModal.error }">
            <div class="pull-progress-head">
              <div class="pull-progress-title">
                <span class="mono-text pull-image-name">{{ upgradeModal.message || '正在准备升级…' }}</span>
                <span v-if="upgradeModal.usedProxy" class="badge badge-info">经由 {{ upgradeModal.usedProxy }}</span>
              </div>
              <span v-if="!upgradeModal.error" class="mono-text pull-pct">{{ upgradeModal.percent }}%</span>
            </div>
            <div v-if="!upgradeModal.error" class="pull-bar-track">
              <div
                class="pull-bar-fill"
                :class="{ 'is-indeterminate': upgradeModal.active && upgradeModal.percent === 0 }"
                :style="{ width: `${upgradeModal.percent}%` }"
              />
            </div>
            <div class="pull-progress-meta">
              <span :class="upgradeModal.error ? 'text-bad' : 'muted-small'">
                {{ upgradeModal.error || (upgradeModal.active ? '拉取最新镜像并平滑重建（失败将自动回滚原容器）' : '升级完成') }}
              </span>
              <span v-if="!upgradeModal.error && upgradeModal.totalBytes > 0" class="mono-text muted-small">
                {{ formatBytes(upgradeModal.downloadedBytes) }} / {{ formatBytes(upgradeModal.totalBytes) }}
              </span>
            </div>
            <div v-if="!upgradeModal.error && upgradeModal.layers.length" class="pull-layers">
              <div v-for="layer in upgradeModal.layers" :key="layer.id" class="pull-layer-row">
                <span class="mono-text layer-id">{{ layer.id.slice(0, 12) }}</span>
                <span class="layer-status">{{ layer.status }}</span>
                <div class="layer-bar-track">
                  <div class="layer-bar-fill" :style="{ width: `${layer.percent}%` }" />
                </div>
                <span class="mono-text layer-pct">{{ layer.percent }}%</span>
              </div>
            </div>
          </div>
        </div>
        <footer class="modal-foot">
          <button v-if="upgradeModal.active" type="button" class="btn btn-secondary" @click="cancelUpgradeContainer">取消</button>
          <button v-else type="button" class="btn btn-primary" @click="upgradeModal.open = false">关闭</button>
        </footer>
      </div>
    </div>

    <!-- ==================== MODAL: LOGS ==================== -->
    <div v-if="logsModal.open" class="modal-backdrop" @click.self="logsModal.open = false">
      <div class="modal-box modal-wide">
        <header class="modal-head">
          <div>
            <h2>容器日志 · {{ logsModal.name }}</h2>
            <p class="muted-small">最近 {{ logsModal.tail }} 行标准输出与错误日志</p>
          </div>
          <div class="action-row">
            <select v-model.number="logsModal.tail" class="form-input form-input-sm" @change="fetchLogs">
              <option :value="100">100 行</option>
              <option :value="200">200 行</option>
              <option :value="500">500 行</option>
            </select>
            <button type="button" class="btn btn-secondary btn-sm" @click="fetchLogs"><RefreshCw :size="13" /> 刷新</button>
            <button type="button" class="btn btn-ghost btn-sm" @click="logsModal.open = false"><X :size="16" /></button>
          </div>
        </header>
        <div class="modal-body">
          <pre class="terminal-box modal-logs-pre">{{ logsModal.content || '暂无日志输出' }}</pre>
        </div>
      </div>
    </div>

    <!-- ==================== MODAL: ONE-CLICK REVERSE PROXY ==================== -->
    <div v-if="proxyModal.open" class="modal-backdrop" @click.self="proxyModal.open = false">
      <div class="modal-box modal-sm">
        <header class="modal-head">
          <h2>一键生成 GateHome 反代</h2>
          <button type="button" class="btn btn-ghost btn-sm" @click="proxyModal.open = false"><X :size="16" /></button>
        </header>
        <div class="modal-body">
          <div class="form-grid-1">
            <label class="field-label">
              <span>所属反代组</span>
              <select v-model="proxyModal.groupId" class="form-input">
                <option v-for="g in proxyModal.groups" :key="g.id" :value="g.id">
                  {{ g.name }} ({{ g.domain_suffix || '自定义域名' }})
                </option>
              </select>
            </label>
            <label class="field-label">
              <span>服务名称</span>
              <input v-model.trim="proxyModal.name" class="form-input" />
            </label>
            <label class="field-label">
              <span>访问域名 *</span>
              <input v-model.trim="proxyModal.host" class="form-input mono-text" placeholder="app.example.com" />
            </label>
            <label class="field-label">
              <span>上游地址 *</span>
              <input v-model.trim="proxyModal.upstream" class="form-input mono-text" placeholder="http://127.0.0.1:8080" />
            </label>
          </div>
        </div>
        <footer class="modal-foot">
          <button type="button" class="btn btn-secondary" @click="proxyModal.open = false">取消</button>
          <button type="button" class="btn btn-primary" :disabled="proxyModal.busy || !proxyModal.host || !proxyModal.upstream" @click="submitQuickProxy">
            {{ proxyModal.busy ? '创建中…' : '创建反向代理' }}
          </button>
        </footer>
      </div>
    </div>
  </div>
</template>

<script setup>
import '@/styles/reports.css'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ArrowRight, Box, Copy, Cpu, Download, Edit3, FileCode, Globe, Layers,
  Plus, RefreshCw, RotateCw, Search, Server, Terminal, Trash2, X
} from 'lucide-vue-next'
import SpotlightCard from '@/components/SpotlightCard.vue'
import { adminApi } from '@/api/admin'
import { copyText } from '@/api/clipboard'
import { formatBytes } from '@/api/reports'
import { useToast } from '@/composables/useToast'

const route = useRoute()
const router = useRouter()
const toast = useToast()

const hubTabs = [
  { key: 'containers', label: '容器列表', to: '/docker' },
  { key: 'compose', label: 'Compose 编排', to: '/docker/compose' },
  { key: 'resources', label: '镜像与资源', to: '/docker/resources' },
  { key: 'settings', label: '接入与 Sock 配置', to: '/docker/settings' }
]
const activeTab = computed(() => route.meta.dockerTab || 'containers')
function goTab(key) {
  const target = hubTabs.find(t => t.key === key)
  if (target) router.push(target.to)
}

const dockerMountSnippet = `services:
  gatehouse:
    # 宿主机执行 stat -c %g /var/run/docker.sock 获取 GID
    group_add:
      - "\${DOCKER_GID:-999}"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      # 如需在线新建/编辑 Compose 编排文件，挂载宿主机编排目录：
      - /opt/stacks:/opt/stacks:rw`

const status = ref(null)
const loading = ref(false)
const busyId = ref('')
const containers = ref([])
const containerStats = ref({})
const containerFilter = ref('all')
const searchQuery = ref('')

const stacks = ref([])
const selectedStack = ref(null)
const editorTab = ref('yaml')
const editorFile = reactive({ project: '', path: '', yaml: '', env: '' })
const composeBusy = ref(false)
const composeOutput = ref('')

const images = ref([])
const networks = ref([])
const volumes = ref([])
const pullImageName = ref('')
const newNetworkName = ref('')
const resBusy = ref(false)
const pullState = reactive({
  active: false,
  image: '',
  usedProxy: '',
  phase: '',
  message: '',
  percent: 0,
  downloadedBytes: 0,
  totalBytes: 0,
  layersDone: 0,
  layersTotal: 0,
  layers: [],
  error: ''
})
let pullAbortController = null

const pullProxyPresets = [
  { label: 'docker.1ms.run', value: 'docker.1ms.run' },
  { label: 'docker.m.daocloud.io', value: 'docker.m.daocloud.io' },
  { label: 'hub.rat.dev', value: 'hub.rat.dev' },
  { label: '直连（清空）', value: '' }
]

const cfgDraft = reactive({ endpoint: 'unix:///var/run/docker.sock', rootsText: '/opt/stacks', read_only: false, pull_proxy: '' })
const cfgBusy = ref(false)
const proxyDraft = reactive({
  proxyUrl: '',
  noProxy: 'localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16'
})
const proxyTesting = ref(false)
const proxyApplying = ref(false)
const proxyBusy = computed(() => proxyTesting.value || proxyApplying.value)
const proxyTestResult = ref(null)
const proxyManualCmd = ref('')
const activeDaemonProxy = computed(() => status.value?.daemon_https_proxy || status.value?.daemon_http_proxy || '')

// Host Linux one-click installer state
const installForm = reactive({
  mirror: 'aliyun',
  install_compose: true,
  configure_daemon: true,
  enable_systemd: true
})
const installStatus = ref({ running: false, done: false, success: false, step: 0, step_label: '', logs: [] })
const installLogEl = ref(null)
let installPollTimer = null

const showLinuxInstaller = computed(() =>
  status.value && !status.value.connected && status.value.host?.is_linux_host && activeTab.value !== 'settings'
)

const installLogText = computed(() => {
  if (installStatus.value.logs?.length) return installStatus.value.logs.join('\n')
  const h = status.value?.host
  return `[就绪] 系统：${h?.distro || 'Linux'} (${h?.arch || 'amd64'})\n` +
    `[就绪] 包管理器：${h?.package_manager || '自动检测'} · systemd：${h?.has_systemd ? '可用' : '不可用'}\n` +
    `[提示] 点击左侧「一键安装 Docker & Compose」开始实时安装…`
})

const engineBadgeText = computed(() => {
  if (!status.value) return '正在探测 Docker 引擎…'
  if (!status.value.connected) {
    if (status.value.host?.is_linux_host) return 'Linux 宿主机 · 未安装 Docker'
    if (status.value.host?.in_container) return 'Docker 容器版 · 未挂载 docker.sock'
    return '未连接 Docker 引擎'
  }
  const modeLabel = status.value.mode === 'linux-host'
    ? 'Linux 本机直连'
    : status.value.mode === 'docker-mount'
      ? 'Docker 挂载 sock'
      : '远程引擎'
  return `${modeLabel} · v${status.value.engine_version}${status.value.read_only ? ' (只读)' : ''}`
})

const runningCount = computed(() => containers.value.filter(c => c.state === 'running').length)
const composeManagedCount = computed(() => containers.value.filter(c => !!c.compose_project).length)
const totalImageSize = computed(() => images.value.reduce((acc, i) => acc + (i.size || 0), 0))
const envFilePath = computed(() => {
  if (!editorFile.path) return '.env'
  const idx = editorFile.path.lastIndexOf('/')
  return idx >= 0 ? `${editorFile.path.slice(0, idx)}/.env` : '.env'
})

const filteredContainers = computed(() => {
  const q = searchQuery.value.toLowerCase()
  return containers.value.filter(c => {
    if (containerFilter.value === 'running' && c.state !== 'running') return false
    if (containerFilter.value === 'stopped' && c.state === 'running') return false
    if (containerFilter.value === 'compose' && !c.compose_project) return false
    if (!q) return true
    return [c.name, c.image, c.compose_project, ...(c.port_strings || [])].join(' ').toLowerCase().includes(q)
  })
})

function containerAbbr(name) {
  return (name || 'DK').replace(/[^a-zA-Z0-9]/g, '').slice(0, 2).toUpperCase() || 'DK'
}

function firstPublicPort(c) {
  const found = (c.ports || []).find(p => p.public_port > 0)
  return found ? found.public_port : 0
}

async function loadStatusAndConfig() {
  const [st, cfg] = await Promise.all([adminApi.dockerStatus(), adminApi.dockerConfig()])
  status.value = st
  cfgDraft.endpoint = cfg.endpoint || 'unix:///var/run/docker.sock'
  cfgDraft.rootsText = (cfg.compose_roots || ['/opt/stacks']).join('\n')
  cfgDraft.read_only = !!cfg.read_only
  cfgDraft.pull_proxy = cfg.pull_proxy || ''
  proxyDraft.proxyUrl = cfg.https_proxy || cfg.http_proxy || st.daemon_https_proxy || st.daemon_http_proxy || ''
  proxyDraft.noProxy = cfg.no_proxy || st.daemon_no_proxy || 'localhost,127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16'
}

async function loadContainers() {
  if (!status.value?.connected) return
  const res = await adminApi.dockerContainers()
  containers.value = res.items || []
  loadContainerStats()
}

async function loadContainerStats() {
  if (!status.value?.connected) return
  try {
    const res = await adminApi.dockerContainersStats()
    containerStats.value = res.stats || {}
  } catch {
    // Stats are best-effort; ignore transient failures.
  }
}

async function loadComposeStacks() {
  if (!status.value?.connected) return
  const res = await adminApi.dockerComposeStacks()
  stacks.value = res.items || []
  if (stacks.value.length && (!selectedStack.value || !stacks.value.some(s => s.project === selectedStack.value.project))) {
    await selectStack(stacks.value[0])
  }
}

async function selectStack(st) {
  selectedStack.value = st
  editorTab.value = 'yaml'
  editorFile.project = st.project
  editorFile.path = st.file_path || ''
  editorFile.yaml = ''
  editorFile.env = ''
  if (st.editable && st.file_path) {
    try {
      const data = await adminApi.dockerReadComposeFile(st.file_path)
      editorFile.yaml = data.yaml || ''
      editorFile.env = data.env || ''
    } catch (err) {
      toast.error(err.message)
    }
  }
}

async function loadResources() {
  if (!status.value?.connected) return
  const [imgRes, netRes, volRes] = await Promise.all([
    adminApi.dockerImages(),
    adminApi.dockerNetworks(),
    adminApi.dockerVolumes()
  ])
  images.value = imgRes.items || []
  networks.value = netRes.items || []
  volumes.value = volRes.items || []
}

async function refreshAll() {
  loading.value = true
  try {
    await loadStatusAndConfig()
    if (status.value?.connected) {
      if (activeTab.value === 'containers') await loadContainers()
      else if (activeTab.value === 'compose') await loadComposeStacks()
      else if (activeTab.value === 'resources') await loadResources()
    } else if (status.value?.host?.is_linux_host) {
      await pollInstallStatusOnce()
    }
  } catch (err) {
    toast.error(err.message)
  } finally {
    loading.value = false
  }
}

watch(activeTab, () => { refreshAll() })

async function toggleContainer(c) {
  await runContainerAction(c, c.state === 'running' ? 'stop' : 'start')
}

async function runContainerAction(c, action) {
  busyId.value = c.id
  try {
    await adminApi.dockerContainerAction(c.id, action)
    const verb = { start: '已启动', stop: '已停止', restart: '已重启', remove: '已删除' }[action] || '已完成'
    toast.success(`容器 ${c.name} ${verb}`)
    await refreshAll()
  } catch (err) {
    toast.error(err.message)
  } finally {
    busyId.value = ''
  }
}

async function confirmRemoveContainer(c) {
  if (!window.confirm(`确定强制删除容器「${c.name}」吗？（不会删除挂载的数据卷）`)) return
  await runContainerAction(c, 'remove')
}

// ==================== Structured Port & Bind Helpers ====================
function parsePortRow(spec) {
  let s = (spec || '').trim()
  if (!s) return null
  let proto = 'tcp'
  const slashIdx = s.lastIndexOf('/')
  if (slashIdx > 0) {
    const p = s.slice(slashIdx + 1).trim().toLowerCase()
    if (p === 'tcp' || p === 'udp') proto = p
    s = s.slice(0, slashIdx)
  }
  const parts = s.split(':')
  if (parts.length === 1) {
    return { host: '', container: parts[0].trim(), proto }
  }
  if (parts.length === 2) {
    return { host: parts[0].trim(), container: parts[1].trim(), proto }
  }
  // Preserve explicit bind IP like "127.0.0.1:8080:80"
  return { host: `${parts[0].trim()}:${parts[1].trim()}`, container: parts[2].trim(), proto }
}

function serializePortRows(rows, networkMode) {
  if (networkMode === 'host') return []
  return (rows || [])
    .map(r => {
      const container = (r.container || '').trim()
      const host = (r.host || '').trim()
      const proto = (r.proto || 'tcp').trim().toLowerCase() === 'udp' ? 'udp' : 'tcp'
      if (!container) return ''
      return host ? `${host}:${container}/${proto}` : `${container}/${proto}`
    })
    .filter(Boolean)
}

function parseBindRow(spec) {
  const s = (spec || '').trim()
  if (!s) return null
  const parts = s.split(':')
  if (parts.length < 2) return null
  let mode = 'rw'
  let container = parts[1].trim()
  if (parts.length >= 3) {
    const last = parts[parts.length - 1].trim().toLowerCase()
    if (last === 'ro' || last === 'rw') {
      mode = last
      container = parts.slice(1, -1).join(':').trim()
    } else {
      container = parts.slice(1).join(':').trim()
    }
  }
  return { host: parts[0].trim(), container, mode }
}

function serializeBindRows(rows) {
  return (rows || [])
    .map(r => {
      const host = (r.host || '').trim()
      const container = (r.container || '').trim()
      const mode = r.mode === 'ro' ? 'ro' : 'rw'
      if (!host || !container) return ''
      return `${host}:${container}:${mode}`
    })
    .filter(Boolean)
}

function addPortRow(target) {
  target.ports.push({ host: '', container: '', proto: 'tcp' })
}

function removePortRow(target, idx) {
  target.ports.splice(idx, 1)
}

function addBindRow(target) {
  target.binds.push({ host: '', container: '', mode: 'rw' })
}

function removeBindRow(target, idx) {
  target.binds.splice(idx, 1)
}

function parseEnvRow(line) {
  const s = (line || '').trim()
  if (!s) return null
  const idx = s.indexOf('=')
  if (idx < 0) return { key: s, value: '' }
  return { key: s.slice(0, idx).trim(), value: s.slice(idx + 1) }
}

function serializeEnvRows(rows) {
  return (rows || [])
    .map(r => {
      const k = (r.key || '').trim()
      if (!k) return ''
      return `${k}=${r.value ?? ''}`
    })
    .filter(Boolean)
}

function addEnvRow(target) {
  target.envs.push({ key: '', value: '' })
}

function removeEnvRow(target, idx) {
  target.envs.splice(idx, 1)
}

async function importImageDefaultVolumes(target) {
  if (!target.image) return
  target.inspectingVolumes = true
  try {
    const res = await adminApi.dockerInspectImage(target.image)
    const vols = res.volumes || []
    if (!vols.length) {
      toast.info(`镜像 ${target.image} 未声明默认挂载卷，请手动添加`)
      return
    }
    const baseName = (target.name || target.image.split('/').pop()?.split(':')[0] || 'app').replace(/[^a-zA-Z0-9._-]/g, '-')
    const existing = new Set(target.binds.map(b => b.container))
    let added = 0
    for (const v of vols) {
      if (!v || existing.has(v)) continue
      existing.add(v)
      const sub = v.replace(/^\/+/, '').replace(/[^a-zA-Z0-9._/-]/g, '_') || 'data'
      target.binds.push({ host: `/opt/${baseName}/${sub}`, container: v, mode: 'rw' })
      added++
    }
    if (added > 0) toast.success(`已自动填入 ${added} 个镜像默认挂载卷`)
    else toast.info('镜像默认挂载卷已在列表中')
  } catch (err) {
    toast.error(err.message)
  } finally {
    target.inspectingVolumes = false
  }
}

async function importImageExposedPorts(target) {
  if (!target.image) return
  target.inspectingPorts = true
  try {
    const res = await adminApi.dockerInspectImage(target.image)
    const exposed = res.exposed_ports || []
    if (!exposed.length) {
      toast.info(`镜像 ${target.image} 未声明默认暴露端口，请手动添加`)
      return
    }
    const existing = new Set(target.ports.map(p => `${p.container}/${p.proto}`))
    let added = 0
    for (const spec of exposed) {
      const parsed = parsePortRow(spec)
      if (!parsed || !parsed.container) continue
      const key = `${parsed.container}/${parsed.proto}`
      if (existing.has(key)) continue
      existing.add(key)
      target.ports.push({ host: parsed.container, container: parsed.container, proto: parsed.proto })
      added++
    }
    if (added > 0) toast.success(`已自动填入 ${added} 个镜像暴露端口`)
    else toast.info('镜像暴露端口已在列表中')
  } catch (err) {
    toast.error(err.message)
  } finally {
    target.inspectingPorts = false
  }
}

// ==================== Create Container Modal ====================
const createModal = reactive({
  open: false, mode: 'form', busy: false, imagesLoading: false, inspectingPorts: false, inspectingVolumes: false, cmdText: '',
  name: '', image: '', missingImage: '', network_mode: 'bridge', restart_policy: 'unless-stopped',
  ports: [], binds: [], envs: [{ key: 'TZ', value: 'Asia/Shanghai' }]
})

const localImageOptions = computed(() => {
  const seen = new Set()
  const out = []
  for (const img of images.value || []) {
    if (img.dangling) continue
    for (const tag of img.repo_tags || []) {
      if (!tag || tag === '<none>:<none>' || seen.has(tag)) continue
      seen.add(tag)
      out.push({ tag, size: img.size || 0 })
    }
  }
  return out
})

const selectedCreateImageValid = computed(() =>
  !!createModal.image && localImageOptions.value.some(opt => opt.tag === createModal.image)
)

function findMatchingLocalImage(rawImage) {
  const target = (rawImage || '').trim()
  if (!target) return ''
  const exact = localImageOptions.value.find(opt => opt.tag === target)
  if (exact) return exact.tag
  if (!target.includes(':') && !target.includes('@')) {
    const withLatest = localImageOptions.value.find(opt => opt.tag === `${target}:latest`)
    if (withLatest) return withLatest.tag
  }
  return ''
}

function goPullImageFromCreate(presetImage = '') {
  createModal.open = false
  if (presetImage) pullImageName.value = presetImage
  goTab('resources')
}

async function openNewContainer() {
  Object.assign(createModal, {
    open: true, mode: 'form', busy: false, imagesLoading: true, inspectingPorts: false, inspectingVolumes: false, cmdText: '',
    name: '', image: '', missingImage: '', network_mode: 'bridge', restart_policy: 'unless-stopped',
    ports: [], binds: [], envs: [{ key: 'TZ', value: 'Asia/Shanghai' }]
  })
  try {
    const imgRes = await adminApi.dockerImages()
    images.value = imgRes.items || []
    if (localImageOptions.value.length) {
      createModal.image = localImageOptions.value[0].tag
    }
  } catch (err) {
    toast.error(err.message)
  } finally {
    createModal.imagesLoading = false
  }
}

function parseDockerRunCommand() {
  const raw = createModal.cmdText.replace(/\\\s*\n/g, ' ').trim()
  if (!raw) return toast.warn('请先粘贴 docker run 命令')
  const tokens = raw.match(/(?:[^\s"']+|"[^"]*"|'[^']*')+/g) || []
  const stripQ = s => s.replace(/^['"]|['"]$/g, '')
  const ports = [], binds = [], envs = []
  let name = '', net = 'bridge', restart = 'unless-stopped', image = ''
  for (let i = 0; i < tokens.length; i++) {
    const t = stripQ(tokens[i])
    if (i === 0 && t === 'docker') continue
    if (t === 'run' || t === '-d' || t === '--detach' || t === '-it' || t === '-i' || t === '-t' || t === '--rm') continue
    if ((t === '--name') && tokens[i + 1]) { name = stripQ(tokens[++i]); continue }
    if (t.startsWith('--name=')) { name = stripQ(t.slice(7)); continue }
    if ((t === '-p' || t === '--publish') && tokens[i + 1]) { ports.push(stripQ(tokens[++i])); continue }
    if ((t === '-v' || t === '--volume') && tokens[i + 1]) { binds.push(stripQ(tokens[++i])); continue }
    if ((t === '-e' || t === '--env') && tokens[i + 1]) { envs.push(stripQ(tokens[++i])); continue }
    if ((t === '--network' || t === '--net') && tokens[i + 1]) { net = stripQ(tokens[++i]); continue }
    if (t.startsWith('--network=')) { net = stripQ(t.slice(10)); continue }
    if (t === '--restart' && tokens[i + 1]) { restart = stripQ(tokens[++i]); continue }
    if (t.startsWith('--restart=')) { restart = stripQ(t.slice(10)); continue }
    if (t.startsWith('-')) { if (tokens[i + 1] && !tokens[i + 1].startsWith('-')) i++; continue }
    if (!image) image = t
  }
  if (name) createModal.name = name
  createModal.network_mode = net
  createModal.restart_policy = restart
  if (ports.length) createModal.ports = ports.map(parsePortRow).filter(Boolean)
  if (binds.length) createModal.binds = binds.map(parseBindRow).filter(Boolean)
  if (envs.length) createModal.envs = envs.map(parseEnvRow).filter(Boolean)
  createModal.mode = 'form'
  if (image) {
    const matched = findMatchingLocalImage(image)
    if (matched) {
      createModal.image = matched
      createModal.missingImage = ''
      toast.success('已解析 docker run 命令并匹配到本地镜像')
    } else {
      createModal.image = ''
      createModal.missingImage = image
      toast.warn(`镜像 ${image} 尚未下载，请先前往镜像管理拉取`)
    }
  } else {
    toast.success('已解析 docker run 命令并填充表单')
  }
}

function splitLines(txt) {
  return (txt || '').split('\n').map(s => s.trim()).filter(Boolean)
}

async function submitCreateContainer() {
  if (!selectedCreateImageValid.value) {
    toast.warn('请先选择已下载到本地的镜像')
    return
  }
  createModal.busy = true
  try {
    await adminApi.dockerCreateContainer({
      name: createModal.name,
      image: createModal.image,
      network_mode: createModal.network_mode,
      restart_policy: createModal.restart_policy,
      ports: serializePortRows(createModal.ports, createModal.network_mode),
      binds: serializeBindRows(createModal.binds),
      env: serializeEnvRows(createModal.envs),
      pull_image: false,
      start: true
    })
    createModal.open = false
    toast.success(`容器 ${createModal.name || createModal.image} 创建并启动成功`)
    await refreshAll()
  } catch (err) {
    toast.error(err.message)
  } finally {
    createModal.busy = false
  }
}

// ==================== Edit / Recreate Container Modal ====================
const editModal = reactive({
  open: false, busy: false, id: '', name: '', image: '', restart_policy: 'unless-stopped',
  network_mode: 'bridge', ports: [], envs: [], binds: []
})

async function openEditContainer(c) {
  try {
    const detail = await adminApi.dockerInspectContainer(c.id)
    Object.assign(editModal, {
      open: true, busy: false, id: detail.id, name: detail.name, image: detail.image,
      restart_policy: detail.restart_policy || 'unless-stopped',
      network_mode: detail.network_mode || 'bridge',
      ports: (detail.ports || []).map(parsePortRow).filter(Boolean),
      envs: (detail.env || []).map(parseEnvRow).filter(Boolean),
      binds: (detail.binds || []).map(parseBindRow).filter(Boolean)
    })
  } catch (err) {
    toast.error(err.message)
  }
}

async function submitEditContainer() {
  editModal.busy = true
  try {
    await adminApi.dockerRecreateContainer(editModal.id, {
      name: editModal.name,
      image: editModal.image,
      restart_policy: editModal.restart_policy,
      network_mode: editModal.network_mode,
      ports: serializePortRows(editModal.ports, editModal.network_mode),
      env: serializeEnvRows(editModal.envs),
      binds: serializeBindRows(editModal.binds)
    })
    editModal.open = false
    toast.success(`容器 ${editModal.name} 已按新配置重建`)
    await refreshAll()
  } catch (err) {
    toast.error(err.message)
  } finally {
    editModal.busy = false
  }
}

// ==================== Container Upgrade (Pull & Smooth Recreate) ====================
const upgradeModal = reactive({
  open: false, active: false, id: '', name: '', image: '', usedProxy: '',
  message: '', percent: 0, downloadedBytes: 0, totalBytes: 0, layers: [], error: ''
})
let upgradeAbortController = null

function cancelUpgradeContainer() {
  if (upgradeAbortController) {
    upgradeAbortController.abort()
    upgradeAbortController = null
  }
}

async function confirmUpgradeContainer(c) {
  if (!window.confirm(`确定拉取「${c.image}」最新镜像并平滑重建容器「${c.name}」吗？（重建失败会自动回滚原容器）`)) return
  cancelUpgradeContainer()
  Object.assign(upgradeModal, {
    open: true, active: true, id: c.id, name: c.name, image: c.image, usedProxy: '',
    message: '正在连接镜像仓库拉取最新版本…', percent: 0, downloadedBytes: 0, totalBytes: 0, layers: [], error: ''
  })
  upgradeAbortController = new AbortController()
  try {
    await adminApi.dockerUpgradeContainerStream(c.id, {
      signal: upgradeAbortController.signal,
      onEvent(eventName, payload) {
        if (!payload) return
        if (eventName === 'progress' || eventName === 'done') {
          if (payload.used_proxy) upgradeModal.usedProxy = payload.used_proxy
          if (payload.message) upgradeModal.message = payload.message
          if (typeof payload.percent === 'number') {
            upgradeModal.percent = Math.max(0, Math.min(100, Math.round(payload.percent)))
          }
          if (typeof payload.downloaded_bytes === 'number') upgradeModal.downloadedBytes = payload.downloaded_bytes
          if (typeof payload.total_bytes === 'number') upgradeModal.totalBytes = payload.total_bytes
          if (Array.isArray(payload.layers)) upgradeModal.layers = payload.layers
        }
      }
    })
    upgradeModal.active = false
    upgradeModal.percent = 100
    upgradeModal.message = `容器 ${c.name} 已更新并重建完成`
    toast.success(`容器 ${c.name} 镜像已更新并平滑重建`)
    await refreshAll()
  } catch (err) {
    upgradeModal.active = false
    if (err.name === 'AbortError') {
      upgradeModal.open = false
      toast.info('已取消容器镜像更新')
    } else {
      upgradeModal.error = err.message || '容器更新失败'
      toast.error(upgradeModal.error)
    }
  } finally {
    upgradeAbortController = null
  }
}

// ==================== Container Web Terminal (Exec Shell) ====================
const execModal = reactive({
  open: false, connecting: false, connected: false,
  id: '', name: '', sessionId: '', shell: '/bin/sh',
  output: '', cmd: '', history: [], historyIdx: -1
})
const execOutputEl = ref(null)
const execInputEl = ref(null)
let execAbortController = null

function stripAnsi(str) {
  return String(str || '')
    .replace(/\x1b\[[0-9;?]*[a-zA-Z]/g, '')
    .replace(/\x1b\][^\x07]*(\x07|\x1b\\)/g, '')
    .replace(/\r\n/g, '\n')
    .replace(/\r/g, '\n')
}

async function openExecTerminal(c) {
  await cleanupExecSession()
  Object.assign(execModal, {
    open: true, connecting: false, connected: false,
    id: c.id, name: c.name, sessionId: '', shell: '/bin/sh',
    output: '', cmd: '', history: [], historyIdx: -1
  })
  await reconnectExecTerminal()
}

async function reconnectExecTerminal() {
  if (!execModal.id) return
  await cleanupExecSession()
  execModal.connecting = true
  execModal.connected = false
  execModal.output += (execModal.output ? '\n' : '') + `[正在连接 ${execModal.name} (${execModal.shell})…]\n`
  try {
    const started = await adminApi.dockerExecStart(execModal.id, { shell: execModal.shell, cols: 110, rows: 30 })
    execModal.sessionId = started.session_id
    execModal.connected = true
    execModal.connecting = false
    execAbortController = new AbortController()
    nextTick(() => execInputEl.value?.focus())

    adminApi.dockerExecStream(started.session_id, {
      signal: execAbortController.signal,
      onEvent(eventName, payload) {
        if (eventName === 'output' && payload?.data) {
          execModal.output += stripAnsi(payload.data)
          if (execModal.output.length > 60000) {
            execModal.output = execModal.output.slice(-50000)
          }
          nextTick(() => {
            if (execOutputEl.value) execOutputEl.value.scrollTop = execOutputEl.value.scrollHeight
          })
        } else if (eventName === 'done') {
          execModal.connected = false
          execModal.output += '\n[终端会话已结束]\n'
        }
      }
    }).catch(err => {
      if (err.name !== 'AbortError') {
        execModal.connected = false
        execModal.output += `\n[连接断开: ${err.message}]\n`
      }
    })
  } catch (err) {
    execModal.connecting = false
    execModal.connected = false
    execModal.output += `[连接失败: ${err.message}]\n`
    toast.error(err.message)
  }
}

async function sendExecCommand() {
  if (!execModal.connected || !execModal.sessionId) return
  const line = execModal.cmd
  execModal.cmd = ''
  if (line.trim()) {
    execModal.history.push(line)
    if (execModal.history.length > 50) execModal.history.shift()
    execModal.historyIdx = execModal.history.length
  }
  try {
    await adminApi.dockerExecInput(execModal.sessionId, line + '\n')
  } catch (err) {
    toast.error(err.message)
  }
}

async function sendExecControl(seq) {
  if (!execModal.connected || !execModal.sessionId) return
  try {
    await adminApi.dockerExecInput(execModal.sessionId, seq)
  } catch (err) {
    toast.error(err.message)
  }
}

function browseExecHistory(delta) {
  if (!execModal.history.length) return
  const next = execModal.historyIdx + delta
  if (next < 0) execModal.historyIdx = 0
  else if (next >= execModal.history.length) {
    execModal.historyIdx = execModal.history.length
    execModal.cmd = ''
    return
  } else {
    execModal.historyIdx = next
  }
  execModal.cmd = execModal.history[execModal.historyIdx] || ''
}

async function cleanupExecSession() {
  if (execAbortController) {
    execAbortController.abort()
    execAbortController = null
  }
  if (execModal.sessionId) {
    const sid = execModal.sessionId
    execModal.sessionId = ''
    execModal.connected = false
    await adminApi.dockerExecClose(sid).catch(() => {})
  }
}

async function closeExecModal() {
  execModal.open = false
  await cleanupExecSession()
}

// ==================== Compose Create & Edit ====================
const composeModal = reactive({ open: false, busy: false, project: '', root: '/opt/stacks', yaml: '', env: 'TZ=Asia/Shanghai' })

function openNewCompose() {
  composeModal.open = true
  composeModal.busy = false
  composeModal.root = status.value?.compose_roots?.[0] || '/opt/stacks'
  if (!composeModal.yaml) applyComposeTemplate('nginx')
}

function applyComposeTemplate(kind) {
  const templates = {
    nginx: {
      project: 'nginx-web',
      yaml: `name: nginx-web\nservices:\n  web:\n    image: nginx:alpine\n    restart: unless-stopped\n    ports:\n      - "8088:80"\n    volumes:\n      - ./html:/usr/share/nginx/html:ro\n`
    },
    redis: {
      project: 'redis-cache',
      yaml: `name: redis-cache\nservices:\n  redis:\n    image: redis:7-alpine\n    restart: unless-stopped\n    ports:\n      - "6379:6379"\n`
    },
    memos: {
      project: 'memos-notes',
      yaml: `name: memos-notes\nservices:\n  memos:\n    image: neosmemo/memos:stable\n    restart: unless-stopped\n    ports:\n      - "5230:5230"\n    volumes:\n      - ./data:/var/opt/memos\n`
    }
  }
  const tpl = templates[kind]
  if (!tpl) return
  composeModal.project = tpl.project
  composeModal.yaml = tpl.yaml
}

async function submitNewCompose(deploy) {
  composeModal.busy = true
  try {
    const res = await adminApi.dockerSaveCompose({
      project: composeModal.project,
      root: composeModal.root,
      yaml: composeModal.yaml,
      env: composeModal.env,
      deploy
    })
    composeModal.open = false
    toast.success(res.message || 'Compose 编排已保存')
    if (activeTab.value !== 'compose') router.push('/docker/compose')
    else await loadComposeStacks()
  } catch (err) {
    toast.error(err.message)
  } finally {
    composeModal.busy = false
  }
}

async function validateEditorYAML() {
  try {
    const res = await adminApi.dockerValidateCompose(editorFile.yaml)
    toast.success(`YAML 语法校验通过（包含 ${(res.services || []).length} 个服务）`)
  } catch (err) {
    toast.error(err.message)
  }
}

async function saveEditorStack(deploy) {
  composeBusy.value = true
  try {
    const res = await adminApi.dockerSaveCompose({
      project: editorFile.project,
      path: editorFile.path,
      yaml: editorFile.yaml,
      env: editorFile.env,
      deploy
    })
    toast.success(res.message || '配置已保存')
    await loadComposeStacks()
  } catch (err) {
    toast.error(err.message)
  } finally {
    composeBusy.value = false
  }
}

async function runComposeAction(action) {
  if (!selectedStack.value) return
  if (action === 'pull_up' && !window.confirm(`确定拉取编排「${selectedStack.value.project}」最新镜像并重建服务吗？`)) return
  composeBusy.value = true
  try {
    const res = await adminApi.dockerComposeAction({
      project: selectedStack.value.project,
      path: editorFile.path || selectedStack.value.file_path || '',
      action,
      tail: 150
    })
    composeOutput.value = res.output || res.message || ''
    if (action !== 'logs') {
      toast.success(res.message || '编排操作已完成')
      await loadComposeStacks()
    }
  } catch (err) {
    composeOutput.value = err.message || '执行失败'
    toast.error(err.message)
  } finally {
    composeBusy.value = false
  }
}

// ==================== Logs Modal ====================
const logsModal = reactive({ open: false, id: '', name: '', tail: 200, content: '' })

async function openLogs(c) {
  logsModal.open = true
  logsModal.id = c.id
  logsModal.name = c.name
  logsModal.content = '正在读取日志…'
  await fetchLogs()
}

async function fetchLogs() {
  try {
    const res = await adminApi.dockerContainerLogs(logsModal.id, logsModal.tail)
    logsModal.content = res.logs || ''
  } catch (err) {
    logsModal.content = `读取日志失败：${err.message}`
  }
}

// ==================== Quick Reverse Proxy Modal ====================
const proxyModal = reactive({
  open: false, busy: false, name: '', host: '', upstream: '', groupId: '', groups: [], rawConfig: null
})

async function openQuickProxy(c) {
  try {
    const cfg = await adminApi.config()
    const groups = cfg.proxy_groups || []
    if (!groups.length) return toast.warn('请先在「网关接入」创建至少一个反代组')
    const port = firstPublicPort(c)
    const firstGroup = groups[0]
    const cleanName = c.name.replace(/[^a-zA-Z0-9-]/g, '').toLowerCase() || 'app'
    proxyModal.rawConfig = cfg
    proxyModal.groups = groups
    proxyModal.groupId = firstGroup.id
    proxyModal.name = c.name
    proxyModal.host = firstGroup.domain_suffix ? `${cleanName}.${firstGroup.domain_suffix}` : `${cleanName}.example.com`
    proxyModal.upstream = `http://127.0.0.1:${port}`
    proxyModal.open = true
  } catch (err) {
    toast.error(err.message)
  }
}

async function submitQuickProxy() {
  proxyModal.busy = true
  try {
    const cfg = JSON.parse(JSON.stringify(proxyModal.rawConfig))
    const grp = (cfg.proxy_groups || []).find(g => g.id === proxyModal.groupId)
    cfg.routes = cfg.routes || []
    cfg.routes.push({
      group_id: proxyModal.groupId,
      name: proxyModal.name,
      host: proxyModal.host,
      upstream: proxyModal.upstream,
      enabled: true,
      tls: Boolean(grp?.https_port),
      firewall_id: '',
      auth: { enabled: false, username: '' }
    })
    await adminApi.saveConfig(cfg)
    proxyModal.open = false
    toast.success(`已为 ${proxyModal.name} 创建反向代理：${proxyModal.host}`)
  } catch (err) {
    toast.error(err.message)
  } finally {
    proxyModal.busy = false
  }
}

// ==================== Images / Networks / Volumes Actions ====================
function clearPullState() {
  pullState.active = false
  pullState.image = ''
  pullState.usedProxy = ''
  pullState.phase = ''
  pullState.message = ''
  pullState.percent = 0
  pullState.downloadedBytes = 0
  pullState.totalBytes = 0
  pullState.layersDone = 0
  pullState.layersTotal = 0
  pullState.layers = []
  pullState.error = ''
}

function cancelPullImage() {
  if (pullAbortController) {
    pullAbortController.abort()
    pullAbortController = null
  }
}

async function pullImage(name) {
  const target = (name || '').trim()
  if (!target || pullState.active) return
  cancelPullImage()
  clearPullState()
  pullState.active = true
  pullState.image = target
  pullState.phase = 'resolving'
  pullState.message = '正在连接镜像仓库并解析清单…'
  pullAbortController = new AbortController()
  try {
    await adminApi.dockerPullImageStream(target, {
      signal: pullAbortController.signal,
      onEvent(eventName, payload) {
        if (!payload) return
        if (eventName === 'progress' || eventName === 'done') {
          if (payload.image) pullState.image = payload.image
          pullState.usedProxy = payload.used_proxy || pullState.usedProxy
          if (payload.phase) pullState.phase = payload.phase
          if (payload.message) pullState.message = payload.message
          if (typeof payload.percent === 'number') {
            pullState.percent = Math.max(0, Math.min(100, Math.round(payload.percent)))
          }
          if (typeof payload.downloaded_bytes === 'number') pullState.downloadedBytes = payload.downloaded_bytes
          if (typeof payload.total_bytes === 'number') pullState.totalBytes = payload.total_bytes
          if (typeof payload.layers_done === 'number') pullState.layersDone = payload.layers_done
          if (typeof payload.layers_total === 'number') pullState.layersTotal = payload.layers_total
          if (Array.isArray(payload.layers)) pullState.layers = payload.layers
        }
      }
    })
    toast.success(`镜像 ${pullState.image || target} 拉取完成`)
    pullImageName.value = ''
    clearPullState()
    await loadResources()
  } catch (err) {
    if (err.name === 'AbortError') {
      toast.info('已取消镜像拉取')
      clearPullState()
    } else {
      pullState.active = false
      pullState.error = err.message || '镜像拉取失败'
      toast.error(pullState.error)
    }
  } finally {
    pullAbortController = null
  }
}

async function pruneImages() {
  resBusy.value = true
  try {
    const res = await adminApi.dockerPruneImages()
    toast.success(`已清理 ${res.deleted || 0} 个悬空镜像，释放 ${formatBytes(res.reclaimed || 0)}`)
    await loadResources()
  } catch (err) {
    toast.error(err.message)
  } finally {
    resBusy.value = false
  }
}

async function removeImage(img) {
  if (!window.confirm(`确定删除镜像 ${img.repo_tags[0]} 吗？`)) return
  resBusy.value = true
  try {
    await adminApi.dockerRemoveImage(img.id)
    toast.success('镜像已删除')
    await loadResources()
  } catch (err) {
    toast.error(err.message)
  } finally {
    resBusy.value = false
  }
}

async function createNetwork() {
  resBusy.value = true
  try {
    await adminApi.dockerCreateNetwork(newNetworkName.value, 'bridge')
    toast.success(`网络 ${newNetworkName.value} 创建成功`)
    newNetworkName.value = ''
    await loadResources()
  } catch (err) {
    toast.error(err.message)
  } finally {
    resBusy.value = false
  }
}

async function removeNetwork(net) {
  if (!window.confirm(`确定删除网络 ${net.name} 吗？`)) return
  resBusy.value = true
  try {
    await adminApi.dockerRemoveNetwork(net.id)
    toast.success('网络已删除')
    await loadResources()
  } catch (err) {
    toast.error(err.message)
  } finally {
    resBusy.value = false
  }
}

async function removeVolume(vol) {
  if (!window.confirm(`确定删除数据卷 ${vol.name} 吗？此操作不可恢复。`)) return
  resBusy.value = true
  try {
    await adminApi.dockerRemoveVolume(vol.name)
    toast.success('数据卷已删除')
    await loadResources()
  } catch (err) {
    toast.error(err.message)
  } finally {
    resBusy.value = false
  }
}

// ==================== Connection Settings & Linux Host Install ====================
async function testDockerConfig() {
  cfgBusy.value = true
  try {
    const res = await adminApi.testDockerConnection(cfgDraft.endpoint)
    if (res.connected) toast.success(`连接成功：Docker v${res.engine_version} (API ${res.api_version})`)
    else toast.error(res.error || '无法连接 Docker 引擎')
  } catch (err) {
    toast.error(err.message)
  } finally {
    cfgBusy.value = false
  }
}

async function saveDockerConfig() {
  cfgBusy.value = true
  try {
    await adminApi.saveDockerConfig({
      endpoint: cfgDraft.endpoint,
      compose_roots: splitLines(cfgDraft.rootsText),
      read_only: cfgDraft.read_only,
      pull_proxy: cfgDraft.pull_proxy,
      http_proxy: proxyDraft.proxyUrl,
      https_proxy: proxyDraft.proxyUrl,
      no_proxy: proxyDraft.noProxy
    })
    toast.success('Docker 接入配置已保存')
    await refreshAll()
  } catch (err) {
    toast.error(err.message)
  } finally {
    cfgBusy.value = false
  }
}

async function testNetworkProxy() {
  if (!proxyDraft.proxyUrl) return
  proxyTesting.value = true
  proxyTestResult.value = null
  try {
    const res = await adminApi.dockerTestProxy(proxyDraft.proxyUrl)
    proxyTestResult.value = res
    if (res.ok) toast.success(res.message)
    else toast.error(res.message)
  } catch (err) {
    proxyTestResult.value = { ok: false, message: err.message }
    toast.error(err.message)
  } finally {
    proxyTesting.value = false
  }
}

async function applyDaemonProxy() {
  proxyApplying.value = true
  try {
    const res = await adminApi.dockerApplyProxy({
      http_proxy: proxyDraft.proxyUrl,
      https_proxy: proxyDraft.proxyUrl,
      no_proxy: proxyDraft.noProxy
    })
    if (res.status) status.value = res.status
    if (res.applied) {
      proxyManualCmd.value = ''
      toast.success(res.message || 'Docker 守护进程代理已生效')
    } else {
      proxyManualCmd.value = res.manual_cmd || ''
      toast.info(res.message || '配置已保存，请复制下方命令在宿主机执行')
    }
  } catch (err) {
    toast.error(err.message)
  } finally {
    proxyApplying.value = false
  }
}

async function copyProxyManualCmd() {
  if (!proxyManualCmd.value) return
  await copyText(proxyManualCmd.value)
  toast.success('已复制宿主机 Docker 代理配置命令')
}

async function startHostInstall() {
  try {
    installStatus.value = await adminApi.dockerHostInstall({ ...installForm })
    startInstallPolling()
  } catch (err) {
    toast.error(err.message)
  }
}

function startInstallPolling() {
  stopInstallPolling()
  installPollTimer = setInterval(pollInstallStatusOnce, 1800)
}

function stopInstallPolling() {
  if (installPollTimer) {
    clearInterval(installPollTimer)
    installPollTimer = null
  }
}

async function pollInstallStatusOnce() {
  try {
    const st = await adminApi.dockerHostInstallStatus()
    installStatus.value = st
    if (installLogEl.value) installLogEl.value.scrollTop = installLogEl.value.scrollHeight
    if (!st.running) {
      stopInstallPolling()
      if (st.done && st.success) {
        toast.success('Docker 安装完成，正在刷新容器列表…')
        await refreshAll()
      }
    }
  } catch { /* ignore transient poll errors */ }
}

async function copyManualInstall() {
  const cmd = status.value?.host?.manual_install_cmd || 'curl -fsSL https://get.docker.com | sh && sudo systemctl enable --now docker'
  await copyText(cmd)
  toast.success('已复制手动安装命令')
}

async function copyMountSnippet() {
  await copyText(dockerMountSnippet)
  toast.success('已复制 compose.yaml 挂载片段')
}

onMounted(() => { refreshAll() })
onBeforeUnmount(() => { stopInstallPolling(); cancelPullImage(); cancelUpgradeContainer(); cleanupExecSession() })
</script>

<style scoped>
.docker-page { display: flex; flex-direction: column; gap: 18px; min-width: 0; }
.docker-page > .hub-tabs { align-self: flex-start; }
.hub-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 14px; flex-wrap: wrap; }
.head-right { display: flex; align-items: center; gap: 8px; }
.engine-pill {
  display: inline-flex; align-items: center; gap: 8px; padding: 6px 12px;
  border-radius: var(--radius-pill); border: 1px solid var(--line);
  background: var(--card-bg); font-size: 12px; font-weight: 500; color: var(--ink-secondary);
}
.engine-pill .status-dot { width: 8px; height: 8px; border-radius: 50%; }
.engine-pill.ok .status-dot { background: var(--ok); }
.engine-pill.warn .status-dot { background: var(--warn); }

.tab-body { display: flex; flex-direction: column; gap: 16px; min-width: 0; }
.summary-strip { padding: 16px 18px; }
.summary-strip :deep(.card-inner) {
  display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px;
}
.summary-item { display: flex; align-items: center; gap: 12px; min-width: 0; }
.summary-icon {
  width: 38px; height: 38px; border-radius: 50%; display: flex; align-items: center; justify-content: center; flex-shrink: 0;
}
.summary-icon.ok { background: rgba(16, 185, 129, 0.12); color: var(--ok); }
.summary-icon.brand { background: rgba(99, 102, 241, 0.12); color: var(--brand); }
.summary-icon.cyan { background: rgba(6, 182, 212, 0.12); color: var(--brand-cyan); }
.summary-icon.purple { background: rgba(139, 92, 246, 0.12); color: #8b5cf6; }
.summary-label { font-size: 12px; color: var(--muted); }
.summary-val { font-size: 17px; font-weight: 700; color: var(--ink); }
.summary-sub { font-size: 12px; font-weight: 400; color: var(--muted); margin-left: 3px; }
.text-ok { color: var(--ok); }
.text-brand { color: var(--brand) !important; }
.text-bad { color: var(--bad) !important; }

.filter-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.filter-pills { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pill-btn {
  display: inline-flex; align-items: center; gap: 6px; padding: 6px 12px; border-radius: var(--radius-pill);
  border: 1px solid var(--line); background: var(--card-bg); color: var(--muted); font-size: 12.5px; font-weight: 500;
}
.pill-btn.active { border-color: var(--brand); background: rgba(99, 102, 241, 0.10); color: var(--brand); font-weight: 600; }
.pill-count { font-size: 11px; font-family: var(--mono); opacity: 0.85; }
.filter-tools { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.search-box {
  display: flex; align-items: center; gap: 7px; padding: 0 11px; height: 34px; width: 240px;
  border-radius: var(--radius-sm); border: 1px solid var(--line); background: var(--input-bg); color: var(--muted);
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
}
.search-box:focus-within { border-color: var(--brand); box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.12); }
.search-box input {
  flex: 1; min-width: 0; width: 100%; height: 100%; min-height: 0; padding: 0; margin: 0;
  border: 0 !important; border-radius: 0; box-shadow: none !important;
  background: transparent !important; font-size: 12.5px; color: var(--ink);
}

.containers-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 360px), 1fr)); gap: 16px; align-items: stretch; }
.container-card { padding: 18px; min-width: 0; }
.container-card :deep(.card-inner) { display: flex; flex-direction: column; gap: 12px; height: 100%; }
.container-card.inactive { opacity: 0.72; }
.card-head { display: flex; align-items: center; gap: 12px; }
.app-icon-wrap {
  width: 36px; height: 36px; border-radius: var(--radius-sm); display: flex; align-items: center; justify-content: center;
  font-size: 12px; font-weight: 700; color: #fff; flex-shrink: 0;
}
.app-icon-wrap.running { background: var(--brand-gradient); }
.app-icon-wrap.stopped { background: #64748b; }
.service-heading { min-width: 0; flex: 1; display: grid; gap: 2px; }
.service-name { font-size: 14px; font-weight: 600; color: var(--ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.service-group { font-size: 12px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.endpoint-info {
  background: var(--strip-bg); border: 1px solid var(--line); border-radius: var(--radius-sm);
  padding: 9px 11px; display: flex; flex-direction: column; gap: 5px;
}
.info-row { display: flex; align-items: center; gap: 7px; font-size: 12px; color: var(--ink); min-width: 0; }
.info-row > svg { flex-shrink: 0; color: var(--muted); }
.info-text { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.target-row { color: var(--muted); }
.service-facts { display: grid; gap: 6px; font-size: 12px; }
.service-fact { display: flex; align-items: center; justify-content: space-between; gap: 8px; color: var(--muted); }
.fact-val { color: var(--ink); }
.card-actions {
  margin-top: auto; display: flex; align-items: center; justify-content: flex-end; gap: 6px;
  border-top: 1px solid var(--line); padding-top: 9px;
}
.action-btn-group { width: 100%; display: flex; align-items: center; flex-wrap: wrap; justify-content: flex-end; gap: 2px 4px; }
.card-actions .btn-sm { padding: 4px 7px; }

/* Install panel */
.install-panel, .disconnected-panel { padding: 22px; }
.install-panel :deep(.card-inner), .disconnected-panel :deep(.card-inner) { display: flex; flex-direction: column; gap: 18px; }
.install-head, .disconnected-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 14px; flex-wrap: wrap; }
.install-title-row { display: flex; align-items: flex-start; gap: 14px; max-width: 720px; }
.install-icon {
  width: 42px; height: 42px; border-radius: 12px; background: var(--brand-gradient); color: #fff;
  display: flex; align-items: center; justify-content: center; flex-shrink: 0;
}
.install-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
.install-options { display: flex; flex-direction: column; gap: 14px; }
.toggle-list { display: flex; flex-direction: column; gap: 8px; }
.toggle-item {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  padding: 10px 12px; border-radius: var(--radius-sm); border: 1px solid var(--line); background: var(--strip-bg);
}
.toggle-title { font-size: 12.5px; font-weight: 600; color: var(--ink); }
.toggle-desc { font-size: 11.5px; color: var(--muted); margin-top: 2px; }
.install-actions, .action-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.install-terminal-col { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.install-steps { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.install-step {
  text-align: center; padding: 7px 6px; border-radius: var(--radius-sm); border: 1px solid var(--line);
  background: var(--strip-bg); font-size: 12px; color: var(--muted);
}
.install-step.active { border-color: var(--brand); color: var(--brand); font-weight: 600; }
.install-step.done { border-color: rgba(16, 185, 129, 0.4); background: rgba(16, 185, 129, 0.10); color: var(--ok); font-weight: 600; }
.terminal-box {
  margin: 0; flex: 1; min-height: 210px; max-height: 320px; overflow: auto; padding: 12px 14px;
  border-radius: var(--radius-md); background: #0f172a; color: #cbd5e1;
  font-family: var(--mono); font-size: 12px; line-height: 1.6; white-space: pre-wrap; word-break: break-word;
}

/* Compose */
.section-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.compose-layout { display: grid; grid-template-columns: 320px minmax(0, 1fr); gap: 16px; align-items: stretch; }
.compose-list { display: flex; flex-direction: column; gap: 10px; }
.stack-item {
  width: 100%; text-align: left; padding: 14px; border-radius: var(--radius-card);
  border: 1px solid var(--card-border); background: var(--card-bg); display: flex; flex-direction: column; gap: 6px;
}
.stack-item.active { border-color: var(--brand); box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.10); }
.stack-item-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13.5px; color: var(--ink); }
.stack-path { font-size: 11.5px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.stack-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12px; color: var(--ink-secondary); }
.tag-readonly { font-size: 11px; color: var(--warn); }
.stack-empty {
  flex: 1; min-height: 160px; display: flex; align-items: center; justify-content: center;
  padding: 20px; text-align: center; font-size: 12.5px; color: var(--muted);
  border: 1px dashed var(--line); border-radius: var(--radius-md); background: var(--card-bg);
}
.compose-editor-card { padding: 18px; min-width: 0; }
.compose-editor-card :deep(.card-inner) { display: flex; flex-direction: column; gap: 14px; height: 100%; }
.editor-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; border-bottom: 1px solid var(--line); padding-bottom: 12px; }
.editor-title h2 { margin: 0; font-size: 15px; }
.editor-tabs { display: flex; gap: 6px; }
.code-editor {
  width: 100%; padding: 12px; border-radius: var(--radius-sm); border: 1px solid var(--line);
  background: var(--strip-bg); color: var(--ink); font-size: 12.5px; line-height: 1.6; resize: vertical;
}
.editor-foot { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; }

/* Resources & Settings */
.resources-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; align-items: stretch; }
.settings-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; align-items: stretch; }
.settings-card-wide { grid-column: 1 / -1; }
.res-card, .settings-card { padding: 18px; min-width: 0; }
.res-card :deep(.card-inner), .settings-card :deep(.card-inner) { display: flex; flex-direction: column; gap: 12px; height: 100%; }
.res-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 30px; }
.res-head h2 { margin: 0; font-size: 14.5px; display: inline-flex; align-items: baseline; gap: 6px; }
.pull-row { display: flex; align-items: stretch; gap: 8px; }
.pull-row .form-input { flex: 1; min-width: 0; height: 36px; padding: 6px 10px; }
.pull-row .btn { flex-shrink: 0; height: 36px; padding: 0 14px; }
.pull-proxy-bar {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap;
  margin-top: -4px; padding: 0 2px;
}
.proxy-tag { color: var(--brand); font-weight: 600; }
.link-btn {
  border: 0; background: transparent; padding: 0; color: var(--brand);
  font-size: 11.5px; font-weight: 600; cursor: pointer;
}
.link-btn:hover { text-decoration: underline; }
.pull-progress-box {
  display: flex; flex-direction: column; gap: 8px;
  padding: 11px 12px; border-radius: var(--radius-sm);
  border: 1px solid rgba(59, 130, 246, 0.3); background: rgba(59, 130, 246, 0.06);
}
.pull-progress-box.is-error {
  border-color: rgba(239, 68, 68, 0.35); background: rgba(239, 68, 68, 0.06);
}
.pull-progress-head {
  display: flex; align-items: center; justify-content: space-between; gap: 8px;
}
.pull-progress-title {
  display: flex; align-items: center; gap: 6px; min-width: 0; flex: 1; flex-wrap: wrap;
}
.pull-image-name {
  font-size: 12px; font-weight: 600; color: var(--ink);
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 100%;
}
.pull-progress-right { display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0; }
.pull-pct { font-size: 13px; font-weight: 700; color: var(--brand); }
.pull-bar-track {
  position: relative; width: 100%; height: 6px; border-radius: 999px;
  background: var(--line); overflow: hidden;
}
.pull-bar-fill {
  height: 100%; border-radius: 999px; background: var(--brand);
  transition: width 0.22s ease;
}
.pull-bar-fill.is-indeterminate {
  width: 35% !important;
  animation: pull-indeterminate 1.2s ease-in-out infinite;
}
@keyframes pull-indeterminate {
  0% { transform: translateX(-100%); }
  100% { transform: translateX(300%); }
}
.pull-progress-meta {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap;
}
.pull-layers {
  display: flex; flex-direction: column; gap: 5px; max-height: 136px; overflow-y: auto;
  padding-top: 6px; border-top: 1px dashed var(--line);
}
.pull-layer-row {
  display: grid; grid-template-columns: 76px 52px minmax(0, 1fr) 36px;
  align-items: center; gap: 6px; font-size: 11px; color: var(--muted);
}
.layer-id { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.layer-status { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--ink-secondary); }
.layer-bar-track { height: 4px; border-radius: 999px; background: var(--line); overflow: hidden; }
.layer-bar-fill { height: 100%; border-radius: 999px; background: var(--brand); transition: width 0.2s ease; }
.layer-pct { text-align: right; color: var(--ink-secondary); }
.proxy-presets { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.preset-chip {
  padding: 3px 8px; border-radius: 999px; border: 1px solid var(--line);
  background: var(--strip-bg); color: var(--ink-secondary); font-size: 11px; cursor: pointer;
  transition: border-color 0.15s, color 0.15s, background 0.15s;
}
.preset-chip:hover { border-color: var(--brand); color: var(--brand); }
.preset-chip.active { border-color: var(--brand); background: rgba(59, 130, 246, 0.12); color: var(--brand); }
.proxy-active-banner {
  padding: 8px 11px; border-radius: var(--radius-sm); font-size: 12px;
  border: 1px solid rgba(16, 185, 129, 0.3); background: rgba(16, 185, 129, 0.08); color: var(--ok);
}
.proxy-test-box {
  padding: 8px 11px; border-radius: var(--radius-sm); font-size: 12px; line-height: 1.5;
}
.proxy-test-box.is-ok {
  border: 1px solid rgba(16, 185, 129, 0.3); background: rgba(16, 185, 129, 0.08); color: var(--ok);
}
.proxy-test-box.is-bad {
  border: 1px solid rgba(239, 68, 68, 0.35); background: rgba(239, 68, 68, 0.08); color: var(--bad);
}
.res-list { flex: 1; display: flex; flex-direction: column; gap: 8px; max-height: 460px; overflow-y: auto; }
.res-empty {
  flex: 1; min-height: 120px; display: flex; align-items: center; justify-content: center;
  padding: 18px 12px; text-align: center; font-size: 12px; color: var(--muted);
  border: 1px dashed var(--line); border-radius: var(--radius-sm); background: var(--strip-bg);
}
.res-row {
  display: flex; align-items: center; justify-content: space-between; gap: 10px;
  padding: 10px 12px; border-radius: var(--radius-sm); border: 1px solid var(--line); background: var(--strip-bg);
}
.res-info { min-width: 0; flex: 1; }
.res-name { font-size: 12.5px; font-weight: 600; color: var(--ink); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.settings-form { flex: 1; display: flex; flex-direction: column; gap: 14px; }
.settings-form > .action-row { margin-top: auto; padding-top: 6px; }
.field-label { display: flex; flex-direction: column; gap: 6px; font-size: 12.5px; font-weight: 600; color: var(--ink); min-width: 0; }
.code-preview {
  margin: 0; padding: 12px 14px; border-radius: var(--radius-sm); border: 1px solid var(--line);
  background: var(--strip-bg); font-family: var(--mono); font-size: 12px; line-height: 1.6; overflow-x: auto;
}
.mount-snippet-box { display: flex; flex-direction: column; gap: 8px; }
.snippet-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 12.5px; }
.tip-box {
  padding: 11px 13px; border-radius: var(--radius-sm); border: 1px solid rgba(245, 158, 11, 0.3);
  background: rgba(245, 158, 11, 0.08); font-size: 12px; line-height: 1.55; color: var(--ink-secondary);
}
.warn-note {
  margin: 0; padding: 10px 12px; border-radius: var(--radius-sm);
  background: rgba(245, 158, 11, 0.10); border: 1px solid rgba(245, 158, 11, 0.3); color: var(--warn); font-size: 12px;
}
.missing-image-bar {
  display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;
}
.label-inline {
  display: flex; align-items: center; justify-content: space-between; gap: 8px;
}
.struct-section {
  display: flex; flex-direction: column; gap: 8px;
  padding: 12px; border-radius: var(--radius-sm);
  border: 1px solid var(--line); background: var(--strip-bg);
}
.struct-head {
  display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap;
}
.struct-title { font-size: 12.5px; font-weight: 600; color: var(--ink); }
.struct-cols {
  display: grid; gap: 8px; padding: 0 2px; font-size: 11px; color: var(--muted);
}
.struct-list { display: flex; flex-direction: column; gap: 8px; }
.struct-list.is-muted { opacity: 0.55; }
.struct-row { display: grid; align-items: center; gap: 8px; }
.struct-cols-port { grid-template-columns: minmax(0, 1fr) 16px minmax(0, 1fr) 76px 30px; }
.struct-cols-bind { grid-template-columns: minmax(0, 1.2fr) 16px minmax(0, 1fr) 108px 30px; }
.struct-cols-env { grid-template-columns: minmax(0, 0.9fr) 16px minmax(0, 1.3fr) 30px; }
.compose-lifecycle-bar {
  display: flex; align-items: center; gap: 6px; flex-wrap: wrap;
}
.compose-output-box {
  display: flex; flex-direction: column; gap: 6px;
  padding-top: 8px; border-top: 1px dashed var(--line);
}
.compose-log-pre {
  margin: 0; max-height: 240px; overflow: auto;
  padding: 10px 12px; border-radius: var(--radius-sm);
  border: 1px solid var(--line); background: var(--strip-bg);
  font-size: 11.5px; line-height: 1.55; white-space: pre-wrap; word-break: break-all;
}
.exec-terminal-pre {
  min-height: 320px; max-height: 55dvh; overflow-y: auto;
  white-space: pre-wrap; word-break: break-all;
}
.exec-input-bar {
  display: flex; align-items: center; gap: 8px;
}
.exec-prompt { font-weight: 700; color: var(--brand); }
.exec-cmd-input { flex: 1; min-width: 0; height: 34px; }
.struct-arrow { text-align: center; font-size: 12px; color: var(--muted); }
.struct-del { padding: 0; width: 30px; height: 30px; justify-content: center; }
.struct-empty {
  padding: 10px 12px; text-align: center; font-size: 11.5px; color: var(--muted);
  border: 1px dashed var(--line); border-radius: var(--radius-sm);
}
.muted-text { margin: 4px 0 0; font-size: 12.5px; color: var(--muted); line-height: 1.55; }
.muted-small { font-size: 11.5px; color: var(--muted); font-weight: 400; }
.empty-card { padding: 48px 20px; text-align: center; color: var(--muted); }
.empty-card :deep(.card-inner) { display: flex; flex-direction: column; align-items: center; gap: 10px; }
.muted-icon { opacity: 0.55; }

/* Modals */
.modal-backdrop {
  position: fixed; inset: 0; z-index: 1000; background: rgba(15, 23, 42, 0.48); backdrop-filter: blur(2px);
  display: flex; align-items: center; justify-content: center; padding: 16px;
}
.modal-box {
  width: min(660px, 100%); max-height: 88dvh; background: var(--modal-bg); border: 1px solid var(--modal-border);
  border-radius: var(--radius-card); display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 24px 60px rgba(0, 0, 0, 0.3);
}
.modal-box.modal-wide { width: min(840px, 100%); }
.modal-box.modal-sm { width: min(460px, 100%); }
.modal-head { padding: 16px 20px; border-bottom: 1px solid var(--line); display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.modal-head h2 { margin: 0; font-size: 15.5px; }
.modal-tabs { padding: 12px 20px 0; display: flex; gap: 8px; }
.modal-body { padding: 18px 20px; overflow-y: auto; display: flex; flex-direction: column; gap: 14px; }
.modal-foot { padding: 14px 20px; border-top: 1px solid var(--line); display: flex; justify-content: flex-end; gap: 8px; }
.form-grid-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px 14px; }
.form-grid-1 { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
.span-2 { grid-column: 1 / -1; }
.cmd-parse-box, .tpl-bar { display: flex; flex-direction: column; gap: 10px; }
.tpl-bar { flex-direction: row; align-items: center; flex-wrap: wrap; }
.modal-logs-pre { min-height: 340px; max-height: 62dvh; }
.form-input-sm { padding: 4px 8px; font-size: 12px; }
.spinning { animation: spin 0.9s linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }

@media (max-width: 1080px) {
  .summary-strip :deep(.card-inner) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .install-grid, .compose-layout, .resources-grid, .settings-grid { grid-template-columns: minmax(0, 1fr); }
}
@media (max-width: 640px) {
  .docker-page > .hub-tabs { align-self: stretch; }
  .summary-strip :deep(.card-inner) { grid-template-columns: minmax(0, 1fr); }
  .form-grid-2 { grid-template-columns: minmax(0, 1fr); }
  .struct-cols { display: none; }
  .struct-cols-port, .struct-cols-bind, .struct-cols-env { grid-template-columns: minmax(0, 1fr); }
  .struct-arrow { display: none; }
  .search-box { width: 100%; }
  .filter-tools { width: 100%; }
  .install-steps { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
</style>
