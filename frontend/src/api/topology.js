export const GRID_SIZE = 20

export const TOPOLOGY_COLORS = [
  { id: 'brand', label: '极光蓝紫', hex: '#6366f1', soft: 'rgba(99, 102, 241, 0.14)', border: 'rgba(99, 102, 241, 0.42)' },
  { id: 'cyan', label: '科技青', hex: '#06b6d4', soft: 'rgba(6, 182, 212, 0.14)', border: 'rgba(6, 182, 212, 0.42)' },
  { id: 'emerald', label: '翡翠绿', hex: '#10b981', soft: 'rgba(16, 185, 129, 0.14)', border: 'rgba(16, 185, 129, 0.42)' },
  { id: 'amber', label: '琥珀橙', hex: '#f59e0b', soft: 'rgba(245, 158, 11, 0.14)', border: 'rgba(245, 158, 11, 0.42)' },
  { id: 'rose', label: '玫瑰红', hex: '#f43f5e', soft: 'rgba(244, 63, 94, 0.14)', border: 'rgba(244, 63, 94, 0.42)' },
  { id: 'violet', label: '幻影紫', hex: '#a855f7', soft: 'rgba(168, 85, 247, 0.14)', border: 'rgba(168, 85, 247, 0.42)' },
  { id: 'slate', label: '钛空灰', hex: '#64748b', soft: 'rgba(100, 116, 139, 0.14)', border: 'rgba(100, 116, 139, 0.42)' }
]

export const TOPOLOGY_COLOR_MAP = Object.fromEntries(TOPOLOGY_COLORS.map(c => [c.id, c]))

export const TOPOLOGY_NODE_TYPES = [
  { type: 'internet', label: '公网 / 宽带', category: '接入与路由', defaultName: '光纤宽带', defaultSubtitle: '公网入口', defaultColor: 'cyan', iconName: 'Globe' },
  { type: 'modem', label: '光猫', category: '接入与路由', defaultName: '光猫', defaultSubtitle: '桥接模式', defaultColor: 'slate', iconName: 'Radio' },
  { type: 'router', label: '主路由', category: '接入与路由', defaultName: '主路由', defaultSubtitle: '拨号 / DHCP', defaultColor: 'brand', iconName: 'Router' },
  { type: 'bypass', label: '旁路由', category: '接入与路由', defaultName: '旁路由', defaultSubtitle: '分流网关', defaultColor: 'violet', iconName: 'GitFork' },
  { type: 'switch', label: '交换机', category: '接入与路由', defaultName: '核心交换机', defaultSubtitle: '2.5G / 万兆', defaultColor: 'cyan', iconName: 'Network' },
  { type: 'ap', label: '无线 AP', category: '接入与路由', defaultName: '无线 AP', defaultSubtitle: 'Wi-Fi 6 / 7', defaultColor: 'emerald', iconName: 'Wifi' },
  { type: 'gateway', label: 'GateHome', category: '算力与服务', defaultName: 'GateHome 网关', defaultSubtitle: '反代与远程回家', defaultColor: 'brand', iconName: 'Shield' },
  { type: 'nas', label: 'NAS 存储', category: '算力与服务', defaultName: 'NAS', defaultSubtitle: '文件与影音中心', defaultColor: 'amber', iconName: 'HardDrive' },
  { type: 'host', label: '虚拟化宿主机', category: '算力与服务', defaultName: 'PVE / ESXi', defaultSubtitle: '虚拟化平台', defaultColor: 'violet', iconName: 'Cpu' },
  { type: 'server', label: '服务器', category: '算力与服务', defaultName: 'Linux 服务器', defaultSubtitle: '自托管服务', defaultColor: 'emerald', iconName: 'Server' },
  { type: 'docker', label: 'Docker 节点', category: '算力与服务', defaultName: 'Docker 主机', defaultSubtitle: '容器服务集群', defaultColor: 'cyan', iconName: 'Box' },
  { type: 'vps', label: '云端 VPS', category: '算力与服务', defaultName: '云端 VPS', defaultSubtitle: '公网中转节点', defaultColor: 'rose', iconName: 'Cloud' },
  { type: 'pc', label: '电脑 / 终端', category: '终端与扩展', defaultName: '主力电脑', defaultSubtitle: '工作站 / 台式机', defaultColor: 'slate', iconName: 'Monitor' },
  { type: 'iot', label: '智能家居', category: '终端与扩展', defaultName: 'IoT 网关', defaultSubtitle: 'HomeKit / 米家', defaultColor: 'amber', iconName: 'Smartphone' },
  { type: 'custom', label: '自定义设备', category: '终端与扩展', defaultName: '自定义节点', defaultSubtitle: '', defaultColor: 'brand', iconName: 'Layers' }
]

export const TOPOLOGY_NODE_TYPE_MAP = Object.fromEntries(TOPOLOGY_NODE_TYPES.map(t => [t.type, t]))

export const TOPOLOGY_EDGE_STYLES = [
  { id: 'orthogonal', label: '正交折线' },
  { id: 'bezier', label: '平滑曲线' },
  { id: 'straight', label: '直线' }
]

export const TOPOLOGY_NODE_SIZES = {
  normal: { width: 212, height: 82 },
  compact: { width: 168, height: 64 }
}

export function getColorMeta(colorId) {
  return TOPOLOGY_COLOR_MAP[colorId] || TOPOLOGY_COLOR_MAP.brand
}

export function getNodeDimensions(node) {
  return TOPOLOGY_NODE_SIZES[node?.size === 'compact' ? 'compact' : 'normal']
}

export function createTopologyId(prefix = 'id') {
  const random = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID().replace(/-/g, '').slice(0, 10)
    : `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`
  return `${prefix}_${random}`
}

export function snapValue(value, enabled, grid = GRID_SIZE) {
  if (!enabled) return Math.round(value * 10) / 10
  return Math.round(value / grid) * grid
}

export function getPortPosition(node, port = 'right') {
  const { width, height } = getNodeDimensions(node)
  switch (port) {
    case 'top':
      return { x: node.x + width / 2, y: node.y }
    case 'bottom':
      return { x: node.x + width / 2, y: node.y + height }
    case 'left':
      return { x: node.x, y: node.y + height / 2 }
    case 'right':
    default:
      return { x: node.x + width, y: node.y + height / 2 }
  }
}

export function getPortVector(port) {
  switch (port) {
    case 'top': return { dx: 0, dy: -1 }
    case 'bottom': return { dx: 0, dy: 1 }
    case 'left': return { dx: -1, dy: 0 }
    case 'right':
    default: return { dx: 1, dy: 0 }
  }
}

function simplifyPoints(points) {
  const cleaned = []
  for (const pt of points) {
    const prev = cleaned[cleaned.length - 1]
    if (prev && Math.hypot(prev.x - pt.x, prev.y - pt.y) < 0.5) continue
    cleaned.push(pt)
  }
  const result = []
  for (let i = 0; i < cleaned.length; i++) {
    const prev = result[result.length - 1]
    const curr = cleaned[i]
    const next = cleaned[i + 1]
    if (prev && next) {
      const sameX = Math.abs(prev.x - curr.x) < 0.5 && Math.abs(curr.x - next.x) < 0.5
      const sameY = Math.abs(prev.y - curr.y) < 0.5 && Math.abs(curr.y - next.y) < 0.5
      if (sameX || sameY) continue
    }
    result.push(curr)
  }
  return result
}

function buildRoundedPolylinePath(points, radius = 10) {
  if (points.length < 2) return ''
  if (points.length === 2) {
    return `M ${points[0].x} ${points[0].y} L ${points[1].x} ${points[1].y}`
  }
  let d = `M ${points[0].x} ${points[0].y}`
  for (let i = 1; i < points.length - 1; i++) {
    const p0 = points[i - 1]
    const p1 = points[i]
    const p2 = points[i + 1]
    const len1 = Math.hypot(p1.x - p0.x, p1.y - p0.y)
    const len2 = Math.hypot(p2.x - p1.x, p2.y - p1.y)
    const r = Math.min(radius, len1 / 2, len2 / 2)
    if (r < 1) {
      d += ` L ${p1.x} ${p1.y}`
      continue
    }
    const sx = p1.x - ((p1.x - p0.x) / len1) * r
    const sy = p1.y - ((p1.y - p0.y) / len1) * r
    const ex = p1.x + ((p2.x - p1.x) / len2) * r
    const ey = p1.y + ((p2.y - p1.y) / len2) * r
    d += ` L ${sx} ${sy} Q ${p1.x} ${p1.y} ${ex} ${ey}`
  }
  const last = points[points.length - 1]
  d += ` L ${last.x} ${last.y}`
  return d
}

function polylineMidpoint(points) {
  if (points.length < 2) return { x: 0, y: 0 }
  let total = 0
  const segs = []
  for (let i = 0; i < points.length - 1; i++) {
    const len = Math.hypot(points[i + 1].x - points[i].x, points[i + 1].y - points[i].y)
    segs.push({ a: points[i], b: points[i + 1], len })
    total += len
  }
  if (total === 0) return { x: points[0].x, y: points[0].y }
  let target = total / 2
  for (const seg of segs) {
    if (target <= seg.len || seg === segs[segs.length - 1]) {
      const ratio = seg.len > 0 ? target / seg.len : 0
      return {
        x: seg.a.x + (seg.b.x - seg.a.x) * ratio,
        y: seg.a.y + (seg.b.y - seg.a.y) * ratio
      }
    }
    target -= seg.len
  }
  return { x: points[0].x, y: points[0].y }
}

function computeOrthogonalPoints(start, sourcePort, end, targetPort) {
  const stub = 28
  const sv = getPortVector(sourcePort)
  const tv = getPortVector(targetPort)
  const p1 = { x: start.x + sv.dx * stub, y: start.y + sv.dy * stub }
  const p2 = { x: end.x + tv.dx * stub, y: end.y + tv.dy * stub }

  const sHoriz = sv.dx !== 0
  const tHoriz = tv.dx !== 0
  let pts = [start, p1]

  if (sHoriz && tHoriz) {
    const facing = (sv.dx > 0 && p1.x <= p2.x) || (sv.dx < 0 && p1.x >= p2.x)
    if (facing && sv.dx === -tv.dx) {
      const midX = (p1.x + p2.x) / 2
      pts.push({ x: midX, y: p1.y }, { x: midX, y: p2.y })
    } else {
      const midY = (start.y + end.y) / 2
      const safeMidY = Math.abs(start.y - end.y) < 40 ? start.y - 64 : midY
      pts.push({ x: p1.x, y: safeMidY }, { x: p2.x, y: safeMidY })
    }
  } else if (!sHoriz && !tHoriz) {
    const facing = (sv.dy > 0 && p1.y <= p2.y) || (sv.dy < 0 && p1.y >= p2.y)
    if (facing && sv.dy === -tv.dy) {
      const midY = (p1.y + p2.y) / 2
      pts.push({ x: p1.x, y: midY }, { x: p2.x, y: midY })
    } else {
      const midX = (start.x + end.x) / 2
      const safeMidX = Math.abs(start.x - end.x) < 40 ? start.x + 120 : midX
      pts.push({ x: safeMidX, y: p1.y }, { x: safeMidX, y: p2.y })
    }
  } else if (sHoriz && !tHoriz) {
    pts.push({ x: p2.x, y: p1.y })
  } else {
    pts.push({ x: p1.x, y: p2.y })
  }

  pts.push(p2, end)
  return simplifyPoints(pts)
}

export function computePointsEdgePath(start, sourcePort, end, targetPort, style = 'orthogonal') {
  if (style === 'straight') {
    return {
      d: `M ${start.x} ${start.y} L ${end.x} ${end.y}`,
      labelX: (start.x + end.x) / 2,
      labelY: (start.y + end.y) / 2
    }
  }

  if (style === 'bezier') {
    const dist = Math.max(48, Math.min(180, Math.hypot(end.x - start.x, end.y - start.y) * 0.45))
    const sv = getPortVector(sourcePort)
    const tv = getPortVector(targetPort)
    const c1 = { x: start.x + sv.dx * dist, y: start.y + sv.dy * dist }
    const c2 = { x: end.x + tv.dx * dist, y: end.y + tv.dy * dist }
    // Cubic Bezier midpoint at t = 0.5
    const labelX = 0.125 * start.x + 0.375 * c1.x + 0.375 * c2.x + 0.125 * end.x
    const labelY = 0.125 * start.y + 0.375 * c1.y + 0.375 * c2.y + 0.125 * end.y
    return {
      d: `M ${start.x} ${start.y} C ${c1.x} ${c1.y}, ${c2.x} ${c2.y}, ${end.x} ${end.y}`,
      labelX,
      labelY
    }
  }

  const pts = computeOrthogonalPoints(start, sourcePort, end, targetPort)
  const mid = polylineMidpoint(pts)
  return {
    d: buildRoundedPolylinePath(pts, 10),
    labelX: mid.x,
    labelY: mid.y
  }
}

export function computeEdgePath(sourceNode, sourcePort, targetNode, targetPort, style = 'orthogonal') {
  if (!sourceNode || !targetNode) return { d: '', labelX: 0, labelY: 0 }
  const start = getPortPosition(sourceNode, sourcePort)
  const end = getPortPosition(targetNode, targetPort)
  return computePointsEdgePath(start, sourcePort, end, targetPort, style)
}

export function inferOppositePort(port) {
  switch (port) {
    case 'top': return 'bottom'
    case 'bottom': return 'top'
    case 'left': return 'right'
    case 'right':
    default: return 'left'
  }
}

export function computeFitViewport(canvas, containerWidth, containerHeight, padding = 72) {
  if (!canvas || !containerWidth || !containerHeight) {
    return { x: 0, y: 0, zoom: 1 }
  }
  const boxes = []
  for (const z of canvas.zones || []) {
    boxes.push({ minX: z.x, minY: z.y, maxX: z.x + z.width, maxY: z.y + z.height })
  }
  for (const n of canvas.nodes || []) {
    const { width, height } = getNodeDimensions(n)
    boxes.push({ minX: n.x, minY: n.y, maxX: n.x + width, maxY: n.y + height })
  }
  if (!boxes.length) {
    return { x: 0, y: 0, zoom: 1 }
  }
  const minX = Math.min(...boxes.map(b => b.minX))
  const minY = Math.min(...boxes.map(b => b.minY))
  const maxX = Math.max(...boxes.map(b => b.maxX))
  const maxY = Math.max(...boxes.map(b => b.maxY))

  const contentW = Math.max(1, maxX - minX)
  const contentH = Math.max(1, maxY - minY)
  const pad = Math.min(padding, Math.max(20, Math.min(containerWidth, containerHeight) * 0.08))
  const availW = Math.max(120, containerWidth - pad * 2)
  const availH = Math.max(120, containerHeight - pad * 2)
  const zoom = Math.max(0.22, Math.min(1.25, Math.min(availW / contentW, availH / contentH)))

  const cx = (minX + maxX) / 2
  const cy = (minY + maxY) / 2
  return {
    x: Math.round((containerWidth / 2 - cx * zoom) * 10) / 10,
    y: Math.round((containerHeight / 2 - cy * zoom) * 10) / 10,
    zoom: Math.round(zoom * 100) / 100
  }
}

export function createEmptyCanvas(name = '新网络拓扑', description = '') {
  return {
    id: createTopologyId('canvas'),
    name,
    description,
    updated_at: new Date().toISOString(),
    viewport: { x: 0, y: 0, zoom: 1 },
    zones: [],
    nodes: [],
    edges: []
  }
}

export function createHomeTemplateCanvas(name = '家庭网络示范拓扑') {
  const zWeak = createTopologyId('zone')
  const zRack = createTopologyId('zone')
  const nWan = createTopologyId('node')
  const nModem = createTopologyId('node')
  const nRouter = createTopologyId('node')
  const nSwitch = createTopologyId('node')
  const nGateHome = createTopologyId('node')
  const nNas = createTopologyId('node')
  const nAp = createTopologyId('node')

  return {
    id: createTopologyId('canvas'),
    name,
    description: '标准家庭弱电箱 + 书房机柜拓扑示例，可自由拖动修改',
    updated_at: new Date().toISOString(),
    viewport: { x: 40, y: 40, zoom: 0.92 },
    zones: [
      { id: zWeak, title: '弱电箱', x: 320, y: 40, width: 580, height: 170, color: 'cyan' },
      { id: zRack, title: '书房机柜', x: 320, y: 260, width: 840, height: 240, color: 'brand' }
    ],
    nodes: [
      { id: nWan, type: 'internet', name: '千兆宽带', subtitle: '公网 IPv4 / IPv6', ip: 'WAN PPPoE', icon: '', color: 'cyan', size: 'normal', url: '', notes: '运营商入户光纤', x: 20, y: 92 },
      { id: nModem, type: 'modem', name: '光猫', subtitle: '2.5G 桥接模式', ip: '192.168.100.1', icon: '', color: 'slate', size: 'normal', url: '', notes: '已改桥接，由主路由拨号', x: 350, y: 92 },
      { id: nRouter, type: 'router', name: '主路由', subtitle: 'OpenWrt · N100', ip: '192.168.1.1', icon: '', color: 'brand', size: 'normal', url: '', notes: 'DHCP + 防火墙 + WireGuard', x: 660, y: 92 },
      { id: nSwitch, type: 'switch', name: '2.5G 交换机', subtitle: '8 口 2.5G + 10G 光口', ip: '192.168.1.2', icon: '', color: 'cyan', size: 'normal', url: '', notes: '核心汇聚交换机', x: 350, y: 340 },
      { id: nGateHome, type: 'gateway', name: 'GateHome 网关', subtitle: '反向代理与远程回家', ip: '192.168.1.10', icon: '', color: 'brand', size: 'normal', url: '', notes: '统一域名入口与 TLS 证书', x: 660, y: 292 },
      { id: nNas, type: 'nas', name: 'NAS 存储', subtitle: '照片 / 影音 / 备份', ip: '192.168.1.20', icon: '', color: 'amber', size: 'normal', url: '', notes: '双 2.5G 链路聚合', x: 660, y: 398 },
      { id: nAp, type: 'ap', name: '客厅无线 AP', subtitle: 'Wi-Fi 6 / Mesh 主节点', ip: '192.168.1.3', icon: '', color: 'emerald', size: 'normal', url: '', notes: 'PoE 供电覆盖全屋', x: 920, y: 340 }
    ],
    edges: [
      { id: createTopologyId('edge'), source: nWan, sourcePort: 'right', target: nModem, targetPort: 'left', label: '光纤入户', style: 'orthogonal', dashed: false, animated: true, color: 'cyan' },
      { id: createTopologyId('edge'), source: nModem, sourcePort: 'right', target: nRouter, targetPort: 'left', label: '2.5G 拨号', style: 'orthogonal', dashed: false, animated: true, color: 'brand' },
      { id: createTopologyId('edge'), source: nRouter, sourcePort: 'bottom', target: nSwitch, targetPort: 'top', label: '2.5G 上联', style: 'orthogonal', dashed: false, animated: true, color: 'cyan' },
      { id: createTopologyId('edge'), source: nSwitch, sourcePort: 'right', target: nGateHome, targetPort: 'left', label: '2.5G', style: 'orthogonal', dashed: false, animated: false, color: 'brand' },
      { id: createTopologyId('edge'), source: nSwitch, sourcePort: 'right', target: nNas, targetPort: 'left', label: '2.5G', style: 'orthogonal', dashed: false, animated: false, color: 'amber' },
      { id: createTopologyId('edge'), source: nRouter, sourcePort: 'right', target: nAp, targetPort: 'top', label: 'PoE 千兆', style: 'orthogonal', dashed: true, animated: false, color: 'emerald' }
    ].map(edge => ({
      id: edge.id,
      source: edge.source,
      source_port: edge.sourcePort,
      target: edge.target,
      target_port: edge.targetPort,
      label: edge.label,
      style: edge.style,
      dashed: edge.dashed,
      animated: edge.animated,
      color: edge.color
    }))
  }
}

export function duplicateCanvas(source) {
  const nodeIdMap = new Map()
  const nodes = (source.nodes || []).map(node => {
    const nextId = createTopologyId('node')
    nodeIdMap.set(node.id, nextId)
    return { ...node, id: nextId }
  })
  const zones = (source.zones || []).map(zone => ({
    ...zone,
    id: createTopologyId('zone')
  }))
  const edges = (source.edges || [])
    .filter(edge => nodeIdMap.has(edge.source) && nodeIdMap.has(edge.target))
    .map(edge => ({
      ...edge,
      id: createTopologyId('edge'),
      source: nodeIdMap.get(edge.source),
      target: nodeIdMap.get(edge.target)
    }))

  const baseName = String(source.name || '拓扑图').trim()
  const nextName = `${baseName}（副本）`.slice(0, 64)
  return {
    id: createTopologyId('canvas'),
    name: nextName,
    description: source.description || '',
    updated_at: new Date().toISOString(),
    viewport: { ...(source.viewport || { x: 0, y: 0, zoom: 1 }) },
    zones,
    nodes,
    edges
  }
}

export function cloneCanvasData(canvas) {
  return JSON.parse(JSON.stringify(canvas))
}

export function exportCanvasToJSON(canvas) {
  return JSON.stringify(
    {
      format: 'gatehome-topology-canvas-v1',
      exported_at: new Date().toISOString(),
      canvas
    },
    null,
    2
  )
}

export function parseImportedCanvasJSON(rawText) {
  let parsed
  try {
    parsed = JSON.parse(rawText)
  } catch {
    throw new Error('JSON 格式无法解析，请确认导入的是拓扑配置文件')
  }
  const rawCanvas = parsed?.canvas || (Array.isArray(parsed?.canvases) ? parsed.canvases[0] : parsed)
  if (!rawCanvas || typeof rawCanvas !== 'object' || !Array.isArray(rawCanvas.nodes)) {
    throw new Error('文件中缺少有效的拓扑画布数据')
  }
  const cloned = duplicateCanvas({
    name: String(rawCanvas.name || '导入的拓扑图').replace(/（副本）$/, ''),
    description: String(rawCanvas.description || ''),
    viewport: rawCanvas.viewport || { x: 0, y: 0, zoom: 1 },
    zones: Array.isArray(rawCanvas.zones) ? rawCanvas.zones : [],
    nodes: rawCanvas.nodes,
    edges: Array.isArray(rawCanvas.edges) ? rawCanvas.edges : []
  })
  cloned.name = String(rawCanvas.name || '导入的拓扑图').trim().slice(0, 64) || '导入的拓扑图'
  return cloned
}
