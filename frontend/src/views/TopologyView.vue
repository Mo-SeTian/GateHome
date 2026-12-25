<template>
  <div class="topo-page animate-fade-in">
    <!-- Top Workspace Toolbar -->
    <header class="topo-toolbar">
      <div class="topo-toolbar-left">
        <div class="topo-canvas-tabs" role="tablist" aria-label="拓扑画布列表">
          <button
            v-for="item in canvases"
            :key="item.id"
            type="button"
            role="tab"
            class="topo-canvas-tab"
            :class="{ active: item.id === activeCanvasId }"
            :aria-selected="item.id === activeCanvasId"
            @click="switchCanvas(item.id)"
          >
            <Share2 :size="13" class="topo-tab-icon" />
            <span class="topo-tab-name">{{ item.name }}</span>
            <span class="topo-tab-count mono">{{ item.nodes.length }}</span>
          </button>
          <button
            type="button"
            class="topo-add-canvas-btn"
            title="新建拓扑画布"
            aria-label="新建拓扑画布"
            @click="openNewCanvasModal"
          >
            <Plus :size="14" />
            <span>新建画布</span>
          </button>
        </div>
      </div>

      <div class="topo-toolbar-right">
        <span v-if="dirty" class="topo-dirty-pill" title="存在尚未保存的更改">
          <span class="topo-dirty-dot" />
          未保存
        </span>

        <div class="topo-history-group" role="group" aria-label="步骤回退与前进">
          <button
            type="button"
            class="topo-history-btn"
            title="回退一步 (Ctrl/Cmd+Z)"
            aria-label="回退一步"
            :disabled="!canUndo"
            @click="undo"
          >
            <Undo2 :size="14" />
            <span class="topo-history-lbl">回退</span>
          </button>
          <span class="topo-history-divider" aria-hidden="true" />
          <button
            type="button"
            class="topo-history-btn"
            title="前进一步 (Ctrl/Cmd+Shift+Z / Ctrl+Y)"
            aria-label="前进一步"
            :disabled="!canRedo"
            @click="redo"
          >
            <Redo2 :size="14" />
            <span class="topo-history-lbl">前进</span>
          </button>
        </div>

        <button
          type="button"
          class="btn btn-sm topo-ai-trigger"
          :class="{ active: aiPanelOpen }"
          :aria-pressed="aiPanelOpen"
          title="使用 AI 创建、补充或编辑网络拓扑"
          @click="toggleAIPanel"
        >
          <Wand2 :size="14" />
          <span>AI 增强</span>
        </button>

        <button
          type="button"
          class="btn btn-sm"
          :class="editMode ? 'btn-secondary' : 'btn-primary'"
          @click="toggleEditMode"
        >
          <component :is="editMode ? Eye : Pencil" :size="14" />
          <span>{{ editMode ? '切回浏览' : '编辑拓扑' }}</span>
        </button>

        <button
          v-if="editMode || dirty"
          type="button"
          class="btn btn-sm"
          :class="dirty ? 'btn-primary' : 'btn-secondary'"
          :disabled="saving || !canvases.length"
          :title="dirty ? '保存当前拓扑更改 (Ctrl/Cmd+S)' : '当前更改已保存，点击可再次保存画布与视口位置 (Ctrl/Cmd+S)'"
          @click="saveDocument"
        >
          <Save :size="14" />
          <span>{{ saving ? '保存中…' : (justSaved && !dirty ? '已保存' : '保存') }}</span>
        </button>

        <button
          type="button"
          class="btn btn-secondary btn-sm btn-icon"
          :class="{ active: inspectorOpen }"
          :title="inspectorOpen ? '收起属性面板' : '展开属性面板'"
          :aria-pressed="inspectorOpen"
          @click="toggleInspector"
        >
          <SlidersHorizontal :size="15" />
        </button>
      </div>
    </header>

    <!-- Main Studio Body -->
    <div class="topo-workspace" :class="{ 'is-editing': editMode }">
      <!-- Left Equipment Palette (Edit Mode) -->
      <aside v-if="editMode" class="topo-palette" :class="{ collapsed: paletteCollapsed }" aria-label="设备元件库">
        <div class="topo-palette-head">
          <span v-if="!paletteCollapsed">元件库</span>
          <button
            type="button"
            class="topo-icon-btn"
            :title="paletteCollapsed ? '展开元件库' : '折叠元件库'"
            @click="paletteCollapsed = !paletteCollapsed"
          >
            <component :is="paletteCollapsed ? PanelLeftOpen : PanelLeftClose" :size="15" />
          </button>
        </div>

        <div v-if="!paletteCollapsed" class="topo-palette-body">
          <p class="topo-palette-tip">拖到画布任意位置，或点击直接添加</p>

          <!-- Zone Item -->
          <div class="topo-palette-group">
            <div class="topo-palette-group-title">空间分组</div>
            <button
              type="button"
              class="topo-palette-item topo-palette-zone"
              draggable="true"
              @dragstart="onPaletteDragStart($event, { kind: 'zone' })"
              @click="addZoneAtCenter"
            >
              <SquareDashed :size="15" />
              <span>区域分组框</span>
            </button>
          </div>

          <div v-for="group in paletteGroups" :key="group.category" class="topo-palette-group">
            <div class="topo-palette-group-title">{{ group.category }}</div>
            <div class="topo-palette-grid">
              <button
                v-for="item in group.items"
                :key="item.type"
                type="button"
                class="topo-palette-item"
                draggable="true"
                :style="{ '--item-color': getColorMeta(item.defaultColor).hex }"
                @dragstart="onPaletteDragStart($event, { kind: 'node', type: item.type })"
                @click="addNodeAtCenter(item.type)"
              >
                <span class="topo-palette-icon">
                  <component :is="resolveNodeIcon(item.type)" :size="15" />
                </span>
                <span class="topo-palette-label">{{ item.label }}</span>
              </button>
            </div>
          </div>
        </div>
      </aside>

      <!-- Interactive Canvas Stage -->
      <section
        ref="stageRef"
        class="topo-stage"
        :class="{
          'is-panning': interaction?.kind === 'pan',
          'is-connecting': interaction?.kind === 'connect',
          'is-box-selecting': editMode && (boxSelectMode || interaction?.kind === 'marquee'),
          'show-grid': showGrid
        }"
        :style="stageGridStyle"
        tabindex="0"
        aria-label="网络拓扑画布"
        @pointerdown="onStagePointerDown"
        @wheel.prevent="onStageWheel"
        @dragover.prevent
        @drop.prevent="onStageDrop"
      >
        <!-- Loading State -->
        <div v-if="loading" class="topo-overlay-state">
          <Loader2 :size="24" class="spin" />
          <span>正在加载网络拓扑…</span>
        </div>

        <!-- Empty Canvas Quick-Start -->
        <div v-else-if="activeCanvas && !activeCanvas.nodes.length && !activeCanvas.zones.length" class="topo-empty-state">
          <div class="topo-empty-card">
            <div class="topo-empty-icon">
              <Share2 :size="26" />
            </div>
            <h3>{{ activeCanvas.name }}</h3>
            <p>这张拓扑画布还是空的。你可以用 AI 一键生成网络拓扑、载入家庭示范模板快速起步，或者进入编辑模式自由拖放设备。</p>
            <div class="topo-empty-actions">
              <button type="button" class="btn btn-primary" @click="openAIPanel">
                <Wand2 :size="15" />
                <span>AI 智能生成拓扑</span>
              </button>
              <button type="button" class="btn btn-secondary" @click="applyHomeTemplateToCurrent">
                <Sparkles :size="15" />
                <span>载入家庭示范模板</span>
              </button>
              <button type="button" class="btn btn-secondary" @click="enterEditAndAddFirst">
                <Pencil :size="15" />
                <span>开始自由绘制</span>
              </button>
              <button type="button" class="btn btn-ghost" @click="triggerImportFile">
                <Upload :size="15" />
                <span>导入 JSON 方案</span>
              </button>
            </div>
          </div>
        </div>

        <!-- Transformable World Layer -->
        <div v-if="activeCanvas" class="topo-world" :style="worldTransformStyle">
          <!-- 1. Zone Layer (Bottom) -->
          <div
            v-for="zone in activeCanvas.zones"
            :key="zone.id"
            class="topo-zone"
            :class="{ selected: isSelected('zone', zone.id), editable: editMode }"
            :style="zoneStyle(zone)"
            @pointerdown.stop="onZonePointerDown($event, zone)"
          >
            <div class="topo-zone-header" @dblclick.stop="startInlineRename('zone', zone.id, zone.title)">
              <input
                v-if="inlineEdit?.kind === 'zone' && inlineEdit.id === zone.id"
                ref="inlineInputRef"
                v-model="inlineEdit.value"
                type="text"
                maxlength="64"
                class="topo-inline-input"
                @pointerdown.stop
                @keydown.enter.prevent="commitInlineRename"
                @keydown.esc.prevent="cancelInlineRename"
                @blur="commitInlineRename"
              />
              <span v-else class="topo-zone-title">{{ zone.title }}</span>
            </div>
            <div
              v-if="editMode"
              class="topo-zone-resize"
              title="拖拽调整区域大小"
              @pointerdown.stop="onZoneResizePointerDown($event, zone)"
            />
          </div>

          <!-- 2. SVG Edges & Guides Layer -->
          <svg class="topo-svg-layer" aria-hidden="true">
            <!-- Alignment Guides -->
            <line
              v-if="guides.x !== null"
              :x1="guides.x"
              y1="-20000"
              :x2="guides.x"
              y2="20000"
              class="topo-guide-line"
            />
            <line
              v-if="guides.y !== null"
              x1="-20000"
              :y1="guides.y"
              x2="20000"
              :y2="guides.y"
              class="topo-guide-line"
            />

            <!-- Existing Edges -->
            <g
              v-for="item in visibleRenderedEdges"
              :key="item.edge.id"
              class="topo-edge-group"
              :class="{ 'is-traced': activeTracedEdgeId === item.edge.id }"
            >
              <path
                :d="item.d"
                class="topo-edge-hit"
                @pointerdown.stop="selectEdge(item.edge.id)"
                @pointerenter="hoveredEdgeId = item.edge.id"
                @pointerleave="hoveredEdgeId === item.edge.id && (hoveredEdgeId = null)"
              />
              <path
                :d="item.d"
                class="topo-edge-path"
                :class="{
                  selected: isSelected('edge', item.edge.id),
                  highlighted: activeTracedEdgeId === item.edge.id,
                  dimmed: Boolean(activeTracedEdgeId && activeTracedEdgeId !== item.edge.id),
                  dashed: item.edge.dashed,
                  animated: item.edge.animated
                }"
                :style="{ '--edge-color': item.colorHex }"
              />
              <template v-if="activeTracedEdgeId === item.edge.id">
                <path
                  :d="item.d"
                  class="topo-edge-tracer"
                  :style="{ '--edge-color': item.colorHex }"
                />
                <circle
                  v-if="item.start"
                  :cx="item.start.x"
                  :cy="item.start.y"
                  r="4.5"
                  class="topo-edge-endpoint"
                  :style="{ '--edge-color': item.colorHex }"
                />
                <circle
                  v-if="item.end"
                  :cx="item.end.x"
                  :cy="item.end.y"
                  r="4.5"
                  class="topo-edge-endpoint"
                  :style="{ '--edge-color': item.colorHex }"
                />
              </template>
            </g>

            <!-- Draft Edge while Connecting -->
            <path
              v-if="draftEdgePath"
              :d="draftEdgePath"
              class="topo-edge-draft"
            />
          </svg>

          <!-- 2b. Edge Labels Layer (HTML pills over SVG for crisp typography & click) -->
          <button
            v-for="item in visibleRenderedEdges.filter(e => e.edge.label)"
            :key="'lbl-' + item.edge.id"
            type="button"
            class="topo-edge-label mono"
            :class="{
              selected: isSelected('edge', item.edge.id),
              highlighted: activeTracedEdgeId === item.edge.id,
              dimmed: Boolean(activeTracedEdgeId && activeTracedEdgeId !== item.edge.id)
            }"
            :style="{
              left: item.labelX + 'px',
              top: item.labelY + 'px',
              '--edge-color': item.colorHex
            }"
            @pointerdown.stop="selectEdge(item.edge.id)"
            @pointerenter="hoveredEdgeId = item.edge.id"
            @pointerleave="hoveredEdgeId === item.edge.id && (hoveredEdgeId = null)"
          >
            {{ item.edge.label }}
          </button>

          <!-- 3. Equipment Nodes Layer -->
          <div
            v-for="node in activeCanvas.nodes"
            :key="node.id"
            class="topo-node"
            :class="[
              node.size === 'compact' ? 'is-compact' : 'is-normal',
              {
                'has-ports': Boolean(node.ports?.length),
                selected: isSelected('node', node.id),
                'path-endpoint': isNodePathEndpoint(node.id),
                editable: editMode,
                'connect-target': hoverTargetNodeId === node.id
              }
            ]"
            :style="nodeStyle(node)"
            @pointerdown.stop="onNodePointerDown($event, node)"
            @pointerenter="onNodePointerEnter(node.id)"
            @pointerleave="onNodePointerLeave(node.id)"
            @dblclick.stop="editMode && startInlineRename('node', node.id, node.name)"
          >
            <div class="topo-node-main">
              <div class="topo-node-accent" />
              <div class="topo-node-icon">
                <img v-if="node.icon" :src="routeImageUrl(node.icon)" alt="" width="24" height="24" draggable="false" />
                <component :is="resolveNodeIcon(node.type)" v-else :size="node.size === 'compact' ? 18 : 20" />
              </div>
              <div class="topo-node-content">
                <input
                  v-if="inlineEdit?.kind === 'node' && inlineEdit.id === node.id"
                  ref="inlineInputRef"
                  v-model="inlineEdit.value"
                  type="text"
                  maxlength="64"
                  class="topo-inline-input"
                  @pointerdown.stop
                  @keydown.enter.prevent="commitInlineRename"
                  @keydown.esc.prevent="cancelInlineRename"
                  @blur="commitInlineRename"
                />
                <div v-else class="topo-node-name-row">
                  <span class="topo-node-name" :title="node.name">{{ node.name }}</span>
                  <span v-if="node.type === 'vm'" class="topo-node-vm-badge">VM</span>
                </div>
                <div v-if="node.subtitle && node.size !== 'compact'" class="topo-node-sub" :title="node.subtitle">
                  {{ node.subtitle }}
                </div>
                <div v-if="node.ip || node.ports?.length" class="topo-node-ip mono" :title="node.ip">
                  {{ [node.ip, node.ports?.length ? `${node.ports.length}口` : ''].filter(Boolean).join(' · ') }}
                </div>
              </div>
            </div>

            <!-- Device Interface Port Strip -->
            <div
              v-if="node.ports?.length"
              class="topo-port-bar"
              :style="{ gridTemplateColumns: `repeat(${getNodePortLayout(node).cols}, minmax(0, 1fr))` }"
            >
              <button
                v-for="iface in node.ports"
                :key="iface.id"
                type="button"
                class="topo-port-slot"
                :class="[
                  iface.role ? `role-${iface.role}` : '',
                  {
                    linked: Boolean(getPortMapping(node.id, iface.id)),
                    highlighted: isInterfaceHighlighted(node.id, iface.id),
                    pinned: pinnedPort?.nodeId === node.id && pinnedPort?.portId === iface.id,
                    'is-browse': !editMode,
                    'drop-target': hoverTargetIface?.nodeId === node.id && hoverTargetIface?.portId === iface.id
                  }
                ]"
                :aria-pressed="pinnedPort?.nodeId === node.id && pinnedPort?.portId === iface.id"
                :style="interfaceSlotStyle(node.id, iface.id, node.color)"
                :title="interfaceSlotTitle(node, iface)"
                @pointerdown.stop="onInterfacePortPointerDown($event, node, iface)"
                @pointerenter="onInterfacePortEnter(node, iface)"
                @pointerleave="onInterfacePortLeave(node.id, iface.id)"
              >
                <span class="topo-port-slot-top">
                  <span class="topo-port-led" />
                  <span v-if="iface.role" class="topo-port-role-tag mono">{{ iface.role.toUpperCase() }}</span>
                </span>
                <span class="topo-port-lbl mono">{{ iface.name }}</span>
              </button>
            </div>

            <!-- 4 Directional Connection Ports (Edit Mode) -->
            <template v-if="editMode">
              <button
                v-for="port in PORTS"
                :key="port"
                type="button"
                class="topo-port"
                :class="[`port-${port}`, { 'is-active': hoverTargetPort?.nodeId === node.id && hoverTargetPort?.port === port }]"
                :aria-label="`从${node.name}的${PORT_LABELS[port]}侧拉出连线`"
                title="拖出连线到其他设备"
                @pointerdown.stop="onPortPointerDown($event, node, port)"
                @pointerenter="onPortPointerEnter(node.id, port)"
                @pointerleave="onPortPointerLeave(node.id, port)"
              />
            </template>
          </div>

          <!-- 4. Multi-Selection Group Frame (Batch Move Handle) -->
          <div
            v-if="editMode && groupFrameBounds"
            class="topo-group-frame"
            :style="groupFrameStyle"
          >
            <button
              type="button"
              class="topo-group-handle"
              title="按住此处或任意选中设备即可整块拖动"
              @pointerdown.stop="onGroupFramePointerDown"
            >
              <Move :size="12" />
              <span>拖动整体移动（已选 {{ multiSelectedCount }} 项）</span>
            </button>
          </div>

          <!-- 5. Live Marquee Selection Rectangle -->
          <div
            v-if="marqueeStyle"
            class="topo-marquee"
            :style="marqueeStyle"
            aria-hidden="true"
          />
        </div>

        <!-- Floating Bottom Controls Bar -->
        <div class="topo-floating-bar" @pointerdown.stop>
          <template v-if="editMode || canUndo || canRedo">
            <button type="button" class="topo-bar-btn" title="回退一步 (Ctrl/Cmd+Z)" :disabled="!canUndo" @click="undo">
              <Undo2 :size="15" />
            </button>
            <button type="button" class="topo-bar-btn" title="前进一步 (Ctrl/Cmd+Shift+Z / Ctrl+Y)" :disabled="!canRedo" @click="redo">
              <Redo2 :size="15" />
            </button>
            <span class="topo-bar-sep" />
          </template>
          <template v-if="editMode">
            <button
              type="button"
              class="topo-bar-pill-btn"
              :class="{ active: boxSelectMode }"
              :aria-pressed="boxSelectMode"
              title="开启后直接拖拽画布框选一整块区域批量移动（也可随时按住 Shift 拖拽框选）"
              @click="boxSelectMode = !boxSelectMode"
            >
              <BoxSelect :size="14" />
              <span>{{ boxSelectMode ? '框选中' : '框选移动' }}</span>
            </button>
            <span class="topo-bar-sep" />
            <button
              type="button"
              class="topo-bar-btn"
              :class="{ active: snapToGrid }"
              title="切换网格吸附 (20px)"
              @click="snapToGrid = !snapToGrid"
            >
              <Magnet :size="15" />
            </button>
            <button
              type="button"
              class="topo-bar-btn"
              :class="{ active: showGrid }"
              title="显示/隐藏点阵网格"
              @click="showGrid = !showGrid"
            >
              <Grid3x3 :size="15" />
            </button>
            <span class="topo-bar-sep" />
          </template>

          <button
            type="button"
            class="topo-bar-pill-btn"
            :class="{ active: showAllEdges }"
            :aria-pressed="showAllEdges"
            :title="showAllEdges ? '切换为仅点击网口显示对应连线路径' : '同时显示全部连线'"
            @click="showAllEdges = !showAllEdges"
          >
            <Route :size="14" />
            <span>{{ showAllEdges ? '全部连线' : '点口显线' }}</span>
          </button>
          <span class="topo-bar-sep" />

          <button type="button" class="topo-bar-btn" title="缩小" @click="zoomBy(-0.15)">
            <ZoomOut :size="15" />
          </button>
          <button type="button" class="topo-zoom-readout mono" title="重置缩放到 100%" @click="resetZoom">
            {{ Math.round(viewport.zoom * 100) }}%
          </button>
          <button type="button" class="topo-bar-btn" title="放大" @click="zoomBy(0.15)">
            <ZoomIn :size="15" />
          </button>
          <button type="button" class="topo-bar-btn" title="自适应居中查看全部" @click="fitToScreen">
            <Maximize2 :size="15" />
          </button>
        </div>

        <!-- Batch Multi-Selection Action Banner -->
        <div v-if="editMode && hasGroupSelection" class="topo-port-tooltip is-interactive topo-batch-banner" @pointerdown.stop>
          <Move :size="13" class="topo-trace-icon" />
          <span>已框选</span>
          <code v-if="multiSelection.nodeIds.length" class="mono">{{ multiSelection.nodeIds.length }} 个设备</code>
          <span v-if="multiSelection.nodeIds.length && multiSelection.zoneIds.length">·</span>
          <code v-if="multiSelection.zoneIds.length" class="mono">{{ multiSelection.zoneIds.length }} 个区域</code>
          <span class="topo-port-tooltip-muted">拖动任意选中项或用方向键整体移动</span>
          <button
            v-if="multiSelection.nodeIds.length >= 1"
            type="button"
            class="topo-trace-action"
            title="新建一个区域分组框包裹当前选中的设备"
            @click="wrapMultiSelectionInZone"
          >
            建区域框
          </button>
          <button
            type="button"
            class="topo-trace-action is-danger"
            title="删除当前选中的全部设备与区域 (Delete)"
            @click="deleteMultiSelection"
          >
            批量删除
          </button>
          <button
            type="button"
            class="topo-trace-close"
            title="取消框选 (Esc)"
            aria-label="取消框选"
            @click="clearMultiSelection"
          >
            <X :size="12" />
          </button>
        </div>

        <!-- Active Port Path Trace Banner -->
        <div v-else-if="tracedBannerInfo" class="topo-port-tooltip is-interactive" @pointerdown.stop>
          <Route :size="13" class="topo-trace-icon" />
          <span>{{ tracedBannerInfo.prefix }}</span>
          <code class="mono">{{ tracedBannerInfo.source }}</code>
          <span v-if="tracedBannerInfo.target">⇄</span>
          <code v-if="tracedBannerInfo.target" class="mono">{{ tracedBannerInfo.target }}</code>
          <span v-if="tracedBannerInfo.suffix" class="topo-port-tooltip-muted">{{ tracedBannerInfo.suffix }}</span>
          <button
            v-if="tracedBannerInfo.peerNodeId"
            type="button"
            class="topo-trace-action"
            title="定位到对端设备"
            @click="focusNodeById(tracedBannerInfo.peerNodeId, true)"
          >
            定位对端
          </button>
          <button
            v-if="editMode && tracedBannerInfo.edgeId"
            type="button"
            class="topo-trace-action"
            title="编辑该连线属性"
            @click="selectEdge(tracedBannerInfo.edgeId)"
          >
            编辑连线
          </button>
          <button
            type="button"
            class="topo-trace-close"
            title="关闭连线路径显示 (Esc)"
            aria-label="关闭连线路径显示"
            @click="clearPinnedPort"
          >
            <X :size="12" />
          </button>
        </div>

        <!-- Subtle Contextual Hint Pill -->
        <div v-else-if="editMode && boxSelectMode" class="topo-edit-hint">
          <span>框选模式已开启：在画布拖出矩形框选一整块设备与区域 · 拖动选中区域即可整体移动 · Esc 退出</span>
        </div>
        <div v-else-if="activeCanvas?.nodes.length && (!showAllEdges && hasPortBoundEdges)" class="topo-edit-hint">
          <span>{{ editMode ? '点击网口显线 · 按住 Shift 或点左下角「框选移动」整块拖动 · 拖区域框可连带内部设备' : '点击已插线网口即可显示对应连线路径 · 点击左下角可切换全部连线' }}</span>
        </div>
        <div v-else-if="editMode && activeCanvas?.nodes.length" class="topo-edit-hint">
          <span>按住 Shift 或点「框选移动」整块拖动 · 拖区域框可连带内部设备 · Ctrl+Z 回退 · Ctrl+S 保存</span>
        </div>
      </section>

      <!-- Right AI Topology Enhancement Drawer -->
      <TopologyAIPanel
        v-if="aiPanelOpen && activeCanvas"
        :canvas="activeCanvas"
        :selection="selection"
        :can-undo="canUndo"
        :can-redo="canRedo"
        @close="aiPanelOpen = false"
        @apply-canvas="onApplyAICanvas"
        @undo="undo"
        @redo="redo"
        @fit-screen="fitToScreen"
      />

      <!-- Right Inspector / Details Drawer -->
      <TopologyInspector
        v-if="inspectorOpen && activeCanvas"
        :canvas="activeCanvas"
        :canvas-count="canvases.length"
        :selection="selection"
        :edit-mode="editMode"
        :hovered-edge-id="activeTracedEdgeId"
        @close="inspectorOpen = false"
        @update-node="updateSelectedNode"
        @update-edge="updateSelectedEdge"
        @update-zone="updateSelectedZone"
        @update-canvas="updateActiveCanvasMeta"
        @commit-history="pushHistory()"
        @pick-icon="iconPickerOpen = true"
        @duplicate-node="duplicateSelectedNode"
        @reverse-edge="reverseSelectedEdge"
        @delete-selected="deleteSelected"
        @focus-node="focusNodeById"
        @trace-port="onInspectorTracePort"
        @duplicate-canvas="duplicateActiveCanvas"
        @export-canvas="exportActiveCanvas"
        @import-canvas="triggerImportFile"
        @delete-canvas="deleteActiveCanvas"
        @resize-ports="resizeSelectedNodePorts"
        @reset-default-ports="resetSelectedNodeDefaultPorts"
        @update-port="updateSelectedNodePort"
        @connect-port="connectSelectedNodePort"
        @hover-edge="hoveredEdgeId = $event"
      />
    </div>

    <!-- Hidden JSON File Input for Import -->
    <input
      ref="importInputRef"
      type="file"
      accept="application/json,.json"
      class="sr-only"
      @change="onImportFileSelected"
    />

    <!-- Reuse Built-in Icon Library Picker -->
    <IconPickerModal
      v-if="iconPickerOpen && selectedNodeForPicker"
      :model-value="selectedNodeForPicker.icon || ''"
      @select="onIconPicked"
      @close="iconPickerOpen = false"
    />

    <!-- New Canvas Dialog -->
    <Teleport to="body">
      <dialog ref="newCanvasDialogRef" class="topo-modal" aria-labelledby="topo-new-canvas-title" @click.self="closeNewCanvasModal">
        <form class="topo-modal-card" @submit.prevent="createCanvasFromModal">
          <header class="topo-modal-head">
            <h3 id="topo-new-canvas-title">新建网络拓扑画布</h3>
            <button type="button" class="topo-icon-btn" aria-label="关闭弹窗" @click="closeNewCanvasModal">
              <X :size="16" />
            </button>
          </header>
          <div class="topo-modal-body">
            <div class="topo-field">
              <label for="new-canvas-name">画布名称</label>
              <input
                id="new-canvas-name"
                ref="newCanvasNameInputRef"
                v-model="newCanvasForm.name"
                type="text"
                maxlength="64"
                required
                placeholder="例如：我家网络 / 朋友家三室方案"
              />
            </div>
            <div class="topo-field">
              <label for="new-canvas-desc">方案备注（可选）</label>
              <input
                id="new-canvas-desc"
                v-model="newCanvasForm.description"
                type="text"
                maxlength="200"
                placeholder="例如：弱电箱光猫桥接 + 书房 2.5G 交换机"
              />
            </div>
            <div class="topo-field">
              <label>初始内容</label>
              <div class="topo-template-choices">
                <label class="topo-choice-card" :class="{ active: newCanvasForm.template === 'empty' }">
                  <input v-model="newCanvasForm.template" type="radio" value="empty" />
                  <strong>空白画布</strong>
                  <span>从零开始自由拖放设备</span>
                </label>
                <label class="topo-choice-card" :class="{ active: newCanvasForm.template === 'home' }">
                  <input v-model="newCanvasForm.template" type="radio" value="home" />
                  <strong>家庭示范模板</strong>
                  <span>预置宽带→光猫→主路由→交换机→NAS</span>
                </label>
              </div>
            </div>
          </div>
          <footer class="topo-modal-foot">
            <button type="button" class="btn btn-secondary" @click="closeNewCanvasModal">取消</button>
            <button type="submit" class="btn btn-primary">创建画布</button>
          </footer>
        </form>
      </dialog>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import {
  AppWindow,
  Box,
  BoxSelect,
  Cloud,
  Cpu,
  Eye,
  GitFork,
  Globe,
  Grid3x3,
  HardDrive,
  Layers,
  Loader2,
  Magnet,
  Maximize2,
  Monitor,
  Move,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Pencil,
  Plus,
  Radio,
  Redo2,
  Route,
  Router,
  Save,
  Server,
  Share2,
  Shield,
  SlidersHorizontal,
  Smartphone,
  Sparkles,
  SquareDashed,
  Undo2,
  Upload,
  Wand2,
  Wifi,
  X,
  ZoomIn,
  ZoomOut
} from 'lucide-vue-next'
import { adminApi } from '@/api/admin'
import { routeImageUrl } from '@/api/icons'
import {
  GRID_SIZE,
  TOPOLOGY_NODE_TYPE_MAP,
  TOPOLOGY_NODE_TYPES,
  canRedoCanvasHistory,
  canUndoCanvasHistory,
  cloneCanvasData,
  commitCanvasHistory,
  computeEdgePath,
  computeFitViewport,
  computeMarqueeSelection,
  computePointsEdgePath,
  computeSelectionBounds,
  createCanvasHistory,
  createDefaultPorts,
  createEmptyCanvas,
  createHomeTemplateCanvas,
  createTopologyId,
  documentCanvasesSignature,
  duplicateCanvas,
  exportCanvasToJSON,
  findInterfaceAtWorldPoint,
  getColorMeta,
  getInterfacePortPosition,
  getNodeDimensions,
  getNodePortLayout,
  getPortPosition,
  inferOppositePort,
  parseImportedCanvasJSON,
  resizeNodePorts,
  sanitizeDocumentForSave,
  snapValue,
  stepCanvasRedo,
  stepCanvasUndo
} from '@/api/topology'
import IconPickerModal from '@/components/IconPickerModal.vue'
import TopologyAIPanel from '@/components/TopologyAIPanel.vue'
import TopologyInspector from '@/components/TopologyInspector.vue'
import { useToast } from '@/composables/useToast'

const toast = useToast()

const PORTS = ['top', 'right', 'bottom', 'left']
const PORT_LABELS = { top: '顶', right: '右', bottom: '底', left: '左' }

const ICON_COMPONENTS = {
  AppWindow,
  Globe,
  Radio,
  Router,
  GitFork,
  Network,
  Wifi,
  Shield,
  HardDrive,
  Cpu,
  Server,
  Box,
  Cloud,
  Monitor,
  Smartphone,
  Layers
}

const paletteGroups = computed(() => {
  const map = new Map()
  for (const item of TOPOLOGY_NODE_TYPES) {
    if (!map.has(item.category)) map.set(item.category, [])
    map.get(item.category).push(item)
  }
  return Array.from(map.entries()).map(([category, items]) => ({ category, items }))
})

const compactMedia = typeof window !== 'undefined' ? window.matchMedia('(max-width: 1180px)') : null
const isCompactLayout = ref(Boolean(compactMedia?.matches))
const onCompactChange = e => {
  isCompactLayout.value = e.matches
  if (e.matches) {
    paletteCollapsed.value = true
    if (aiPanelOpen.value) {
      inspectorOpen.value = false
    } else {
      inspectorOpen.value = false
    }
  }
}

const loading = ref(true)
const saving = ref(false)
const justSaved = ref(false)
let justSavedTimer = null
const dirty = ref(false)
const editMode = ref(false)
const showGrid = ref(true)
const snapToGrid = ref(true)
const showAllEdges = ref(false)
const boxSelectMode = ref(false)
const paletteCollapsed = ref(Boolean(compactMedia?.matches))
const inspectorOpen = ref(!compactMedia?.matches)
const aiPanelOpen = ref(false)
const iconPickerOpen = ref(false)

const canvases = ref([])
const activeCanvasId = ref('')
const selection = ref(null) // { kind: 'node' | 'edge' | 'zone', id }
const multiSelection = ref({ nodeIds: [], zoneIds: [] })
const marqueeRect = ref(null) // { x1, y1, x2, y2 } in world coords
const inlineEdit = ref(null) // { kind: 'node' | 'zone', id, value }
const inlineInputRef = ref(null)

const stageRef = ref(null)
const importInputRef = ref(null)
const newCanvasDialogRef = ref(null)
const newCanvasNameInputRef = ref(null)

const newCanvasForm = ref({
  name: '',
  description: '',
  template: 'empty'
})

// Per-canvas history stacks during session + saved document signature
const historyByCanvas = ref({})
const savedDocSig = ref('')
const MAX_HISTORY = 60

// Pointer interaction state
const interaction = ref(null)
const hoverTargetNodeId = ref(null)
const hoverTargetPort = ref(null)
const hoverTargetIface = ref(null)
const hoveredEdgeId = ref(null)
const pinnedPort = ref(null) // { nodeId, portId, edgeId }
const guides = ref({ x: null, y: null })

const activeCanvas = computed(() => canvases.value.find(c => c.id === activeCanvasId.value) || canvases.value[0] || null)

const viewport = computed(() => activeCanvas.value?.viewport || { x: 0, y: 0, zoom: 1 })

const selectedNodeForPicker = computed(() => {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return null
  return activeCanvas.value.nodes.find(n => n.id === selection.value.id) || null
})

const activeHistory = computed(() => {
  const cid = activeCanvas.value?.id
  return cid ? historyByCanvas.value[cid] || null : null
})

const canUndo = computed(() => canUndoCanvasHistory(activeHistory.value, activeCanvas.value))
const canRedo = computed(() => canRedoCanvasHistory(activeHistory.value, activeCanvas.value))

const stageGridStyle = computed(() => {
  const step = GRID_SIZE * viewport.value.zoom
  return {
    '--grid-size': `${Math.max(10, step)}px`,
    '--grid-ox': `${viewport.value.x}px`,
    '--grid-oy': `${viewport.value.y}px`
  }
})

const worldTransformStyle = computed(() => ({
  transform: `translate3d(${viewport.value.x}px, ${viewport.value.y}px, 0) scale(${viewport.value.zoom})`
}))

const portEdgeIndex = computed(() => {
  const map = new Map()
  if (!activeCanvas.value) return map
  const nodeMap = new Map(activeCanvas.value.nodes.map(n => [n.id, n]))
  for (const edge of activeCanvas.value.edges) {
    const srcNode = nodeMap.get(edge.source)
    const dstNode = nodeMap.get(edge.target)
    if (!srcNode || !dstNode) continue
    if (edge.source_interface_id) {
      const peerPort = (dstNode.ports || []).find(p => p.id === edge.target_interface_id) || null
      map.set(`${edge.source}:${edge.source_interface_id}`, { edge, peerNode: dstNode, peerPort })
    }
    if (edge.target_interface_id) {
      const peerPort = (srcNode.ports || []).find(p => p.id === edge.source_interface_id) || null
      map.set(`${edge.target}:${edge.target_interface_id}`, { edge, peerNode: srcNode, peerPort })
    }
  }
  return map
})

const renderedEdges = computed(() => {
  if (!activeCanvas.value) return []
  const nodeMap = new Map(activeCanvas.value.nodes.map(n => [n.id, n]))
  const list = []
  const placedLabels = []
  for (const edge of activeCanvas.value.edges) {
    const src = nodeMap.get(edge.source)
    const dst = nodeMap.get(edge.target)
    if (!src || !dst) continue
    const geom = computeEdgePath(
      src,
      edge.source_port,
      dst,
      edge.target_port,
      edge.style || 'orthogonal',
      edge.source_interface_id || '',
      edge.target_interface_id || ''
    )
    let lx = geom.labelX
    let ly = geom.labelY
    if (edge.label) {
      for (let attempt = 0; attempt < 5; attempt++) {
        const hit = placedLabels.find(p => Math.abs(p.x - lx) < 108 && Math.abs(p.y - ly) < 24)
        if (!hit) break
        ly += ly >= hit.y ? 25 : -25
      }
      placedLabels.push({ x: lx, y: ly })
    }
    list.push({
      edge,
      d: geom.d,
      labelX: lx,
      labelY: ly,
      start: geom.start || null,
      end: geom.end || null,
      colorHex: getColorMeta(edge.color).hex
    })
  }
  return list
})

const activeTracedEdgeId = computed(() => {
  if (!activeCanvas.value) return null
  if (selection.value?.kind === 'edge') {
    return activeCanvas.value.edges.some(e => e.id === selection.value.id) ? selection.value.id : null
  }
  if (pinnedPort.value?.edgeId) {
    return activeCanvas.value.edges.some(e => e.id === pinnedPort.value.edgeId) ? pinnedPort.value.edgeId : null
  }
  if (hoveredEdgeId.value) {
    return activeCanvas.value.edges.some(e => e.id === hoveredEdgeId.value) ? hoveredEdgeId.value : null
  }
  return null
})

const hasPortBoundEdges = computed(() => {
  if (!activeCanvas.value) return false
  return activeCanvas.value.edges.some(e => Boolean(e.source_interface_id || e.target_interface_id))
})

const visibleRenderedEdges = computed(() => {
  const tracedId = activeTracedEdgeId.value
  const filtered = showAllEdges.value
    ? renderedEdges.value
    : renderedEdges.value.filter(item =>
        item.edge.id === tracedId ||
        (!item.edge.source_interface_id && !item.edge.target_interface_id)
      )
  if (!tracedId) return filtered
  const others = []
  let tracedItem = null
  for (const item of filtered) {
    if (item.edge.id === tracedId) tracedItem = item
    else others.push(item)
  }
  return tracedItem ? [...others, tracedItem] : filtered
})

const tracedBannerInfo = computed(() => {
  if (!activeCanvas.value) return null
  const nodeMap = new Map(activeCanvas.value.nodes.map(n => [n.id, n]))
  if (pinnedPort.value) {
    const node = nodeMap.get(pinnedPort.value.nodeId)
    const iface = (node?.ports || []).find(p => p.id === pinnedPort.value.portId)
    if (!node || !iface) return null
    const mapping = getPortMapping(node.id, iface.id)
    const roleTag = iface.role ? ` [${iface.role.toUpperCase()}]` : ''
    if (mapping) {
      const peerRoleTag = mapping.peerPort?.role ? ` [${mapping.peerPort.role.toUpperCase()}]` : ''
      const peerPortTxt = mapping.peerPort ? ` · ${mapping.peerPort.name}${peerRoleTag}` : ''
      return {
        prefix: '连线路径：',
        source: `${node.name} · ${iface.name}${roleTag}`,
        target: `${mapping.peerNode.name}${peerPortTxt}`,
        suffix: iface.rate || mapping.edge.label || '',
        peerNodeId: mapping.peerNode.id,
        edgeId: mapping.edge.id
      }
    }
    const rateSuffix = iface.rate ? ` (${iface.rate})` : ''
    return {
      prefix: '空闲网口：',
      source: `${node.name} · ${iface.name}${roleTag}${rateSuffix}`,
      target: '',
      suffix: editMode.value ? '按住拖出即可建立连线' : '当前未接线',
      peerNodeId: '',
      edgeId: ''
    }
  }
  if (selection.value?.kind === 'edge') {
    const edge = activeCanvas.value.edges.find(e => e.id === selection.value.id)
    if (!edge) return null
    const src = nodeMap.get(edge.source)
    const dst = nodeMap.get(edge.target)
    if (!src || !dst) return null
    const sp = (src.ports || []).find(p => p.id === edge.source_interface_id)
    const dp = (dst.ports || []).find(p => p.id === edge.target_interface_id)
    return {
      prefix: '已选连线：',
      source: `${src.name}${sp ? ` · ${sp.name}` : ''}`,
      target: `${dst.name}${dp ? ` · ${dp.name}` : ''}`,
      suffix: edge.label || '',
      peerNodeId: dst.id,
      edgeId: edge.id
    }
  }
  return null
})

const draftEdgePath = computed(() => {
  if (interaction.value?.kind !== 'connect') return ''
  if (interaction.value.sourceInterfaceId && !interaction.value.moved) return ''
  const { start, sourcePort, current, targetPort } = interaction.value
  return computePointsEdgePath(
    start,
    sourcePort,
    current,
    targetPort || inferOppositePort(sourcePort),
    'orthogonal'
  ).d
})

const multiSelectedCount = computed(() =>
  multiSelection.value.nodeIds.length + multiSelection.value.zoneIds.length
)

const hasGroupSelection = computed(() => multiSelectedCount.value >= 2)

const groupFrameBounds = computed(() => {
  if (!hasGroupSelection.value || !activeCanvas.value) return null
  return computeSelectionBounds(
    activeCanvas.value,
    multiSelection.value.nodeIds,
    multiSelection.value.zoneIds
  )
})

const groupFrameStyle = computed(() => {
  const b = groupFrameBounds.value
  if (!b) return {}
  const pad = 12
  return {
    left: `${b.x - pad}px`,
    top: `${b.y - pad}px`,
    width: `${b.width + pad * 2}px`,
    height: `${b.height + pad * 2}px`
  }
})

const marqueeStyle = computed(() => {
  const r = marqueeRect.value
  if (!r) return null
  const left = Math.min(r.x1, r.x2)
  const top = Math.min(r.y1, r.y2)
  const width = Math.abs(r.x2 - r.x1)
  const height = Math.abs(r.y2 - r.y1)
  if (width < 2 && height < 2) return null
  return {
    left: `${left}px`,
    top: `${top}px`,
    width: `${width}px`,
    height: `${height}px`
  }
})

function resolveNodeIcon(type) {
  const meta = TOPOLOGY_NODE_TYPE_MAP[type] || TOPOLOGY_NODE_TYPE_MAP.custom
  return ICON_COMPONENTS[meta.iconName] || Layers
}

function isSelected(kind, id) {
  if (selection.value?.kind === kind && selection.value?.id === id) return true
  if (kind === 'node' && multiSelection.value.nodeIds.includes(id)) return true
  if (kind === 'zone' && multiSelection.value.zoneIds.includes(id)) return true
  return false
}

function clearMultiSelection() {
  multiSelection.value = { nodeIds: [], zoneIds: [] }
  marqueeRect.value = null
}

function pruneMultiSelection() {
  if (!activeCanvas.value || !multiSelectedCount.value) return
  const nodeSet = new Set(activeCanvas.value.nodes.map(n => n.id))
  const zoneSet = new Set(activeCanvas.value.zones.map(z => z.id))
  const nextNodes = multiSelection.value.nodeIds.filter(id => nodeSet.has(id))
  const nextZones = multiSelection.value.zoneIds.filter(id => zoneSet.has(id))
  if (nextNodes.length + nextZones.length < 2) {
    clearMultiSelection()
  } else {
    multiSelection.value = { nodeIds: nextNodes, zoneIds: nextZones }
  }
}

function nodeStyle(node) {
  const { width, height } = getNodeDimensions(node)
  const color = getColorMeta(node.color)
  return {
    left: `${node.x}px`,
    top: `${node.y}px`,
    width: `${width}px`,
    minHeight: `${height}px`,
    '--node-color': color.hex,
    '--node-soft': color.soft,
    '--node-border': color.border
  }
}

function zoneStyle(zone) {
  const color = getColorMeta(zone.color)
  return {
    left: `${zone.x}px`,
    top: `${zone.y}px`,
    width: `${zone.width}px`,
    height: `${zone.height}px`,
    '--zone-color': color.hex,
    '--zone-soft': color.soft,
    '--zone-border': color.border
  }
}

function syncDirtyState() {
  dirty.value = documentCanvasesSignature(canvases.value) !== savedDocSig.value
}

function initAllCanvasHistories() {
  const nextMap = {}
  for (const c of canvases.value) {
    nextMap[c.id] = createCanvasHistory(c, MAX_HISTORY)
  }
  historyByCanvas.value = nextMap
}

function ensureHistoryForCanvas(canvas) {
  if (!canvas?.id) return
  if (!historyByCanvas.value[canvas.id]) {
    historyByCanvas.value = {
      ...historyByCanvas.value,
      [canvas.id]: createCanvasHistory(canvas, MAX_HISTORY)
    }
  }
}

function resetHistoryForActiveCanvas() {
  if (!activeCanvas.value) return
  historyByCanvas.value = {
    ...historyByCanvas.value,
    [activeCanvas.value.id]: createCanvasHistory(activeCanvas.value, MAX_HISTORY)
  }
}

function pushHistory(checkDirty = true) {
  if (!activeCanvas.value) return
  const cid = activeCanvas.value.id
  const currentHist = historyByCanvas.value[cid] || createCanvasHistory(activeCanvas.value, MAX_HISTORY)
  const updatedHist = commitCanvasHistory(currentHist, activeCanvas.value)
  if (updatedHist !== currentHist || !historyByCanvas.value[cid]) {
    historyByCanvas.value = {
      ...historyByCanvas.value,
      [cid]: updatedHist
    }
  }
  if (checkDirty) syncDirtyState()
}

function applyCanvasSnapshot(snapshot) {
  if (!snapshot) return
  const idx = canvases.value.findIndex(c => c.id === activeCanvasId.value)
  if (idx === -1) return
  const currentViewport = { ...(canvases.value[idx].viewport || { x: 0, y: 0, zoom: 1 }) }
  const restored = cloneCanvasData(snapshot)
  canvases.value[idx] = {
    ...canvases.value[idx],
    name: restored.name,
    description: restored.description,
    zones: restored.zones,
    nodes: restored.nodes,
    edges: restored.edges,
    viewport: currentViewport
  }
  syncDirtyState()
  if (selection.value) {
    const c = canvases.value[idx]
    const exists =
      (selection.value.kind === 'node' && c.nodes.some(n => n.id === selection.value.id)) ||
      (selection.value.kind === 'edge' && c.edges.some(e => e.id === selection.value.id)) ||
      (selection.value.kind === 'zone' && c.zones.some(z => z.id === selection.value.id))
    if (!exists) selection.value = null
  }
  pruneMultiSelection()
}

function undo() {
  if (!activeCanvas.value || !canUndo.value) return
  cancelInlineRename()
  const cid = activeCanvas.value.id
  const currentHist = historyByCanvas.value[cid] || createCanvasHistory(activeCanvas.value, MAX_HISTORY)
  const { history: nextHist, snapshot } = stepCanvasUndo(currentHist, activeCanvas.value)
  historyByCanvas.value = {
    ...historyByCanvas.value,
    [cid]: nextHist
  }
  if (snapshot) {
    applyCanvasSnapshot(snapshot)
  }
}

function redo() {
  if (!activeCanvas.value || !canRedo.value) return
  cancelInlineRename()
  const cid = activeCanvas.value.id
  const currentHist = historyByCanvas.value[cid]
  if (!currentHist) return
  const { history: nextHist, snapshot } = stepCanvasRedo(currentHist, activeCanvas.value)
  historyByCanvas.value = {
    ...historyByCanvas.value,
    [cid]: nextHist
  }
  if (snapshot) {
    applyCanvasSnapshot(snapshot)
  }
}

function screenToWorld(clientX, clientY) {
  const rect = stageRef.value?.getBoundingClientRect()
  if (!rect) return { x: 0, y: 0 }
  return {
    x: (clientX - rect.left - viewport.value.x) / viewport.value.zoom,
    y: (clientY - rect.top - viewport.value.y) / viewport.value.zoom
  }
}

function getStageCenterWorld() {
  const rect = stageRef.value?.getBoundingClientRect()
  if (!rect) return { x: 240, y: 180 }
  return {
    x: (rect.width / 2 - viewport.value.x) / viewport.value.zoom,
    y: (rect.height / 2 - viewport.value.y) / viewport.value.zoom
  }
}

async function loadDocument() {
  loading.value = true
  try {
    const data = await adminApi.topology()
    const list = Array.isArray(data?.canvases) && data.canvases.length
      ? data.canvases
      : [createEmptyCanvas('家庭网络拓扑', '记录家庭网络结构与设备连接关系')]
    canvases.value = list
    activeCanvasId.value = list.some(c => c.id === data?.active_canvas_id) ? data.active_canvas_id : list[0].id
    savedDocSig.value = documentCanvasesSignature(canvases.value)
    dirty.value = false
    selection.value = null
    initAllCanvasHistories()
    await nextTick()
    if (activeCanvas.value && (activeCanvas.value.nodes.length || activeCanvas.value.zones.length)) {
      if (activeCanvas.value.viewport.x === 0 && activeCanvas.value.viewport.y === 0) {
        fitToScreen()
      }
    }
  } catch (err) {
    toast.error(err.message || '加载网络拓扑失败')
    canvases.value = [createEmptyCanvas('家庭网络拓扑')]
    activeCanvasId.value = canvases.value[0].id
    savedDocSig.value = documentCanvasesSignature(canvases.value)
    initAllCanvasHistories()
  } finally {
    loading.value = false
  }
}

async function saveDocument() {
  if (saving.value || !canvases.value.length) return
  commitInlineRename()
  if (typeof document !== 'undefined' && document.activeElement instanceof HTMLElement) {
    if (document.activeElement.closest('.topo-inspector')) {
      document.activeElement.blur()
      await nextTick()
    }
  }
  saving.value = true
  try {
    pushHistory(false)
    const hadUnsavedChanges = dirty.value
    const payload = sanitizeDocumentForSave(canvases.value, activeCanvasId.value)
    const saved = await adminApi.saveTopology(payload)
    if (Array.isArray(saved?.canvases) && saved.canvases.length) {
      canvases.value = saved.canvases
      activeCanvasId.value = saved.active_canvas_id || saved.canvases[0].id
    } else {
      canvases.value = payload.canvases
      activeCanvasId.value = payload.active_canvas_id
    }
    pushHistory(false)
    savedDocSig.value = documentCanvasesSignature(canvases.value)
    dirty.value = false
    justSaved.value = true
    if (justSavedTimer) clearTimeout(justSavedTimer)
    justSavedTimer = setTimeout(() => { justSaved.value = false }, 2200)
    toast.success(hadUnsavedChanges ? '网络拓扑已保存' : '当前内容无改动，已重新保存网络拓扑')
  } catch (err) {
    toast.error(err.message || '保存网络拓扑失败')
  } finally {
    saving.value = false
  }
}

function switchCanvas(id) {
  if (id === activeCanvasId.value) return
  cancelInlineRename()
  pushHistory(false)
  activeCanvasId.value = id
  selection.value = null
  pinnedPort.value = null
  clearMultiSelection()
  if (activeCanvas.value) {
    ensureHistoryForCanvas(activeCanvas.value)
  }
}

function openAIPanel() {
  aiPanelOpen.value = true
  inspectorOpen.value = false
  if (isCompactLayout.value) {
    paletteCollapsed.value = true
  }
}

function toggleAIPanel() {
  if (aiPanelOpen.value) {
    aiPanelOpen.value = false
  } else {
    openAIPanel()
  }
}

function toggleInspector() {
  if (inspectorOpen.value) {
    inspectorOpen.value = false
  } else {
    inspectorOpen.value = true
    aiPanelOpen.value = false
    if (isCompactLayout.value) {
      paletteCollapsed.value = true
    }
  }
}

function onApplyAICanvas({ canvas, fit }) {
  if (!activeCanvas.value || !canvas) return
  // Commit any uncommitted edits before applying AI snapshot so Ctrl+Z returns cleanly to pre-AI state
  pushHistory(false)
  const idx = canvases.value.findIndex(c => c.id === activeCanvasId.value)
  if (idx === -1) return
  const currentViewport = { ...(canvases.value[idx].viewport || { x: 0, y: 0, zoom: 1 }) }
  const nextCanvas = cloneCanvasData(canvas)
  canvases.value[idx] = {
    ...canvases.value[idx],
    name: nextCanvas.name || canvases.value[idx].name,
    description: nextCanvas.description ?? canvases.value[idx].description,
    zones: Array.isArray(nextCanvas.zones) ? nextCanvas.zones : [],
    nodes: Array.isArray(nextCanvas.nodes) ? nextCanvas.nodes : [],
    edges: Array.isArray(nextCanvas.edges) ? nextCanvas.edges : [],
    viewport: currentViewport
  }
  if (selection.value) {
    const c = canvases.value[idx]
    const exists =
      (selection.value.kind === 'node' && c.nodes.some(n => n.id === selection.value.id)) ||
      (selection.value.kind === 'edge' && c.edges.some(e => e.id === selection.value.id)) ||
      (selection.value.kind === 'zone' && c.zones.some(z => z.id === selection.value.id))
    if (!exists) selection.value = null
  }
  pushHistory(true)
  if (fit) {
    nextTick(() => fitToScreen())
  }
  if (!aiPanelOpen.value) {
    toast.success('已应用 AI 拓扑编排（按 Ctrl+Z 可随时回退）')
  }
}

function toggleEditMode() {
  editMode.value = !editMode.value
  if (editMode.value) {
    if (isCompactLayout.value) {
      paletteCollapsed.value = true
      inspectorOpen.value = false
    } else if (!aiPanelOpen.value) {
      inspectorOpen.value = true
    }
  } else {
    cancelInlineRename()
    boxSelectMode.value = false
    clearMultiSelection()
    interaction.value = null
  }
}

function enterEditAndAddFirst() {
  editMode.value = true
  aiPanelOpen.value = false
  inspectorOpen.value = !isCompactLayout.value
  paletteCollapsed.value = isCompactLayout.value
  addNodeAtCenter('router')
}

function applyHomeTemplateToCurrent() {
  if (!activeCanvas.value) return
  const tpl = createHomeTemplateCanvas(activeCanvas.value.name)
  activeCanvas.value.zones = tpl.zones
  activeCanvas.value.nodes = tpl.nodes
  activeCanvas.value.edges = tpl.edges
  if (!activeCanvas.value.description) {
    activeCanvas.value.description = tpl.description
  }
  pushHistory(true)
  nextTick(() => fitToScreen())
  toast.success('已载入家庭网络示范拓扑，点击「编辑拓扑」可自由修改')
}

function getPortMapping(nodeId, portId) {
  return portEdgeIndex.value.get(`${nodeId}:${portId}`) || null
}

function isInterfaceHighlighted(nodeId, portId) {
  if (pinnedPort.value?.nodeId === nodeId && pinnedPort.value?.portId === portId) return true
  const mapping = getPortMapping(nodeId, portId)
  return Boolean(mapping && activeTracedEdgeId.value && mapping.edge.id === activeTracedEdgeId.value)
}

function isNodePathEndpoint(nodeId) {
  if (!activeTracedEdgeId.value || !activeCanvas.value) return false
  const edge = activeCanvas.value.edges.find(e => e.id === activeTracedEdgeId.value)
  return Boolean(edge && (edge.source === nodeId || edge.target === nodeId))
}

function clearPinnedPort() {
  pinnedPort.value = null
  if (selection.value?.kind === 'edge') {
    selection.value = null
  }
}

function togglePinPort(node, iface, { keepInspector = false } = {}) {
  if (!node || !iface) return
  if (pinnedPort.value?.nodeId === node.id && pinnedPort.value?.portId === iface.id && !keepInspector) {
    pinnedPort.value = null
    return
  }
  const mapping = getPortMapping(node.id, iface.id)
  pinnedPort.value = {
    nodeId: node.id,
    portId: iface.id,
    edgeId: mapping ? mapping.edge.id : ''
  }
  selection.value = { kind: 'node', id: node.id }
  // On desktop (>1180px), keep or reveal inspector unless AI panel is open; on compact/mobile keep canvas unobstructed to view the path
  if (keepInspector || !isCompactLayout.value) {
    revealInspectorUnlessAI()
  }
}

function onInspectorTracePort({ nodeId, portId, keepInspector = true }) {
  if (!activeCanvas.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === nodeId)
  const iface = (node?.ports || []).find(p => p.id === portId)
  if (!node || !iface) return
  if (pinnedPort.value?.nodeId === nodeId && pinnedPort.value?.portId === portId) {
    pinnedPort.value = null
    return
  }
  togglePinPort(node, iface, { keepInspector })
}

function interfaceSlotStyle(nodeId, portId, fallbackColor) {
  const mapping = getPortMapping(nodeId, portId)
  if (!mapping) return {}
  const c = getColorMeta(mapping.edge.color || fallbackColor)
  return { '--slot-color': c.hex, '--slot-soft': c.soft }
}

function interfaceSlotTitle(node, iface) {
  const mapping = getPortMapping(node.id, iface.id)
  const roleTxt = iface.role ? ` [${iface.role.toUpperCase()}]` : ''
  const rateTxt = iface.rate ? ` (${iface.rate})` : ''
  if (mapping) {
    const peerRoleTxt = mapping.peerPort?.role ? ` [${mapping.peerPort.role.toUpperCase()}]` : ''
    const peerPortTxt = mapping.peerPort ? ` · ${mapping.peerPort.name}${peerRoleTxt}` : ''
    return `点击显示连线路径：${iface.name}${roleTxt}${rateTxt} ⇄ ${mapping.peerNode.name}${peerPortTxt}`
  }
  return `${iface.name}${roleTxt}${rateTxt} · 空闲（${editMode.value ? '按住可拖出连线' : '未接线'}）`
}

function revealInspectorUnlessAI() {
  if (!aiPanelOpen.value) {
    inspectorOpen.value = true
  }
}

function addNodeAt(type, worldX, worldY) {
  if (!activeCanvas.value) return
  const meta = TOPOLOGY_NODE_TYPE_MAP[type] || TOPOLOGY_NODE_TYPE_MAP.custom
  const ports = createDefaultPorts(meta.type)
  const dims = getNodeDimensions({ size: 'normal', ports })
  const node = {
    id: createTopologyId('node'),
    type: meta.type,
    name: meta.defaultName,
    subtitle: meta.defaultSubtitle,
    ip: '',
    icon: '',
    color: meta.defaultColor,
    size: 'normal',
    url: '',
    notes: '',
    x: snapValue(worldX - dims.width / 2, snapToGrid.value),
    y: snapValue(worldY - dims.height / 2, snapToGrid.value),
    ports
  }
  activeCanvas.value.nodes.push(node)
  selection.value = { kind: 'node', id: node.id }
  aiPanelOpen.value = false
  inspectorOpen.value = true
  pushHistory(true)
}

function addNodeAtCenter(type) {
  const center = getStageCenterWorld()
  let tx = center.x
  let ty = center.y
  const nodes = activeCanvas.value?.nodes || []
  for (let i = 0; i < 12; i++) {
    const collides = nodes.some(n => {
      const d = getNodeDimensions(n)
      return Math.abs(n.x + d.width / 2 - tx) < 80 && Math.abs(n.y + d.height / 2 - ty) < 60
    })
    if (!collides) break
    tx += 40
    ty += 40
  }
  addNodeAt(type, tx, ty)
}

function addZoneAt(worldX, worldY) {
  if (!activeCanvas.value) return
  const width = 420
  const height = 240
  const zone = {
    id: createTopologyId('zone'),
    title: '新区域分组',
    x: snapValue(worldX - width / 2, snapToGrid.value),
    y: snapValue(worldY - height / 2, snapToGrid.value),
    width,
    height,
    color: 'brand'
  }
  activeCanvas.value.zones.push(zone)
  selection.value = { kind: 'zone', id: zone.id }
  aiPanelOpen.value = false
  inspectorOpen.value = true
  pushHistory(true)
}

function addZoneAtCenter() {
  const center = getStageCenterWorld()
  addZoneAt(center.x, center.y)
}

function onPaletteDragStart(event, payload) {
  if (!event.dataTransfer) return
  event.dataTransfer.setData('application/x-gatehome-topology', JSON.stringify(payload))
  event.dataTransfer.effectAllowed = 'copy'
}

function onStageDrop(event) {
  if (!editMode.value) return
  const raw = event.dataTransfer?.getData('application/x-gatehome-topology')
  if (!raw) return
  try {
    const payload = JSON.parse(raw)
    const pt = screenToWorld(event.clientX, event.clientY)
    if (payload.kind === 'zone') addZoneAt(pt.x, pt.y)
    else if (payload.kind === 'node') addNodeAt(payload.type, pt.x, pt.y)
  } catch {
    // Ignore malformed drops
  }
}

// ==================== Pointer Interactions ====================

function startMarqueeInteraction(event) {
  const startWorld = screenToWorld(event.clientX, event.clientY)
  selection.value = null
  pinnedPort.value = null
  clearMultiSelection()
  marqueeRect.value = { x1: startWorld.x, y1: startWorld.y, x2: startWorld.x, y2: startWorld.y }
  interaction.value = {
    kind: 'marquee',
    startClientX: event.clientX,
    startClientY: event.clientY,
    startWorld,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function startGroupDragInteraction(event) {
  if (!activeCanvas.value || !hasGroupSelection.value) return
  const nodeSet = new Set(multiSelection.value.nodeIds)
  const zoneSet = new Set(multiSelection.value.zoneIds)
  const nodes = activeCanvas.value.nodes
    .filter(n => nodeSet.has(n.id))
    .map(n => ({ id: n.id, originX: n.x, originY: n.y }))
  const zones = activeCanvas.value.zones
    .filter(z => zoneSet.has(z.id))
    .map(z => ({ id: z.id, originX: z.x, originY: z.y }))
  const anchor = nodes[0] || zones[0]
  if (!anchor) return
  interaction.value = {
    kind: 'drag-group',
    startClientX: event.clientX,
    startClientY: event.clientY,
    anchorOriginX: anchor.originX,
    anchorOriginY: anchor.originY,
    nodes,
    zones,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function toggleItemInMultiSelection(kind, id) {
  const nodeSet = new Set(multiSelection.value.nodeIds)
  const zoneSet = new Set(multiSelection.value.zoneIds)
  if (!nodeSet.size && !zoneSet.size && selection.value) {
    if (selection.value.kind === 'node') nodeSet.add(selection.value.id)
    else if (selection.value.kind === 'zone') zoneSet.add(selection.value.id)
  }
  if (kind === 'node') {
    if (nodeSet.has(id)) nodeSet.delete(id)
    else nodeSet.add(id)
  } else if (kind === 'zone') {
    if (zoneSet.has(id)) zoneSet.delete(id)
    else zoneSet.add(id)
  }
  const nextNodes = Array.from(nodeSet)
  const nextZones = Array.from(zoneSet)
  if (nextNodes.length + nextZones.length >= 2) {
    selection.value = null
    multiSelection.value = { nodeIds: nextNodes, zoneIds: nextZones }
  } else if (nextNodes.length === 1) {
    clearMultiSelection()
    selection.value = { kind: 'node', id: nextNodes[0] }
  } else if (nextZones.length === 1) {
    clearMultiSelection()
    selection.value = { kind: 'zone', id: nextZones[0] }
  } else {
    clearMultiSelection()
    selection.value = null
  }
}

function onGroupFramePointerDown(event) {
  if (!editMode.value || event.button !== 0) return
  cancelInlineRename()
  startGroupDragInteraction(event)
}

function onStagePointerDown(event) {
  if (event.button !== 0 && event.button !== 1) return
  stageRef.value?.focus({ preventScroll: true })
  cancelInlineRename()
  if (event.button === 0 && editMode.value && (boxSelectMode.value || event.shiftKey)) {
    startMarqueeInteraction(event)
    return
  }
  if (event.button === 0) {
    selection.value = null
    pinnedPort.value = null
    clearMultiSelection()
  }
  interaction.value = {
    kind: 'pan',
    startClientX: event.clientX,
    startClientY: event.clientY,
    originX: viewport.value.x,
    originY: viewport.value.y,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onNodePointerDown(event, node) {
  if (event.button !== 0) return
  if (inlineEdit.value?.kind === 'node' && inlineEdit.value.id === node.id) return
  cancelInlineRename()
  if (editMode.value && event.shiftKey) {
    toggleItemInMultiSelection('node', node.id)
    return
  }
  if (editMode.value && hasGroupSelection.value && multiSelection.value.nodeIds.includes(node.id)) {
    startGroupDragInteraction(event)
    return
  }
  clearMultiSelection()
  if (pinnedPort.value && pinnedPort.value.nodeId !== node.id && !isNodePathEndpoint(node.id)) {
    pinnedPort.value = null
  }
  selection.value = { kind: 'node', id: node.id }
  if (!editMode.value) {
    revealInspectorUnlessAI()
    return
  }
  interaction.value = {
    kind: 'drag-node',
    nodeId: node.id,
    startClientX: event.clientX,
    startClientY: event.clientY,
    originX: node.x,
    originY: node.y,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onZonePointerDown(event, zone) {
  if (event.button !== 0) return
  if (inlineEdit.value?.kind === 'zone' && inlineEdit.value.id === zone.id) return
  cancelInlineRename()
  const fromHeader = Boolean(event.target.closest?.('.topo-zone-header'))
  // When in box-select mode (or holding Shift on zone body), allow starting marquee selection inside a zone
  if (editMode.value && !fromHeader && (boxSelectMode.value || event.shiftKey)) {
    startMarqueeInteraction(event)
    return
  }
  if (editMode.value && event.shiftKey && fromHeader) {
    toggleItemInMultiSelection('zone', zone.id)
    return
  }
  if (editMode.value && hasGroupSelection.value && multiSelection.value.zoneIds.includes(zone.id)) {
    startGroupDragInteraction(event)
    return
  }
  clearMultiSelection()
  selection.value = { kind: 'zone', id: zone.id }
  if (!editMode.value) {
    revealInspectorUnlessAI()
    return
  }
  // Dragging a zone (header or body) moves all contained nodes together; hold Alt to move only the zone frame
  const containedNodes = []
  if (!event.altKey && activeCanvas.value) {
    for (const n of activeCanvas.value.nodes) {
      const dims = getNodeDimensions(n)
      const cx = n.x + dims.width / 2
      const cy = n.y + dims.height / 2
      if (cx >= zone.x && cx <= zone.x + zone.width && cy >= zone.y && cy <= zone.y + zone.height) {
        containedNodes.push({ id: n.id, originX: n.x, originY: n.y })
      }
    }
  }
  interaction.value = {
    kind: 'drag-zone',
    zoneId: zone.id,
    startClientX: event.clientX,
    startClientY: event.clientY,
    originX: zone.x,
    originY: zone.y,
    containedNodes,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onZoneResizePointerDown(event, zone) {
  if (!editMode.value || event.button !== 0) return
  selection.value = { kind: 'zone', id: zone.id }
  interaction.value = {
    kind: 'resize-zone',
    zoneId: zone.id,
    startClientX: event.clientX,
    startClientY: event.clientY,
    originW: zone.width,
    originH: zone.height,
    moved: false
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onPortPointerDown(event, node, port) {
  if (!editMode.value || event.button !== 0) return
  const start = getPortPosition(node, port)
  interaction.value = {
    kind: 'connect',
    sourceNodeId: node.id,
    sourcePort: port,
    sourceInterfaceId: '',
    start,
    current: { ...start },
    targetPort: null
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onInterfacePortPointerDown(event, node, iface) {
  if (event.button !== 0) return
  if (!editMode.value) {
    togglePinPort(node, iface)
    return
  }
  const start = getInterfacePortPosition(node, iface.id, 'bottom') || getPortPosition(node, 'bottom')
  interaction.value = {
    kind: 'connect',
    sourceNodeId: node.id,
    sourcePort: 'bottom',
    sourceInterfaceId: iface.id,
    iface,
    startClientX: event.clientX,
    startClientY: event.clientY,
    moved: false,
    start,
    current: { ...start },
    targetPort: 'top'
  }
  window.addEventListener('pointermove', onWindowPointerMove)
  window.addEventListener('pointerup', onWindowPointerUp)
}

function onInterfacePortEnter(node, iface) {
  if (interaction.value?.kind === 'connect' && interaction.value.sourceNodeId !== node.id) {
    hoverTargetIface.value = { nodeId: node.id, portId: iface.id }
    hoverTargetNodeId.value = node.id
    return
  }
  if (showAllEdges.value && !pinnedPort.value) {
    const mapping = getPortMapping(node.id, iface.id)
    hoveredEdgeId.value = mapping ? mapping.edge.id : null
  }
}

function onInterfacePortLeave(nodeId, portId) {
  if (hoverTargetIface.value?.nodeId === nodeId && hoverTargetIface.value?.portId === portId) {
    hoverTargetIface.value = null
  }
  if (!pinnedPort.value) {
    hoveredEdgeId.value = null
  }
}

function onNodePointerEnter(nodeId) {
  if (interaction.value?.kind === 'connect' && interaction.value.sourceNodeId !== nodeId) {
    hoverTargetNodeId.value = nodeId
  }
}

function onNodePointerLeave(nodeId) {
  if (hoverTargetNodeId.value === nodeId) {
    hoverTargetNodeId.value = null
  }
}

function onPortPointerEnter(nodeId, port) {
  if (interaction.value?.kind === 'connect' && interaction.value.sourceNodeId !== nodeId) {
    hoverTargetPort.value = { nodeId, port }
    interaction.value.targetPort = port
  }
}

function onPortPointerLeave(nodeId, port) {
  if (hoverTargetPort.value?.nodeId === nodeId && hoverTargetPort.value?.port === port) {
    hoverTargetPort.value = null
    if (interaction.value?.kind === 'connect') {
      interaction.value.targetPort = null
    }
  }
}

function findTargetNodeAtPoint(point, excludeId, padding = 14) {
  if (!activeCanvas.value) return null
  for (let i = activeCanvas.value.nodes.length - 1; i >= 0; i--) {
    const node = activeCanvas.value.nodes[i]
    if (node.id === excludeId) continue
    const dims = getNodeDimensions(node)
    if (
      point.x >= node.x - padding &&
      point.x <= node.x + dims.width + padding &&
      point.y >= node.y - padding &&
      point.y <= node.y + dims.height + padding
    ) {
      return node
    }
  }
  return null
}

function findClosestPort(node, point) {
  let best = 'left'
  let minDist = Infinity
  for (const port of PORTS) {
    const pos = getPortPosition(node, port)
    const dist = Math.hypot(pos.x - point.x, pos.y - point.y)
    if (dist < minDist) {
      minDist = dist
      best = port
    }
  }
  return best
}

function applyAlignmentSnap(node, rawX, rawY) {
  guides.value = { x: null, y: null }
  if (!activeCanvas.value) return { x: rawX, y: rawY }
  const threshold = 7
  const dims = getNodeDimensions(node)
  const cx = rawX + dims.width / 2
  const cy = rawY + dims.height / 2
  let finalX = rawX
  let finalY = rawY

  for (const other of activeCanvas.value.nodes) {
    if (other.id === node.id) continue
    const od = getNodeDimensions(other)
    const ocx = other.x + od.width / 2
    const ocy = other.y + od.height / 2
    if (guides.value.x === null && Math.abs(cx - ocx) <= threshold) {
      finalX = ocx - dims.width / 2
      guides.value.x = ocx
    }
    if (guides.value.y === null && Math.abs(cy - ocy) <= threshold) {
      finalY = ocy - dims.height / 2
      guides.value.y = ocy
    }
  }
  return { x: finalX, y: finalY }
}

function onWindowPointerMove(event) {
  const state = interaction.value
  if (!state || !activeCanvas.value) return

  if (state.kind === 'pan') {
    const pdx = event.clientX - state.startClientX
    const pdy = event.clientY - state.startClientY
    if (Math.abs(pdx) > 3 || Math.abs(pdy) > 3) state.moved = true
    activeCanvas.value.viewport.x = Math.round((state.originX + pdx) * 10) / 10
    activeCanvas.value.viewport.y = Math.round((state.originY + pdy) * 10) / 10
    return
  }

  if (state.kind === 'marquee') {
    if (Math.abs(event.clientX - state.startClientX) > 4 || Math.abs(event.clientY - state.startClientY) > 4) {
      state.moved = true
    }
    const worldPt = screenToWorld(event.clientX, event.clientY)
    marqueeRect.value = {
      x1: state.startWorld.x,
      y1: state.startWorld.y,
      x2: worldPt.x,
      y2: worldPt.y
    }
    if (state.moved) {
      multiSelection.value = computeMarqueeSelection(activeCanvas.value, marqueeRect.value)
    }
    return
  }

  const dx = (event.clientX - state.startClientX) / viewport.value.zoom
  const dy = (event.clientY - state.startClientY) / viewport.value.zoom

  if (state.kind === 'drag-group') {
    const snappedAnchorX = snapValue(state.anchorOriginX + dx, snapToGrid.value)
    const snappedAnchorY = snapValue(state.anchorOriginY + dy, snapToGrid.value)
    const deltaX = snappedAnchorX - state.anchorOriginX
    const deltaY = snappedAnchorY - state.anchorOriginY
    if (Math.abs(dx) > 2 || Math.abs(dy) > 2 || deltaX !== 0 || deltaY !== 0) state.moved = true
    for (const item of state.nodes) {
      const n = activeCanvas.value.nodes.find(node => node.id === item.id)
      if (n) {
        n.x = Math.round((item.originX + deltaX) * 10) / 10
        n.y = Math.round((item.originY + deltaY) * 10) / 10
      }
    }
    for (const item of state.zones) {
      const z = activeCanvas.value.zones.find(zone => zone.id === item.id)
      if (z) {
        z.x = Math.round((item.originX + deltaX) * 10) / 10
        z.y = Math.round((item.originY + deltaY) * 10) / 10
      }
    }
    return
  }

  if (state.kind === 'drag-node') {
    const node = activeCanvas.value.nodes.find(n => n.id === state.nodeId)
    if (!node) return
    const rawX = snapValue(state.originX + dx, snapToGrid.value)
    const rawY = snapValue(state.originY + dy, snapToGrid.value)
    const aligned = applyAlignmentSnap(node, rawX, rawY)
    if (Math.abs(dx) > 2 || Math.abs(dy) > 2 || aligned.x !== state.originX || aligned.y !== state.originY) {
      state.moved = true
    }
    node.x = aligned.x
    node.y = aligned.y
    return
  }

  if (state.kind === 'drag-zone') {
    const zone = activeCanvas.value.zones.find(z => z.id === state.zoneId)
    if (!zone) return
    const nextX = snapValue(state.originX + dx, snapToGrid.value)
    const nextY = snapValue(state.originY + dy, snapToGrid.value)
    const deltaX = nextX - state.originX
    const deltaY = nextY - state.originY
    if (Math.abs(dx) > 2 || Math.abs(dy) > 2 || deltaX !== 0 || deltaY !== 0) state.moved = true
    zone.x = nextX
    zone.y = nextY
    for (const item of state.containedNodes) {
      const n = activeCanvas.value.nodes.find(node => node.id === item.id)
      if (n) {
        n.x = Math.round((item.originX + deltaX) * 10) / 10
        n.y = Math.round((item.originY + deltaY) * 10) / 10
      }
    }
    return
  }

  if (state.kind === 'resize-zone') {
    const zone = activeCanvas.value.zones.find(z => z.id === state.zoneId)
    if (!zone) return
    const nextW = Math.max(160, snapValue(state.originW + dx, snapToGrid.value))
    const nextH = Math.max(110, snapValue(state.originH + dy, snapToGrid.value))
    if (Math.abs(dx) > 2 || Math.abs(dy) > 2 || nextW !== state.originW || nextH !== state.originH) {
      state.moved = true
    }
    zone.width = nextW
    zone.height = nextH
    return
  }

  if (state.kind === 'connect') {
    if (!state.moved && state.startClientX !== undefined) {
      if (Math.hypot(event.clientX - state.startClientX, event.clientY - state.startClientY) < 6) {
        return
      }
      state.moved = true
    }
    const worldPt = screenToWorld(event.clientX, event.clientY)
    // Dynamically flip source interface departure side (top vs bottom) so draft preview never loops unnecessarily
    if (state.sourceInterfaceId) {
      const srcNode = activeCanvas.value.nodes.find(n => n.id === state.sourceNodeId)
      if (srcNode) {
        const srcDims = getNodeDimensions(srcNode)
        const srcSide = worldPt.y < srcNode.y + srcDims.height / 2 - 20 ? 'top' : 'bottom'
        const srcPos = getInterfacePortPosition(srcNode, state.sourceInterfaceId, srcSide)
        if (srcPos) {
          state.sourcePort = srcSide
          state.start = srcPos
        }
      }
    }
    const hitNode = findTargetNodeAtPoint(worldPt, state.sourceNodeId)
    hoverTargetNodeId.value = hitNode ? hitNode.id : null
    // Geometric interface port hit-testing (supports fast drag & touch devices where pointerenter doesn't fire)
    const geomIface = hitNode ? findInterfaceAtWorldPoint(hitNode, worldPt) : null
    const effectiveTargetIface = hoverTargetIface.value || (geomIface ? { nodeId: hitNode.id, portId: geomIface.id } : null)
    state.resolvedTargetIface = effectiveTargetIface
    if (effectiveTargetIface) {
      const targetNode = activeCanvas.value.nodes.find(n => n.id === effectiveTargetIface.nodeId)
      if (targetNode) {
        const srcNode = activeCanvas.value.nodes.find(n => n.id === state.sourceNodeId)
        const side = srcNode && srcNode.y <= targetNode.y ? 'top' : 'bottom'
        const pos = getInterfacePortPosition(targetNode, effectiveTargetIface.portId, side)
        if (pos) {
          state.targetPort = side
          state.current = pos
          return
        }
      }
    }
    if (hoverTargetPort.value) {
      const targetNode = activeCanvas.value.nodes.find(n => n.id === hoverTargetPort.value.nodeId)
      if (targetNode) {
        state.current = getPortPosition(targetNode, hoverTargetPort.value.port)
        return
      }
    }
    if (hitNode) {
      const closestPort = findClosestPort(hitNode, worldPt)
      state.targetPort = closestPort
      state.current = getPortPosition(hitNode, closestPort)
      return
    }
    state.targetPort = null
    state.current = worldPt
  }
}

function onWindowPointerUp() {
  const state = interaction.value
  window.removeEventListener('pointermove', onWindowPointerMove)
  window.removeEventListener('pointerup', onWindowPointerUp)
  guides.value = { x: null, y: null }

  if (!state || !activeCanvas.value) {
    interaction.value = null
    return
  }

  if (state.kind === 'marquee') {
    const finalSel = state.moved && marqueeRect.value
      ? computeMarqueeSelection(activeCanvas.value, marqueeRect.value)
      : { nodeIds: [], zoneIds: [] }
    marqueeRect.value = null
    const total = finalSel.nodeIds.length + finalSel.zoneIds.length
    if (total >= 2) {
      selection.value = null
      multiSelection.value = finalSel
    } else if (finalSel.nodeIds.length === 1) {
      clearMultiSelection()
      selection.value = { kind: 'node', id: finalSel.nodeIds[0] }
      revealInspectorUnlessAI()
    } else if (finalSel.zoneIds.length === 1) {
      clearMultiSelection()
      selection.value = { kind: 'zone', id: finalSel.zoneIds[0] }
      revealInspectorUnlessAI()
    } else {
      clearMultiSelection()
      selection.value = null
    }
  } else if (state.kind === 'pan' && !state.moved && isCompactLayout.value) {
    inspectorOpen.value = false
    aiPanelOpen.value = false
    paletteCollapsed.value = true
  } else if ((state.kind === 'drag-node' || state.kind === 'drag-zone' || state.kind === 'drag-group' || state.kind === 'resize-zone') && state.moved) {
    pushHistory(true)
  } else if ((state.kind === 'drag-node' || state.kind === 'drag-zone') && !state.moved) {
    revealInspectorUnlessAI()
  } else if (state.kind === 'connect') {
    if (state.sourceInterfaceId && !state.moved) {
      const srcNode = activeCanvas.value.nodes.find(n => n.id === state.sourceNodeId)
      if (srcNode && state.iface) {
        togglePinPort(srcNode, state.iface)
      }
      hoverTargetNodeId.value = null
      hoverTargetPort.value = null
      hoverTargetIface.value = null
      interaction.value = null
      return
    }
    const geometricHit = findTargetNodeAtPoint(state.current, state.sourceNodeId)
    const resolvedIface = hoverTargetIface.value || state.resolvedTargetIface || null
    const targetId = resolvedIface?.nodeId || hoverTargetPort.value?.nodeId || geometricHit?.id || hoverTargetNodeId.value
    if (targetId && targetId !== state.sourceNodeId) {
      const targetNode = activeCanvas.value.nodes.find(n => n.id === targetId)
      if (targetNode) {
        const srcNode = activeCanvas.value.nodes.find(n => n.id === state.sourceNodeId)
        const srcIfaceId = state.sourceInterfaceId || ''
        const dstIfaceId = resolvedIface?.nodeId === targetId ? resolvedIface.portId : ''
        // Remove previous physical link if reusing a specific interface port
        if (srcIfaceId) {
          activeCanvas.value.edges = activeCanvas.value.edges.filter(
            e => !(e.source === state.sourceNodeId && e.source_interface_id === srcIfaceId) &&
                 !(e.target === state.sourceNodeId && e.target_interface_id === srcIfaceId)
          )
        }
        if (dstIfaceId) {
          activeCanvas.value.edges = activeCanvas.value.edges.filter(
            e => !(e.source === targetId && e.source_interface_id === dstIfaceId) &&
                 !(e.target === targetId && e.target_interface_id === dstIfaceId)
          )
        }
        const targetPort = hoverTargetPort.value?.port || state.targetPort || findClosestPort(targetNode, state.current)
        const srcIfaceObj = (srcNode?.ports || []).find(p => p.id === srcIfaceId)
        const dstIfaceObj = (targetNode.ports || []).find(p => p.id === dstIfaceId)
        let autoLabel = ''
        if (srcIfaceObj && dstIfaceObj) autoLabel = `${srcIfaceObj.name}→${dstIfaceObj.name}`
        else if (srcIfaceObj) autoLabel = `${srcIfaceObj.name}→${targetNode.name}`
        else if (dstIfaceObj) autoLabel = `${srcNode?.name || ''}→${dstIfaceObj.name}`
        const edge = {
          id: createTopologyId('edge'),
          source: state.sourceNodeId,
          source_port: state.sourcePort,
          source_interface_id: srcIfaceId,
          target: targetId,
          target_port: targetPort,
          target_interface_id: dstIfaceId,
          label: autoLabel.slice(0, 48),
          style: 'orthogonal',
          dashed: false,
          animated: false,
          color: srcNode?.color || 'brand'
        }
        activeCanvas.value.edges.push(edge)
        selection.value = { kind: 'edge', id: edge.id }
        if (srcIfaceId) {
          pinnedPort.value = { nodeId: state.sourceNodeId, portId: srcIfaceId, edgeId: edge.id }
        }
        revealInspectorUnlessAI()
        pushHistory(true)
      }
    }
  }

  hoverTargetNodeId.value = null
  hoverTargetPort.value = null
  hoverTargetIface.value = null
  interaction.value = null
}

function onStageWheel(event) {
  if (!activeCanvas.value || !stageRef.value) return
  const rect = stageRef.value.getBoundingClientRect()
  const mouseX = event.clientX - rect.left
  const mouseY = event.clientY - rect.top
  const oldZoom = viewport.value.zoom
  const factor = event.deltaY < 0 ? 1.1 : 0.91
  const nextZoom = Math.max(0.25, Math.min(2.5, Math.round(oldZoom * factor * 100) / 100))
  if (nextZoom === oldZoom) return
  const worldX = (mouseX - viewport.value.x) / oldZoom
  const worldY = (mouseY - viewport.value.y) / oldZoom
  activeCanvas.value.viewport.zoom = nextZoom
  activeCanvas.value.viewport.x = Math.round((mouseX - worldX * nextZoom) * 10) / 10
  activeCanvas.value.viewport.y = Math.round((mouseY - worldY * nextZoom) * 10) / 10
}

function zoomBy(delta) {
  if (!activeCanvas.value || !stageRef.value) return
  const rect = stageRef.value.getBoundingClientRect()
  const cx = rect.width / 2
  const cy = rect.height / 2
  const oldZoom = viewport.value.zoom
  const nextZoom = Math.max(0.25, Math.min(2.5, Math.round((oldZoom + delta) * 100) / 100))
  const worldX = (cx - viewport.value.x) / oldZoom
  const worldY = (cy - viewport.value.y) / oldZoom
  activeCanvas.value.viewport.zoom = nextZoom
  activeCanvas.value.viewport.x = Math.round((cx - worldX * nextZoom) * 10) / 10
  activeCanvas.value.viewport.y = Math.round((cy - worldY * nextZoom) * 10) / 10
}

function resetZoom() {
  if (!activeCanvas.value) return
  activeCanvas.value.viewport.zoom = 1
}

function fitToScreen() {
  if (!activeCanvas.value || !stageRef.value) return
  const rect = stageRef.value.getBoundingClientRect()
  activeCanvas.value.viewport = computeFitViewport(activeCanvas.value, rect.width, rect.height)
}

function selectEdge(id) {
  cancelInlineRename()
  selection.value = { kind: 'edge', id }
  revealInspectorUnlessAI()
}

function focusNodeById(nodeId, keepPinned = false) {
  if (!activeCanvas.value || !stageRef.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === nodeId)
  if (!node) return
  if (!keepPinned) {
    selection.value = { kind: 'node', id: node.id }
  }
  const rect = stageRef.value.getBoundingClientRect()
  const dims = getNodeDimensions(node)
  const cx = node.x + dims.width / 2
  const cy = node.y + dims.height / 2
  activeCanvas.value.viewport.x = Math.round((rect.width / 2 - cx * viewport.value.zoom) * 10) / 10
  activeCanvas.value.viewport.y = Math.round((rect.height / 2 - cy * viewport.value.zoom) * 10) / 10
}

// ==================== Inline Rename ====================

async function startInlineRename(kind, id, currentValue) {
  if (!editMode.value) return
  inlineEdit.value = { kind, id, value: currentValue || '' }
  await nextTick()
  const el = Array.isArray(inlineInputRef.value) ? inlineInputRef.value[0] : inlineInputRef.value
  el?.focus()
  el?.select()
}

function commitInlineRename() {
  if (!inlineEdit.value || !activeCanvas.value) return
  const { kind, id, value } = inlineEdit.value
  const trimmed = value.trim()
  if (trimmed) {
    if (kind === 'node') {
      const node = activeCanvas.value.nodes.find(n => n.id === id)
      if (node && node.name !== trimmed) {
        node.name = trimmed
        pushHistory(true)
      }
    } else if (kind === 'zone') {
      const zone = activeCanvas.value.zones.find(z => z.id === id)
      if (zone && zone.title !== trimmed) {
        zone.title = trimmed
        pushHistory(true)
      }
    }
  }
  inlineEdit.value = null
}

function cancelInlineRename() {
  inlineEdit.value = null
}

// ==================== Inspector Mutations ====================

function updateSelectedNode(patch, commit = false) {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  if (!node) return
  Object.assign(node, patch)
  if (commit) pushHistory(true)
  else syncDirtyState()
}

function updateSelectedEdge(patch, commit = false) {
  if (selection.value?.kind !== 'edge' || !activeCanvas.value) return
  const edge = activeCanvas.value.edges.find(e => e.id === selection.value.id)
  if (!edge) return
  if (patch.source_interface_id) {
    activeCanvas.value.edges = activeCanvas.value.edges.filter(
      e => e.id === edge.id || (
        !(e.source === edge.source && e.source_interface_id === patch.source_interface_id) &&
        !(e.target === edge.source && e.target_interface_id === patch.source_interface_id)
      )
    )
  }
  if (patch.target_interface_id) {
    activeCanvas.value.edges = activeCanvas.value.edges.filter(
      e => e.id === edge.id || (
        !(e.source === edge.target && e.source_interface_id === patch.target_interface_id) &&
        !(e.target === edge.target && e.target_interface_id === patch.target_interface_id)
      )
    )
  }
  Object.assign(edge, patch)
  if (commit) pushHistory(true)
  else syncDirtyState()
}

function updateSelectedZone(patch, commit = false) {
  if (selection.value?.kind !== 'zone' || !activeCanvas.value) return
  const zone = activeCanvas.value.zones.find(z => z.id === selection.value.id)
  if (!zone) return
  Object.assign(zone, patch)
  if (commit) pushHistory(true)
  else syncDirtyState()
}

function updateActiveCanvasMeta(patch, commit = false) {
  if (!activeCanvas.value) return
  Object.assign(activeCanvas.value, patch)
  if (commit) pushHistory(true)
  else syncDirtyState()
}

function onIconPicked(iconPath) {
  updateSelectedNode({ icon: iconPath }, true)
}

function duplicateSelectedNode() {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const src = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  if (!src) return
  const copy = {
    ...src,
    id: createTopologyId('node'),
    name: `${src.name} 副本`.slice(0, 64),
    x: src.x + 36,
    y: src.y + 36,
    ports: Array.isArray(src.ports) ? src.ports.map(p => ({ ...p, id: createTopologyId('port') })) : []
  }
  activeCanvas.value.nodes.push(copy)
  selection.value = { kind: 'node', id: copy.id }
  pushHistory(true)
}

function resizeSelectedNodePorts(nextCount) {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  if (!node) return
  const { ports, removedIds } = resizeNodePorts(node, nextCount)
  node.ports = ports
  if (removedIds.length) {
    const removedSet = new Set(removedIds)
    activeCanvas.value.edges = activeCanvas.value.edges.filter(e =>
      !(e.source === node.id && removedSet.has(e.source_interface_id)) &&
      !(e.target === node.id && removedSet.has(e.target_interface_id))
    )
  }
  pushHistory(true)
}

function resetSelectedNodeDefaultPorts() {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  if (!node) return
  const preset = createDefaultPorts(node.type)
  if (!preset.length) return
  node.ports = preset
  activeCanvas.value.edges = activeCanvas.value.edges.filter(e =>
    !(e.source === node.id && e.source_interface_id) &&
    !(e.target === node.id && e.target_interface_id)
  )
  pushHistory(true)
}

function updateSelectedNodePort({ portId, patch, commit }) {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const node = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  const port = (node?.ports || []).find(p => p.id === portId)
  if (!port) return
  Object.assign(port, patch)
  if (commit) pushHistory(true)
  else syncDirtyState()
}

function connectSelectedNodePort({ portId, targetNodeId, targetPortId }) {
  if (selection.value?.kind !== 'node' || !activeCanvas.value) return
  const srcNode = activeCanvas.value.nodes.find(n => n.id === selection.value.id)
  const srcPortObj = (srcNode?.ports || []).find(p => p.id === portId)
  if (!srcNode || !srcPortObj) return

  // Disconnect existing edge on this local port
  activeCanvas.value.edges = activeCanvas.value.edges.filter(
    e => !(e.source === srcNode.id && e.source_interface_id === portId) &&
         !(e.target === srcNode.id && e.target_interface_id === portId)
  )

  if (targetNodeId && targetNodeId !== srcNode.id) {
    const targetNode = activeCanvas.value.nodes.find(n => n.id === targetNodeId)
    if (targetNode) {
      // If connecting to a specific remote port, free that remote port first
      if (targetPortId) {
        activeCanvas.value.edges = activeCanvas.value.edges.filter(
          e => !(e.source === targetNode.id && e.source_interface_id === targetPortId) &&
               !(e.target === targetNode.id && e.target_interface_id === targetPortId)
        )
      }
      const dstPortObj = (targetNode.ports || []).find(p => p.id === targetPortId) || null
      const srcAbove = srcNode.y <= targetNode.y
      const label = dstPortObj
        ? `${srcPortObj.name}→${dstPortObj.name}${srcPortObj.rate ? ` · ${srcPortObj.rate}` : ''}`
        : `${srcPortObj.name}→${targetNode.name}`
      const createdEdge = {
        id: createTopologyId('edge'),
        source: srcNode.id,
        source_port: srcAbove ? 'bottom' : 'top',
        source_interface_id: portId,
        target: targetNode.id,
        target_port: srcAbove ? 'top' : 'bottom',
        target_interface_id: dstPortObj ? dstPortObj.id : '',
        label: label.slice(0, 48),
        style: 'orthogonal',
        dashed: false,
        animated: false,
        color: srcNode.color || 'brand'
      }
      activeCanvas.value.edges.push(createdEdge)
      pinnedPort.value = { nodeId: srcNode.id, portId, edgeId: createdEdge.id }
    }
  } else if (pinnedPort.value?.nodeId === srcNode.id && pinnedPort.value?.portId === portId) {
    pinnedPort.value = { nodeId: srcNode.id, portId, edgeId: '' }
  }
  pushHistory(true)
}

function reverseSelectedEdge() {
  if (selection.value?.kind !== 'edge' || !activeCanvas.value) return
  const edge = activeCanvas.value.edges.find(e => e.id === selection.value.id)
  if (!edge) return
  const prevSource = edge.source
  const prevSourcePort = edge.source_port
  const prevSourceIface = edge.source_interface_id || ''
  edge.source = edge.target
  edge.source_port = edge.target_port
  edge.source_interface_id = edge.target_interface_id || ''
  edge.target = prevSource
  edge.target_port = prevSourcePort
  edge.target_interface_id = prevSourceIface
  pushHistory(true)
}

function deleteSelected() {
  if (!selection.value || !activeCanvas.value) return
  const { kind, id } = selection.value
  if (kind === 'node') {
    activeCanvas.value.nodes = activeCanvas.value.nodes.filter(n => n.id !== id)
    activeCanvas.value.edges = activeCanvas.value.edges.filter(e => e.source !== id && e.target !== id)
  } else if (kind === 'edge') {
    activeCanvas.value.edges = activeCanvas.value.edges.filter(e => e.id !== id)
  } else if (kind === 'zone') {
    activeCanvas.value.zones = activeCanvas.value.zones.filter(z => z.id !== id)
  }
  selection.value = null
  pushHistory(true)
}

function deleteMultiSelection() {
  if (!activeCanvas.value || !hasGroupSelection.value) return
  const nodeSet = new Set(multiSelection.value.nodeIds)
  const zoneSet = new Set(multiSelection.value.zoneIds)
  activeCanvas.value.nodes = activeCanvas.value.nodes.filter(n => !nodeSet.has(n.id))
  activeCanvas.value.edges = activeCanvas.value.edges.filter(e => !nodeSet.has(e.source) && !nodeSet.has(e.target))
  activeCanvas.value.zones = activeCanvas.value.zones.filter(z => !zoneSet.has(z.id))
  clearMultiSelection()
  selection.value = null
  pushHistory(true)
}

function wrapMultiSelectionInZone() {
  if (!activeCanvas.value || !multiSelection.value.nodeIds.length) return
  const bounds = computeSelectionBounds(activeCanvas.value, multiSelection.value.nodeIds, [])
  if (!bounds) return
  const padX = 36
  const padTop = 54
  const padBottom = 34
  const zone = {
    id: createTopologyId('zone'),
    title: '新区域分组',
    x: snapValue(bounds.x - padX, snapToGrid.value),
    y: snapValue(bounds.y - padTop, snapToGrid.value),
    width: Math.max(180, snapValue(bounds.width + padX * 2, snapToGrid.value)),
    height: Math.max(120, snapValue(bounds.height + padTop + padBottom, snapToGrid.value)),
    color: 'brand'
  }
  activeCanvas.value.zones.push(zone)
  clearMultiSelection()
  selection.value = { kind: 'zone', id: zone.id }
  revealInspectorUnlessAI()
  pushHistory(true)
  toast.success('已创建区域分组框包裹选中设备，拖动区域框即可整体移动')
}

// ==================== Multi-Canvas Management ====================

function openNewCanvasModal() {
  if (canvases.value.length >= 32) {
    toast.warn('最多支持创建 32 张拓扑画布')
    return
  }
  newCanvasForm.value = {
    name: `网络方案 ${canvases.value.length + 1}`,
    description: '',
    template: 'empty'
  }
  newCanvasDialogRef.value?.showModal()
  nextTick(() => {
    newCanvasNameInputRef.value?.focus()
    newCanvasNameInputRef.value?.select()
  })
}

function closeNewCanvasModal() {
  newCanvasDialogRef.value?.close()
}

function createCanvasFromModal() {
  const name = newCanvasForm.value.name.trim()
  if (!name) return
  const desc = newCanvasForm.value.description.trim()
  const next = newCanvasForm.value.template === 'home'
    ? createHomeTemplateCanvas(name)
    : createEmptyCanvas(name, desc)
  if (desc) next.description = desc
  canvases.value.push(next)
  activeCanvasId.value = next.id
  selection.value = null
  editMode.value = true
  resetHistoryForActiveCanvas()
  syncDirtyState()
  closeNewCanvasModal()
  nextTick(() => {
    if (next.nodes.length) fitToScreen()
  })
  toast.success(`已创建画布「${name}」`)
}

function duplicateActiveCanvas() {
  if (!activeCanvas.value) return
  if (canvases.value.length >= 32) {
    toast.warn('最多支持创建 32 张拓扑画布')
    return
  }
  const copy = duplicateCanvas(activeCanvas.value)
  canvases.value.push(copy)
  activeCanvasId.value = copy.id
  selection.value = null
  resetHistoryForActiveCanvas()
  syncDirtyState()
  toast.success(`已复制为「${copy.name}」`)
}

function deleteActiveCanvas() {
  if (!activeCanvas.value || canvases.value.length <= 1) return
  const target = activeCanvas.value
  if (!window.confirm(`确定删除拓扑画布「${target.name}」吗？保存后将永久移除。`)) return
  const idx = canvases.value.findIndex(c => c.id === target.id)
  canvases.value.splice(idx, 1)
  if (historyByCanvas.value[target.id]) {
    const rest = { ...historyByCanvas.value }
    delete rest[target.id]
    historyByCanvas.value = rest
  }
  activeCanvasId.value = canvases.value[Math.max(0, idx - 1)].id
  selection.value = null
  ensureHistoryForCanvas(activeCanvas.value)
  syncDirtyState()
  toast.info(`已移除画布「${target.name}」，请点击保存生效`)
}

function exportActiveCanvas() {
  if (!activeCanvas.value) return
  const json = exportCanvasToJSON(activeCanvas.value)
  const blob = new Blob([json], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  const safeName = (activeCanvas.value.name || 'topology').replace(/[\\/:*?"<>|]/g, '_')
  a.href = url
  a.download = `${safeName}.topology.json`
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
  toast.success('已导出当前拓扑 JSON')
}

function triggerImportFile() {
  importInputRef.value?.click()
}

async function onImportFileSelected(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  if (canvases.value.length >= 32) {
    toast.warn('最多支持 32 张拓扑画布，请先删除不需要的画布')
    return
  }
  try {
    const text = await file.text()
    const imported = parseImportedCanvasJSON(text)
    canvases.value.push(imported)
    activeCanvasId.value = imported.id
    selection.value = null
    resetHistoryForActiveCanvas()
    syncDirtyState()
    await nextTick()
    fitToScreen()
    toast.success(`已导入拓扑「${imported.name}」，请点击保存`)
  } catch (err) {
    toast.error(err.message || '导入失败')
  }
}

// ==================== Keyboard Shortcuts ====================

function isTextEntryTarget(target) {
  if (!target) return false
  if (target.isContentEditable) return true
  const tag = target.tagName
  if (tag === 'TEXTAREA') return true
  if (tag === 'INPUT') {
    const type = (target.type || 'text').toLowerCase()
    return !['button', 'checkbox', 'radio', 'range', 'color', 'file', 'submit', 'reset'].includes(type)
  }
  return false
}

function onKeydown(event) {
  const mod = event.metaKey || event.ctrlKey
  const key = (event.key || '').toLowerCase()
  if (mod && !event.altKey && (key === 's' || event.code === 'KeyS')) {
    event.preventDefault()
    saveDocument()
    return
  }
  if (isTextEntryTarget(event.target)) {
    if (event.key === 'Escape' && !event.target.closest?.('dialog')) {
      event.target.blur?.()
    }
    return
  }

  if (mod && !event.altKey && (key === 'z' || event.code === 'KeyZ')) {
    event.preventDefault()
    if (event.shiftKey) redo()
    else undo()
    return
  }
  if (mod && !event.shiftKey && !event.altKey && (key === 'y' || event.code === 'KeyY')) {
    event.preventDefault()
    redo()
    return
  }
  if (mod && !event.shiftKey && !event.altKey && (key === 'a' || event.code === 'KeyA')) {
    if (!editMode.value || !activeCanvas.value) return
    event.preventDefault()
    const nodeIds = activeCanvas.value.nodes.map(n => n.id)
    const zoneIds = activeCanvas.value.zones.map(z => z.id)
    if (nodeIds.length + zoneIds.length >= 2) {
      selection.value = null
      multiSelection.value = { nodeIds, zoneIds }
    }
    return
  }
  if (event.key === 'Escape') {
    if (interaction.value?.kind === 'connect' || interaction.value?.kind === 'marquee') {
      onWindowPointerUp()
    } else if (hasGroupSelection.value) {
      clearMultiSelection()
    } else if (boxSelectMode.value) {
      boxSelectMode.value = false
    } else if (pinnedPort.value) {
      pinnedPort.value = null
    } else {
      selection.value = null
    }
    return
  }
  if (!editMode.value) return

  if (hasGroupSelection.value) {
    if (event.key === 'Delete' || event.key === 'Backspace') {
      event.preventDefault()
      deleteMultiSelection()
      return
    }
    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key)) {
      event.preventDefault()
      const step = event.shiftKey ? 20 : 4
      const dx = event.key === 'ArrowLeft' ? -step : (event.key === 'ArrowRight' ? step : 0)
      const dy = event.key === 'ArrowUp' ? -step : (event.key === 'ArrowDown' ? step : 0)
      const nodeSet = new Set(multiSelection.value.nodeIds)
      const zoneSet = new Set(multiSelection.value.zoneIds)
      for (const n of activeCanvas.value?.nodes || []) {
        if (nodeSet.has(n.id)) {
          n.x += dx
          n.y += dy
        }
      }
      for (const z of activeCanvas.value?.zones || []) {
        if (zoneSet.has(z.id)) {
          z.x += dx
          z.y += dy
        }
      }
      pushHistory(true)
      return
    }
  }

  if (!selection.value) return

  if (event.key === 'Delete' || event.key === 'Backspace') {
    event.preventDefault()
    deleteSelected()
    return
  }
  if (selection.value.kind === 'node' && ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key)) {
    event.preventDefault()
    const step = event.shiftKey ? 20 : 4
    const node = activeCanvas.value?.nodes.find(n => n.id === selection.value.id)
    if (!node) return
    if (event.key === 'ArrowUp') node.y -= step
    if (event.key === 'ArrowDown') node.y += step
    if (event.key === 'ArrowLeft') node.x -= step
    if (event.key === 'ArrowRight') node.x += step
    pushHistory(true)
  }
}

function onBeforeUnload(event) {
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}

onBeforeRouteLeave(() => {
  if (!dirty.value) return true
  return window.confirm('当前网络拓扑有尚未保存的更改，确定离开此页面吗？')
})

watch(() => activeCanvas.value?.name, () => {
  // Keep tab reactivity smooth
})

watch(paletteCollapsed, collapsed => {
  if (!collapsed && isCompactLayout.value) {
    inspectorOpen.value = false
    aiPanelOpen.value = false
  }
})

watch(inspectorOpen, open => {
  if (open) {
    aiPanelOpen.value = false
    if (isCompactLayout.value) {
      paletteCollapsed.value = true
    }
  }
})

watch(aiPanelOpen, open => {
  if (open) {
    inspectorOpen.value = false
    if (isCompactLayout.value) {
      paletteCollapsed.value = true
    }
  }
})

onMounted(() => {
  loadDocument()
  compactMedia?.addEventListener('change', onCompactChange)
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('beforeunload', onBeforeUnload)
})

onBeforeUnmount(() => {
  if (justSavedTimer) clearTimeout(justSavedTimer)
  compactMedia?.removeEventListener('change', onCompactChange)
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('beforeunload', onBeforeUnload)
  window.removeEventListener('pointermove', onWindowPointerMove)
  window.removeEventListener('pointerup', onWindowPointerUp)
})
</script>

<style scoped>
.topo-page {
  display: flex;
  flex-direction: column;
  height: calc(100dvh - var(--topbar-h) - 48px);
  min-height: 540px;
  border-radius: var(--radius-card);
  border: 1px solid var(--card-border);
  background: var(--card-bg);
  box-shadow: var(--shadow-card);
  overflow: hidden;
}

/* ==================== Top Toolbar ==================== */
.topo-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  background: var(--sidebar-bg);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.topo-toolbar-left {
  display: flex;
  align-items: center;
  min-width: 0;
  flex: 1;
}

.topo-canvas-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow-x: auto;
  padding-bottom: 2px;
  max-width: 100%;
}

.topo-canvas-tab {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 6px 11px;
  border-radius: var(--radius-sm);
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: var(--transition-smooth);
}

.topo-canvas-tab:hover {
  background: rgba(148, 163, 184, 0.12);
  color: var(--ink);
}

.topo-canvas-tab.active {
  background: rgba(99, 102, 241, 0.14);
  border-color: rgba(99, 102, 241, 0.35);
  color: var(--ink);
  font-weight: 600;
}

.topo-tab-icon {
  color: var(--brand-light);
  flex-shrink: 0;
}

.topo-tab-name {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topo-tab-count {
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--strip-bg);
  color: var(--faint);
}

.topo-canvas-tab.active .topo-tab-count {
  background: rgba(99, 102, 241, 0.2);
  color: var(--brand-light);
}

.topo-add-canvas-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 10px;
  border-radius: var(--radius-sm);
  border: 1px dashed var(--line);
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
  transition: var(--transition-smooth);
}

.topo-add-canvas-btn:hover {
  border-color: var(--brand);
  color: var(--brand-light);
  background: rgba(99, 102, 241, 0.08);
}

.topo-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  flex-wrap: wrap;
}

.topo-history-group {
  display: inline-flex;
  align-items: center;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  overflow: hidden;
}

.topo-history-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 9px;
  border: none;
  background: transparent;
  color: var(--ink-secondary);
  font-size: 12px;
  font-weight: 550;
  white-space: nowrap;
  transition: var(--transition-smooth);
}

.topo-history-btn:hover:not(:disabled) {
  background: rgba(99, 102, 241, 0.12);
  color: var(--ink);
}

.topo-history-btn:disabled {
  opacity: 0.38;
  cursor: not-allowed;
}

.topo-history-divider {
  width: 1px;
  height: 16px;
  background: var(--line);
}

.topo-ai-trigger {
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.16), rgba(168, 85, 247, 0.14));
  border: 1px solid rgba(99, 102, 241, 0.38);
  color: var(--ink);
  font-weight: 600;
}

.topo-ai-trigger:hover {
  background: linear-gradient(135deg, rgba(99, 102, 241, 0.25), rgba(168, 85, 247, 0.22));
  border-color: rgba(99, 102, 241, 0.58);
}

.topo-ai-trigger.active {
  background: linear-gradient(135deg, #6366f1, #8b5cf6);
  border-color: transparent;
  color: #ffffff;
  box-shadow: 0 4px 14px rgba(99, 102, 241, 0.32);
}

.btn-icon.active {
  border-color: rgba(99, 102, 241, 0.48);
  background: rgba(99, 102, 241, 0.14);
  color: var(--brand-light);
}

@media (max-width: 640px) {
  .topo-history-lbl {
    display: none;
  }
}

.topo-dirty-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: rgba(245, 158, 11, 0.14);
  border: 1px solid rgba(245, 158, 11, 0.32);
  color: var(--warn);
  font-size: 11.5px;
  font-weight: 600;
}

.topo-dirty-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--warn);
}

/* ==================== Workspace Layout ==================== */
.topo-workspace {
  flex: 1;
  display: flex;
  min-height: 0;
  position: relative;
}

/* ==================== Left Palette ==================== */
.topo-palette {
  width: 236px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  background: var(--card-bg);
  border-right: 1px solid var(--line);
  min-height: 0;
  z-index: 15;
  transition: width 0.2s ease;
}

.topo-palette.collapsed {
  width: 48px;
}

.topo-palette-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 12px 10px;
  border-bottom: 1px solid var(--line);
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
}

.topo-icon-btn {
  width: 28px;
  height: 28px;
  border-radius: var(--radius-sm);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
}

.topo-icon-btn:hover {
  background: rgba(148, 163, 184, 0.14);
  color: var(--ink);
}

.topo-palette-body {
  flex: 1;
  overflow-y: auto;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.topo-palette-tip {
  font-size: 11px;
  color: var(--faint);
  line-height: 1.45;
}

.topo-palette-group {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.topo-palette-group-title {
  font-size: 11px;
  font-weight: 700;
  color: var(--muted);
  letter-spacing: 0.2px;
}

.topo-palette-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.topo-palette-item {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 5px;
  padding: 9px 6px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  font-size: 11.5px;
  font-weight: 500;
  cursor: grab;
  transition: var(--transition-smooth);
}

.topo-palette-item:hover {
  border-color: var(--item-color, var(--brand));
  background: var(--card-hover-bg);
  transform: translateY(-1px);
}

.topo-palette-item:active {
  cursor: grabbing;
}

.topo-palette-zone {
  flex-direction: row;
  justify-content: flex-start;
  padding: 9px 11px;
  border-style: dashed;
  color: var(--brand-light);
}

.topo-palette-icon {
  color: var(--item-color, var(--brand));
  display: flex;
  align-items: center;
  justify-content: center;
}

.topo-palette-label {
  text-align: center;
  line-height: 1.25;
}

/* ==================== Canvas Stage ==================== */
.topo-stage {
  flex: 1;
  position: relative;
  overflow: hidden;
  background-color: var(--canvas);
  cursor: grab;
  user-select: none;
  touch-action: none;
  outline: none;
}

.topo-stage.show-grid {
  background-image: radial-gradient(circle, rgba(148, 163, 184, 0.24) 1px, transparent 1px);
  background-size: var(--grid-size, 20px) var(--grid-size, 20px);
  background-position: var(--grid-ox, 0px) var(--grid-oy, 0px);
}

.topo-stage.is-panning {
  cursor: grabbing;
}

.topo-stage.is-connecting,
.topo-stage.is-box-selecting {
  cursor: crosshair;
}

/* ==================== Marquee & Group Bounding Frame ==================== */
.topo-marquee {
  position: absolute;
  border: 1.5px solid var(--brand);
  background: rgba(99, 102, 241, 0.14);
  border-radius: 6px;
  box-shadow: inset 0 0 0 1px rgba(99, 102, 241, 0.28);
  pointer-events: none;
  z-index: 25;
}

.topo-group-frame {
  position: absolute;
  border: 1.5px dashed var(--brand-light);
  border-radius: 14px;
  background: rgba(99, 102, 241, 0.05);
  box-shadow: 0 0 0 1px rgba(99, 102, 241, 0.14);
  pointer-events: none;
  z-index: 15;
}

.topo-group-handle {
  position: absolute;
  top: -28px;
  left: 0;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 10px;
  border-radius: 999px;
  border: 1px solid rgba(99, 102, 241, 0.52);
  background: var(--popover-bg);
  color: var(--ink);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.25);
  pointer-events: auto;
  cursor: grab;
  transition: var(--transition-smooth);
}

.topo-group-handle:hover {
  border-color: var(--brand);
  color: var(--brand-light);
}

.topo-group-handle:active {
  cursor: grabbing;
}

.topo-trace-action.is-danger:hover {
  border-color: rgba(244, 63, 94, 0.55);
  background: rgba(244, 63, 94, 0.14);
  color: var(--bad);
}

.topo-world {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  transform-origin: 0 0;
  will-change: transform;
}

/* ==================== Zones ==================== */
.topo-zone {
  position: absolute;
  border-radius: 14px;
  border: 1.5px dashed var(--zone-border);
  background: var(--zone-soft);
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.topo-zone.selected {
  border-style: solid;
  border-color: var(--zone-color);
  box-shadow: 0 0 0 3px var(--zone-soft);
}

.topo-zone-header {
  display: inline-flex;
  align-items: center;
  padding: 5px 12px;
  margin: 8px 0 0 10px;
  border-radius: var(--radius-pill);
  background: var(--card-bg);
  border: 1px solid var(--zone-border);
  color: var(--zone-color);
  font-size: 11.5px;
  font-weight: 700;
  letter-spacing: 0.2px;
}

.topo-zone.editable .topo-zone-header {
  cursor: move;
}

.topo-zone-resize {
  position: absolute;
  right: 4px;
  bottom: 4px;
  width: 16px;
  height: 16px;
  cursor: nwse-resize;
  border-right: 2.5px solid var(--zone-color);
  border-bottom: 2.5px solid var(--zone-color);
  border-radius: 0 0 4px 0;
  opacity: 0.7;
}

.topo-zone-resize:hover {
  opacity: 1;
}

/* ==================== SVG Edges Layer ==================== */
.topo-svg-layer {
  position: absolute;
  top: 0;
  left: 0;
  width: 1px;
  height: 1px;
  overflow: visible;
  pointer-events: none;
}

.topo-guide-line {
  stroke: var(--brand-cyan);
  stroke-width: 1;
  stroke-dasharray: 5 5;
  opacity: 0.85;
}

.topo-edge-hit {
  fill: none;
  stroke: transparent;
  stroke-width: 16;
  pointer-events: stroke;
  cursor: pointer;
}

.topo-edge-path {
  fill: none;
  stroke: var(--edge-color, var(--brand));
  stroke-width: 2.25;
  stroke-linecap: round;
  stroke-linejoin: round;
  opacity: 0.85;
  transition: stroke-width 0.15s ease, opacity 0.15s ease;
}

.topo-edge-group:hover .topo-edge-path,
.topo-edge-path.selected,
.topo-edge-path.highlighted {
  stroke-width: 3.4;
  opacity: 1;
  filter: drop-shadow(0 0 7px var(--edge-color, var(--brand)));
}

.topo-edge-tracer {
  fill: none;
  stroke: #ffffff;
  stroke-width: 1.9;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-dasharray: 10 18;
  opacity: 0.92;
  pointer-events: none;
  animation: topo-edge-flow 0.95s linear infinite;
}

.theme-light .topo-edge-tracer {
  stroke: rgba(255, 255, 255, 0.96);
  stroke-width: 1.7;
}

.topo-edge-endpoint {
  fill: #ffffff;
  stroke: var(--edge-color, var(--brand));
  stroke-width: 2.4;
  filter: drop-shadow(0 0 6px var(--edge-color, var(--brand)));
  pointer-events: none;
}

.topo-edge-path.dimmed {
  opacity: 0.16;
}

.topo-edge-path.dashed {
  stroke-dasharray: 7 5;
}

.topo-edge-path.animated {
  stroke-dasharray: 8 6;
  animation: topo-edge-flow 1.1s linear infinite;
}

.topo-edge-draft {
  fill: none;
  stroke: var(--brand-cyan);
  stroke-width: 2.25;
  stroke-dasharray: 6 4;
}

@keyframes topo-edge-flow {
  from {
    stroke-dashoffset: 28;
  }
  to {
    stroke-dashoffset: 0;
  }
}

.topo-edge-label {
  position: absolute;
  transform: translate(-50%, -50%);
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--popover-bg);
  border: 1px solid var(--edge-color, var(--line));
  color: var(--ink);
  font-size: 10.5px;
  font-weight: 600;
  white-space: nowrap;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.22);
  cursor: pointer;
  z-index: 13;
  transition: transform 0.15s ease, box-shadow 0.15s ease, opacity 0.15s ease;
}

.topo-edge-label.dimmed {
  opacity: 0.2;
}

.topo-edge-label:hover,
.topo-edge-label.selected,
.topo-edge-label.highlighted {
  transform: translate(-50%, -50%) scale(1.06);
  box-shadow: 0 0 0 2px var(--edge-color, var(--brand));
  z-index: 14;
}

/* ==================== Equipment Nodes ==================== */
.topo-node {
  position: absolute;
  display: flex;
  flex-direction: column;
  border-radius: 13px;
  background: var(--card-bg);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border: 1px solid var(--card-border);
  box-shadow: var(--shadow-card), var(--inner-highlight);
  cursor: pointer;
  z-index: 8;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.topo-node.is-compact {
  border-radius: 11px;
}

.topo-node-main {
  position: relative;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 13px 10px 15px;
  min-height: 80px;
}

.topo-node.is-compact .topo-node-main {
  padding: 8px 10px 8px 12px;
  gap: 9px;
  min-height: 62px;
}

.topo-node-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.topo-node-vm-badge {
  font-family: var(--mono);
  font-size: 9.5px;
  font-weight: 700;
  padding: 0 5px;
  border-radius: 4px;
  background: rgba(168, 85, 247, 0.2);
  border: 1px solid rgba(168, 85, 247, 0.45);
  color: #c084fc;
  flex-shrink: 0;
}

.theme-light .topo-node-vm-badge {
  color: #7e22ce;
}

/* ==================== Node Interface Port Strip ==================== */
.topo-port-bar {
  display: grid;
  gap: 4px;
  padding: 7px 8px;
  border-top: 1px solid var(--line);
  background: var(--strip-bg);
  border-radius: 0 0 12px 12px;
}

.topo-port-slot {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  height: 34px;
  padding: 3px 4px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--muted);
  cursor: crosshair;
  transition: border-color 0.14s ease, background-color 0.14s ease, transform 0.14s ease, box-shadow 0.14s ease;
  min-width: 0;
}

.topo-port-slot:hover {
  border-color: var(--node-color);
  color: var(--ink);
  transform: translateY(-1px);
}

.topo-port-slot.linked {
  border-color: var(--slot-color, var(--node-color));
  background: var(--slot-soft, var(--node-soft));
  color: var(--ink);
}

.topo-port-slot.is-browse {
  cursor: pointer;
}

.topo-port-slot.highlighted,
.topo-port-slot.pinned,
.topo-port-slot.drop-target {
  border-color: var(--slot-color, var(--brand-cyan));
  box-shadow: 0 0 0 2.5px var(--slot-soft, rgba(6, 182, 212, 0.34));
  transform: translateY(-1px);
  z-index: 2;
}

.topo-port-slot.pinned {
  box-shadow: 0 0 0 2.5px var(--slot-color, var(--brand-cyan));
}

.topo-port-slot-top {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 3px;
  max-width: 100%;
}

.topo-port-slot.role-wan {
  border-top: 2px solid #f59e0b;
}

.topo-port-slot.role-lan {
  border-top: 2px solid #10b981;
}

.topo-port-role-tag {
  font-size: 7.5px;
  font-weight: 800;
  letter-spacing: 0.2px;
  line-height: 1;
}

.topo-port-slot.role-wan .topo-port-role-tag {
  color: #fbbf24;
}

.topo-port-slot.role-lan .topo-port-role-tag {
  color: #34d399;
}

.theme-light .topo-port-slot.role-wan .topo-port-role-tag {
  color: #b45309;
}

.theme-light .topo-port-slot.role-lan .topo-port-role-tag {
  color: #047857;
}

.topo-port-led {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--faint);
  opacity: 0.4;
  flex-shrink: 0;
}

.topo-port-slot.linked .topo-port-led {
  background: var(--slot-color, var(--node-color));
  opacity: 1;
  box-shadow: 0 0 6px var(--slot-color, var(--node-color));
}

.topo-port-lbl {
  font-size: 9px;
  font-weight: 700;
  line-height: 1;
  max-width: 100%;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topo-port-tooltip {
  position: absolute;
  top: 12px;
  left: 50%;
  transform: translateX(-50%);
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px 5px 12px;
  border-radius: var(--radius-pill);
  background: var(--popover-bg);
  border: 1px solid rgba(99, 102, 241, 0.48);
  box-shadow: var(--shadow-card);
  color: var(--ink);
  font-size: 11.5px;
  white-space: nowrap;
  max-width: calc(100% - 28px);
  overflow-x: auto;
  pointer-events: none;
  z-index: 24;
}

.topo-port-tooltip.is-interactive {
  pointer-events: auto;
}

.topo-trace-icon {
  color: var(--brand-light);
  flex-shrink: 0;
}

.topo-trace-action {
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--line);
  background: var(--strip-bg);
  color: var(--ink);
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
  flex-shrink: 0;
  transition: var(--transition-smooth);
}

.topo-trace-action:hover {
  border-color: var(--brand);
  background: rgba(99, 102, 241, 0.14);
  color: var(--brand-light);
}

.topo-trace-close {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: none;
  background: transparent;
  color: var(--muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
}

.topo-trace-close:hover {
  background: rgba(148, 163, 184, 0.2);
  color: var(--ink);
}

.topo-bar-pill-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 9px;
  border-radius: 7px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition: var(--transition-smooth);
}

.topo-bar-pill-btn:hover {
  background: rgba(148, 163, 184, 0.14);
  color: var(--ink);
}

.topo-bar-pill-btn.active {
  background: rgba(99, 102, 241, 0.18);
  border-color: rgba(99, 102, 241, 0.36);
  color: var(--brand-light);
}

.topo-port-tooltip code {
  color: var(--brand-cyan);
  font-weight: 700;
}

.theme-light .topo-port-tooltip code {
  color: #0e7490;
}

.topo-port-tooltip-muted {
  color: var(--muted);
  font-size: 11px;
}

.topo-node.editable {
  cursor: grab;
}

.topo-node.editable:active {
  cursor: grabbing;
}

.topo-node:hover {
  border-color: var(--node-border);
  box-shadow: var(--shadow-hover);
}

.topo-node.path-endpoint {
  border-color: var(--node-color);
  box-shadow: 0 0 0 2px var(--node-soft), var(--shadow-hover);
  z-index: 11;
}

.topo-node.selected {
  border-color: var(--node-color);
  box-shadow: 0 0 0 2px var(--node-soft), 0 12px 30px rgba(0, 0, 0, 0.32);
  z-index: 12;
}

.topo-node.connect-target {
  border-color: var(--brand-cyan);
  box-shadow: 0 0 0 3px rgba(6, 182, 212, 0.25);
}

.topo-node-accent {
  position: absolute;
  left: 0;
  top: 10px;
  bottom: 10px;
  width: 3.5px;
  border-radius: 0 3px 3px 0;
  background: var(--node-color);
}

.topo-node-icon {
  width: 38px;
  height: 38px;
  border-radius: 10px;
  background: var(--node-soft);
  border: 1px solid var(--node-border);
  color: var(--node-color);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.topo-node.is-compact .topo-node-icon {
  width: 32px;
  height: 32px;
  border-radius: 8px;
}

.topo-node-icon img {
  object-fit: contain;
}

.topo-node-content {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.topo-node-name {
  font-size: 13px;
  font-weight: 700;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.3;
}

.topo-node-sub {
  font-size: 11px;
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  line-height: 1.3;
}

.topo-node-ip {
  font-size: 10.5px;
  color: var(--node-color);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-top: 1px;
}

.topo-inline-input {
  width: 100%;
  padding: 2px 6px;
  border-radius: 5px;
  border: 1px solid var(--brand);
  background: var(--input-bg);
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 600;
}

/* ==================== Connection Ports ==================== */
.topo-port {
  position: absolute;
  width: 12px;
  height: 12px;
  border-radius: 50%;
  background: var(--popover-bg);
  border: 2px solid var(--node-color);
  opacity: 0;
  transform: translate(-50%, -50%) scale(0.8);
  transition: opacity 0.15s ease, transform 0.15s ease, background-color 0.15s ease;
  cursor: crosshair;
  z-index: 16;
}

.topo-node:hover .topo-port,
.topo-node.selected .topo-port,
.topo-stage.is-connecting .topo-port {
  opacity: 1;
  transform: translate(-50%, -50%) scale(1);
}

.topo-port:hover,
.topo-port.is-active {
  background: var(--node-color);
  transform: translate(-50%, -50%) scale(1.28);
}

.port-top { top: 0; left: 50%; }
.port-right { top: 50%; left: 100%; }
.port-bottom { top: 100%; left: 50%; }
.port-left { top: 50%; left: 0; }

/* ==================== Floating Canvas Controls ==================== */
.topo-floating-bar {
  position: absolute;
  left: 16px;
  bottom: 16px;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 5px;
  border-radius: 12px;
  background: var(--popover-bg);
  border: 1px solid var(--popover-border);
  box-shadow: var(--shadow-card);
  z-index: 25;
}

.topo-bar-btn {
  width: 32px;
  height: 32px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--muted);
  transition: var(--transition-smooth);
}

.topo-bar-btn:hover:not(:disabled) {
  background: rgba(148, 163, 184, 0.14);
  color: var(--ink);
}

.topo-bar-btn.active {
  background: rgba(99, 102, 241, 0.18);
  color: var(--brand-light);
}

.topo-bar-btn:disabled {
  opacity: 0.35;
  cursor: not-allowed;
}

.topo-zoom-readout {
  min-width: 48px;
  height: 32px;
  padding: 0 6px;
  border-radius: 8px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.topo-zoom-readout:hover {
  background: rgba(148, 163, 184, 0.14);
  color: var(--ink);
}

.topo-bar-sep {
  width: 1px;
  height: 18px;
  background: var(--line);
  margin: 0 4px;
}

.topo-edit-hint {
  position: absolute;
  top: 12px;
  left: 50%;
  transform: translateX(-50%);
  padding: 5px 12px;
  border-radius: var(--radius-pill);
  background: var(--popover-bg);
  border: 1px solid var(--popover-border);
  color: var(--muted);
  font-size: 11px;
  white-space: nowrap;
  max-width: calc(100% - 32px);
  overflow: hidden;
  text-overflow: ellipsis;
  pointer-events: none;
  z-index: 22;
}

/* ==================== Overlay / Empty States ==================== */
.topo-overlay-state,
.topo-empty-state {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  z-index: 10;
  pointer-events: none;
  color: var(--muted);
}

.topo-empty-card {
  pointer-events: auto;
  max-width: 440px;
  margin: 16px;
  padding: 28px 26px;
  border-radius: 18px;
  background: var(--card-bg);
  backdrop-filter: blur(20px);
  -webkit-backdrop-filter: blur(20px);
  border: 1px solid var(--card-border);
  box-shadow: var(--shadow-card);
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.topo-empty-icon {
  width: 54px;
  height: 54px;
  border-radius: 14px;
  background: rgba(99, 102, 241, 0.15);
  border: 1px solid rgba(99, 102, 241, 0.35);
  color: var(--brand-light);
  display: flex;
  align-items: center;
  justify-content: center;
}

.topo-empty-card h3 {
  font-size: 17px;
  font-weight: 700;
  color: var(--ink);
}

.topo-empty-card p {
  font-size: 12.5px;
  color: var(--muted);
  line-height: 1.6;
}

.topo-empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 6px;
}

/* ==================== New Canvas Modal ==================== */
.topo-modal {
  margin: auto;
  padding: 0;
  border: none;
  background: transparent;
  max-width: 460px;
  width: calc(100% - 32px);
}

.topo-modal::backdrop {
  background: rgba(2, 6, 23, 0.65);
  backdrop-filter: blur(6px);
}

.topo-modal-card {
  border-radius: 16px;
  background: var(--modal-bg);
  border: 1px solid var(--modal-border);
  box-shadow: var(--shadow-card);
  overflow: hidden;
  color: var(--ink);
}

.topo-modal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 18px;
  border-bottom: 1px solid var(--line);
}

.topo-modal-head h3 {
  font-size: 15px;
  font-weight: 700;
}

.topo-modal-body {
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.topo-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.topo-field label {
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
}

.topo-field input[type='text'] {
  padding: 9px 11px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--line);
  background: var(--input-bg);
  color: var(--ink);
}

.topo-field input[type='text']:focus {
  border-color: var(--brand);
  box-shadow: 0 0 0 3px rgba(99, 102, 241, 0.16);
}

.topo-template-choices {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.topo-choice-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--strip-bg);
  cursor: pointer;
  transition: var(--transition-smooth);
}

.topo-choice-card input {
  display: none;
}

.topo-choice-card strong {
  font-size: 13px;
  color: var(--ink);
}

.topo-choice-card span {
  font-size: 11px;
  color: var(--muted);
  line-height: 1.4;
}

.topo-choice-card.active {
  border-color: var(--brand);
  background: rgba(99, 102, 241, 0.14);
}

.topo-modal-foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 18px;
  border-top: 1px solid var(--line);
}

.spin {
  animation: topo-spin 1s linear infinite;
}

@keyframes topo-spin {
  to { transform: rotate(360deg); }
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
}

@media (prefers-reduced-motion: reduce) {
  .topo-edge-path.animated,
  .topo-edge-tracer {
    animation: none;
  }
}

@media (max-width: 1320px) {
  .topo-palette {
    width: 196px;
  }
}

@media (max-width: 1180px) {
  .topo-palette:not(.collapsed) {
    position: absolute;
    left: 0;
    top: 0;
    bottom: 0;
    width: 216px;
    box-shadow: 12px 0 32px rgba(0, 0, 0, 0.35);
    z-index: 32;
  }
  .topo-palette.collapsed {
    width: 44px;
  }
  .topo-edit-hint {
    display: none;
  }
}

@media (max-width: 1023px) {
  .topo-page {
    height: calc(100dvh - var(--topbar-h) - 32px);
  }
}

@media (max-width: 768px) {
  .topo-toolbar {
    flex-direction: column;
    align-items: stretch;
    gap: 8px;
    padding: 8px 10px;
  }
  .topo-toolbar-left {
    width: 100%;
    flex: none;
  }
  .topo-canvas-tabs {
    width: 100%;
  }
  .topo-toolbar-right {
    width: 100%;
    justify-content: flex-end;
    flex-wrap: wrap;
  }
  .topo-floating-bar {
    left: 10px;
    bottom: 10px;
    max-width: calc(100% - 20px);
    overflow-x: auto;
  }
}

@media (max-width: 640px) {
  .topo-template-choices {
    grid-template-columns: 1fr;
  }
}
</style>
