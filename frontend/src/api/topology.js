export const GRID_SIZE = 20
export const MAX_PORTS_PER_NODE = 24

export const PORT_RATE_PRESETS = ['2.5G', '1G', '10G', '光纤', '虚拟桥接', 'PoE', '管理口']
export const PORT_ROLE_OPTIONS = [
  { id: 'wan', label: 'WAN' },
  { id: 'lan', label: 'LAN' }
]

export function normalizePortRole(raw) {
  const s = String(raw || '').trim().toLowerCase()
  return s === 'wan' || s === 'lan' ? s : ''
}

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
  { type: 'host', label: '虚拟化宿主机', category: '算力与服务', defaultName: 'PVE / ESXi', defaultSubtitle: '虚拟化平台', defaultColor: 'violet', iconName: 'Cpu' },
  { type: 'vm', label: '虚拟机', category: '算力与服务', defaultName: '虚拟机', defaultSubtitle: 'OpenWrt / Linux / NAS', defaultColor: 'violet', iconName: 'AppWindow' },
  { type: 'nas', label: 'NAS 存储', category: '算力与服务', defaultName: 'NAS', defaultSubtitle: '文件与影音中心', defaultColor: 'amber', iconName: 'HardDrive' },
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

export function createTopologyId(prefix = 'id') {
  const random = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID().replace(/-/g, '').slice(0, 10)
    : `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`
  return `${prefix}_${random}`
}

export function createDefaultPorts(type) {
  const mk = (name, rate, role = 'lan') => ({ id: createTopologyId('port'), name, role, rate })
  switch (type) {
    case 'modem':
      return [mk('PON', '光纤', 'wan'), mk('LAN1', '2.5G', 'lan'), mk('LAN2', '1G', 'lan'), mk('IPTV', '1G', 'lan')]
    case 'router':
      return [mk('WAN', '2.5G', 'wan'), mk('LAN1', '2.5G', 'lan'), mk('LAN2', '2.5G', 'lan'), mk('LAN3', '1G', 'lan')]
    case 'bypass':
      return [mk('eth0', '2.5G', 'lan'), mk('eth1', '2.5G', 'lan')]
    case 'switch':
      return [
        mk('P1', '2.5G', 'lan'), mk('P2', '2.5G', 'lan'), mk('P3', '2.5G', 'lan'), mk('P4', '2.5G', 'lan'),
        mk('P5', '2.5G', 'lan'), mk('P6', '2.5G', 'lan'), mk('SFP+1', '10G', 'lan'), mk('SFP+2', '10G', 'lan')
      ]
    case 'vm':
      return [mk('eth0', '虚拟桥接', 'wan'), mk('eth1', '虚拟桥接', 'lan')]
    case 'host':
      return [mk('eno1', '2.5G', 'lan'), mk('eno2', '2.5G', 'lan'), mk('vmbr0', '虚拟桥接', 'lan'), mk('IPMI', '管理口', '')]
    case 'nas':
      return [mk('LAN1', '2.5G', 'lan'), mk('LAN2', '2.5G', 'lan')]
    default:
      return []
  }
}

export function buildNextPort(type, index) {
  const n = index + 1
  if (type === 'vm' || type === 'bypass' || type === 'server' || type === 'docker') {
    return { id: createTopologyId('port'), name: `eth${index}`, role: 'lan', rate: type === 'vm' ? '虚拟桥接' : '2.5G' }
  }
  if (type === 'switch') {
    return { id: createTopologyId('port'), name: `P${n}`, role: 'lan', rate: '2.5G' }
  }
  if (type === 'host') {
    return { id: createTopologyId('port'), name: `eno${n}`, role: 'lan', rate: '2.5G' }
  }
  return { id: createTopologyId('port'), name: `LAN${n}`, role: 'lan', rate: '2.5G' }
}

export function resizeNodePorts(node, nextCount) {
  const clamped = Math.max(0, Math.min(MAX_PORTS_PER_NODE, Math.floor(Number(nextCount) || 0)))
  const current = Array.isArray(node?.ports) ? [...node.ports] : []
  if (clamped === current.length) {
    return { ports: current, removedIds: [] }
  }
  if (clamped < current.length) {
    const kept = current.slice(0, clamped)
    const removedIds = current.slice(clamped).map(p => p.id)
    return { ports: kept, removedIds }
  }
  while (current.length < clamped) {
    current.push(buildNextPort(node?.type || 'custom', current.length))
  }
  return { ports: current, removedIds: [] }
}

export function getNodePortLayout(node) {
  const base = TOPOLOGY_NODE_SIZES[node?.size === 'compact' ? 'compact' : 'normal']
  const count = Array.isArray(node?.ports) ? node.ports.length : 0
  if (!count) {
    return { count: 0, cols: 0, rows: 0, width: base.width, height: base.height, barHeight: 0 }
  }
  const rows = count <= 8 ? 1 : (count <= 16 ? 2 : 3)
  const cols = Math.ceil(count / rows)
  const slotMinW = node?.size === 'compact' ? 46 : 54
  const width = Math.max(base.width, cols * slotMinW + 18)
  const barHeight = rows * 34 + (rows - 1) * 4 + 14
  return {
    count,
    cols,
    rows,
    width,
    height: base.height + barHeight,
    barHeight
  }
}

export function getNodeDimensions(node) {
  const layout = getNodePortLayout(node)
  return { width: layout.width, height: layout.height }
}

function rectsIntersect(a, b) {
  return a.minX <= b.maxX && a.maxX >= b.minX && a.minY <= b.maxY && a.maxY >= b.minY
}

function rectContains(outer, inner) {
  return outer.minX <= inner.minX && outer.maxX >= inner.maxX && outer.minY <= inner.minY && outer.maxY >= inner.maxY
}

export function computeMarqueeSelection(canvas, rect) {
  const nodeIds = []
  const zoneIds = []
  if (!canvas || !rect) return { nodeIds, zoneIds }
  const box = {
    minX: Math.min(rect.x1, rect.x2),
    minY: Math.min(rect.y1, rect.y2),
    maxX: Math.max(rect.x1, rect.x2),
    maxY: Math.max(rect.y1, rect.y2)
  }
  for (const n of canvas.nodes || []) {
    const { width, height } = getNodeDimensions(n)
    const nb = { minX: n.x, minY: n.y, maxX: n.x + width, maxY: n.y + height }
    if (rectsIntersect(box, nb)) {
      nodeIds.push(n.id)
    }
  }
  for (const z of canvas.zones || []) {
    const zb = { minX: z.x, minY: z.y, maxX: z.x + z.width, maxY: z.y + z.height }
    const headerBox = { minX: z.x + 8, minY: z.y + 8, maxX: z.x + Math.min(180, z.width - 8), maxY: z.y + 38 }
    if (rectContains(box, zb) || rectsIntersect(box, headerBox)) {
      zoneIds.push(z.id)
    }
  }
  return { nodeIds, zoneIds }
}

export function computeSelectionBounds(canvas, nodeIds = [], zoneIds = []) {
  if (!canvas) return null
  const nodeSet = new Set(nodeIds)
  const zoneSet = new Set(zoneIds)
  let minX = Infinity
  let minY = Infinity
  let maxX = -Infinity
  let maxY = -Infinity
  let count = 0

  for (const n of canvas.nodes || []) {
    if (!nodeSet.has(n.id)) continue
    const { width, height } = getNodeDimensions(n)
    minX = Math.min(minX, n.x)
    minY = Math.min(minY, n.y)
    maxX = Math.max(maxX, n.x + width)
    maxY = Math.max(maxY, n.y + height)
    count++
  }
  for (const z of canvas.zones || []) {
    if (!zoneSet.has(z.id)) continue
    minX = Math.min(minX, z.x)
    minY = Math.min(minY, z.y)
    maxX = Math.max(maxX, z.x + z.width)
    maxY = Math.max(maxY, z.y + z.height)
    count++
  }
  if (!count) return null
  return {
    x: minX,
    y: minY,
    width: maxX - minX,
    height: maxY - minY
  }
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

export function getInterfacePortPosition(node, interfaceId, side = 'bottom') {
  const layout = getNodePortLayout(node)
  if (!layout.count || !interfaceId) return null
  const idx = node.ports.findIndex(p => p.id === interfaceId)
  if (idx === -1) return null
  const col = idx % layout.cols
  const padX = 8
  const gapX = 4
  const innerW = layout.width - padX * 2
  const slotW = (innerW - (layout.cols - 1) * gapX) / layout.cols
  const x = node.x + padX + col * (slotW + gapX) + slotW / 2
  const y = side === 'top' ? node.y : node.y + layout.height
  return { x: Math.round(x * 10) / 10, y: Math.round(y * 10) / 10 }
}

export function findInterfaceAtWorldPoint(node, point) {
  const layout = getNodePortLayout(node)
  if (!layout.count || !point) return null
  const barTop = node.y + (layout.height - layout.barHeight)
  const barBottom = node.y + layout.height
  if (point.x < node.x || point.x > node.x + layout.width || point.y < barTop - 4 || point.y > barBottom + 8) {
    return null
  }
  const padX = 8
  const padY = 7
  const gap = 4
  const slotH = 34
  const innerW = layout.width - padX * 2
  const slotW = (innerW - (layout.cols - 1) * gap) / layout.cols
  const relX = Math.max(0, Math.min(innerW - 0.1, point.x - node.x - padX))
  const relY = Math.max(0, Math.min(layout.barHeight - padY * 2 - 0.1, point.y - barTop - padY))
  const col = Math.min(layout.cols - 1, Math.max(0, Math.floor(relX / (slotW + gap))))
  const row = Math.min(layout.rows - 1, Math.max(0, Math.floor(relY / (slotH + gap))))
  const idx = row * layout.cols + col
  return node.ports[idx] || null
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
  const stub = 26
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
      const midY = Math.round((p1.y + (p2.y - p1.y) * 0.6) * 10) / 10
      pts.push({ x: p1.x, y: midY }, { x: p2.x, y: midY })
    } else if (sv.dy === tv.dy) {
      // Same vertical direction (e.g. side-by-side bottom interface ports): compact U-bus hugging just outside both cards
      const compactOffset = 18
      const busY = sv.dy > 0
        ? Math.max(start.y, end.y) + compactOffset
        : Math.min(start.y, end.y) - compactOffset
      pts = [start, { x: start.x, y: busY }, { x: end.x, y: busY }, end]
      return simplifyPoints(pts)
    } else {
      const midX = (start.x + end.x) / 2
      const safeMidX = Math.abs(start.x - end.x) < 40 ? start.x + 120 : midX
      pts.push({ x: safeMidX, y: p1.y }, { x: safeMidX, y: p2.y })
    }
  } else if (sHoriz && !tHoriz) {
    const wouldCrossTarget = (tv.dy < 0 && p1.y > p2.y) || (tv.dy > 0 && p1.y < p2.y)
    if (wouldCrossTarget) {
      pts.push({ x: p1.x, y: p2.y })
    } else {
      pts.push({ x: p2.x, y: p1.y })
    }
  } else {
    const wouldCrossSource = (sv.dy > 0 && p2.y < p1.y) || (sv.dy < 0 && p2.y > p1.y)
    if (wouldCrossSource) {
      pts.push({ x: p2.x, y: p1.y })
    } else {
      pts.push({ x: p1.x, y: p2.y })
    }
  }

  pts.push(p2, end)
  return simplifyPoints(pts)
}

export function computePointsEdgePath(start, sourcePort, end, targetPort, style = 'orthogonal') {
  if (style === 'straight') {
    return {
      d: `M ${start.x} ${start.y} L ${end.x} ${end.y}`,
      labelX: (start.x + end.x) / 2,
      labelY: (start.y + end.y) / 2,
      start,
      end
    }
  }

  if (style === 'bezier') {
    const dist = Math.max(48, Math.min(180, Math.hypot(end.x - start.x, end.y - start.y) * 0.45))
    const sv = getPortVector(sourcePort)
    const tv = getPortVector(targetPort)
    const c1 = { x: start.x + sv.dx * dist, y: start.y + sv.dy * dist }
    const c2 = { x: end.x + tv.dx * dist, y: end.y + tv.dy * dist }
    const labelX = 0.125 * start.x + 0.375 * c1.x + 0.375 * c2.x + 0.125 * end.x
    const labelY = 0.125 * start.y + 0.375 * c1.y + 0.375 * c2.y + 0.125 * end.y
    return {
      d: `M ${start.x} ${start.y} C ${c1.x} ${c1.y}, ${c2.x} ${c2.y}, ${end.x} ${end.y}`,
      labelX,
      labelY,
      start,
      end
    }
  }

  const pts = computeOrthogonalPoints(start, sourcePort, end, targetPort)
  const mid = polylineMidpoint(pts)
  return {
    d: buildRoundedPolylinePath(pts, 10),
    labelX: mid.x,
    labelY: mid.y,
    start,
    end
  }
}

export function computeEdgePath(sourceNode, sourcePort, targetNode, targetPort, style = 'orthogonal', sourceInterfaceId = '', targetInterfaceId = '') {
  if (!sourceNode || !targetNode) return { d: '', labelX: 0, labelY: 0 }
  const srcDims = getNodeDimensions(sourceNode)
  const dstDims = getNodeDimensions(targetNode)
  const srcCy = sourceNode.y + srcDims.height / 2
  const dstCy = targetNode.y + dstDims.height / 2

  let startPort = sourcePort || 'right'
  let start = getPortPosition(sourceNode, startPort)
  if (sourceInterfaceId) {
    // Only exit from top when target card is clearly on a higher layer; side-by-side or lower exits bottom port bar
    const side = dstCy < srcCy - 56 ? 'top' : 'bottom'
    const ifacePos = getInterfacePortPosition(sourceNode, sourceInterfaceId, side)
    if (ifacePos) {
      start = ifacePos
      startPort = side
    }
  }

  let endPort = targetPort || 'left'
  let end = getPortPosition(targetNode, endPort)
  if (targetInterfaceId) {
    // Only enter from top when source card is clearly on a higher layer; side-by-side or lower enters bottom port bar directly
    const side = srcCy < dstCy - 56 ? 'top' : 'bottom'
    const ifacePos = getInterfacePortPosition(targetNode, targetInterfaceId, side)
    if (ifacePos) {
      end = ifacePos
      endPort = side
    }
  }

  return computePointsEdgePath(start, startPort, end, endPort, style)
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
  const zHost = createTopologyId('zone')
  const zRack = createTopologyId('zone')

  const nWan = createTopologyId('node')
  const nModem = createTopologyId('node')
  const nRouterVm = createTopologyId('node')
  const nNasVm = createTopologyId('node')
  const nSwitch = createTopologyId('node')
  const nGateHome = createTopologyId('node')
  const nAp = createTopologyId('node')

  const modemPorts = createDefaultPorts('modem')
  const routerVmPorts = [
    { id: createTopologyId('port'), name: 'eth0', role: 'wan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'eth1', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'eth2', role: 'lan', rate: '管理口' }
  ]
  const nasVmPorts = [
    { id: createTopologyId('port'), name: 'eth0', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'eth1', role: 'lan', rate: '2.5G' }
  ]
  const switchPorts = [
    { id: createTopologyId('port'), name: 'P1', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'P2', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'P3', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'P4', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'P5', role: 'lan', rate: '2.5G' },
    { id: createTopologyId('port'), name: 'SFP+', role: 'lan', rate: '10G' }
  ]

  return {
    id: createTopologyId('canvas'),
    name,
    description: '含光猫多网口、PVE 虚拟机集群与核心交换机接线映射的家庭网络示例',
    updated_at: new Date().toISOString(),
    viewport: { x: 40, y: 40, zoom: 0.85 },
    zones: [
      { id: zWeak, title: '弱电箱 · 光猫入户', x: 300, y: 20, width: 320, height: 196, color: 'cyan' },
      { id: zHost, title: 'PVE 宿主机 · 虚拟机集群', x: 240, y: 276, width: 580, height: 200, color: 'violet' },
      { id: zRack, title: '书房机柜与全屋覆盖', x: 240, y: 536, width: 880, height: 210, color: 'brand' }
    ],
    nodes: [
      { id: nWan, type: 'internet', name: '千兆宽带', subtitle: '公网 IPv4 / IPv6', ip: 'WAN PPPoE', icon: '', color: 'cyan', size: 'normal', url: '', notes: '运营商入户光纤', x: 0, y: 100, ports: [] },
      { id: nModem, type: 'modem', name: '光猫 (桥接)', subtitle: '2.5G 桥接模式', ip: '192.168.100.1', icon: '', color: 'slate', size: 'normal', url: '', notes: 'LAN1 2.5G 口直连软路由拨号', x: 340, y: 68, ports: modemPorts },
      { id: nRouterVm, type: 'vm', name: 'OpenWrt 软路由', subtitle: 'PPPoE 拨号 / DHCP', ip: '192.168.1.1', icon: '', color: 'violet', size: 'normal', url: '', notes: 'PVE 虚拟机：eth0 接光猫，eth1 接交换机', x: 280, y: 324, ports: routerVmPorts },
      { id: nNasVm, type: 'vm', name: '群晖 NAS', subtitle: '照片 / 影音 / 备份', ip: '192.168.1.20', icon: '', color: 'amber', size: 'normal', url: '', notes: 'PVE 虚拟机：双 2.5G 网口接入交换机', x: 560, y: 324, ports: nasVmPorts },
      { id: nSwitch, type: 'switch', name: '核心 2.5G 交换机', subtitle: '6 口汇聚交换机', ip: '192.168.1.2', icon: '', color: 'cyan', size: 'normal', url: '', notes: 'P1 接主路由，P2 接 GateHome，P3/P4 接 NAS，P5 接 AP', x: 280, y: 584, ports: switchPorts },
      { id: nGateHome, type: 'gateway', name: 'GateHome 网关', subtitle: '反向代理与远程回家', ip: '192.168.1.10', icon: '', color: 'brand', size: 'normal', url: '', notes: '统一域名入口与 TLS 证书', x: 780, y: 564, ports: [] },
      { id: nAp, type: 'ap', name: '客厅无线 AP', subtitle: 'Wi-Fi 6 / Mesh 主节点', ip: '192.168.1.3', icon: '', color: 'emerald', size: 'normal', url: '', notes: 'PoE 供电覆盖全屋', x: 780, y: 660, ports: [] }
    ],
    edges: [
      { id: createTopologyId('edge'), source: nWan, source_port: 'right', source_interface_id: '', target: nModem, target_port: 'left', target_interface_id: modemPorts[0].id, label: '光纤→PON', style: 'orthogonal', dashed: false, animated: true, color: 'cyan' },
      { id: createTopologyId('edge'), source: nModem, source_port: 'bottom', source_interface_id: modemPorts[1].id, target: nRouterVm, target_port: 'top', target_interface_id: routerVmPorts[0].id, label: 'LAN1→eth0 · 2.5G', style: 'orthogonal', dashed: false, animated: true, color: 'cyan' },
      { id: createTopologyId('edge'), source: nRouterVm, source_port: 'bottom', source_interface_id: routerVmPorts[1].id, target: nSwitch, target_port: 'top', target_interface_id: switchPorts[0].id, label: 'eth1→P1 · 2.5G', style: 'orthogonal', dashed: false, animated: true, color: 'violet' },
      { id: createTopologyId('edge'), source: nNasVm, source_port: 'bottom', source_interface_id: nasVmPorts[0].id, target: nSwitch, target_port: 'top', target_interface_id: switchPorts[2].id, label: 'eth0→P3 · 2.5G', style: 'orthogonal', dashed: false, animated: false, color: 'amber' },
      { id: createTopologyId('edge'), source: nSwitch, source_port: 'right', source_interface_id: switchPorts[1].id, target: nGateHome, target_port: 'left', target_interface_id: '', label: 'P2→GateHome', style: 'orthogonal', dashed: false, animated: false, color: 'brand' },
      { id: createTopologyId('edge'), source: nSwitch, source_port: 'right', source_interface_id: switchPorts[4].id, target: nAp, target_port: 'left', target_interface_id: '', label: 'P5→无线 AP', style: 'orthogonal', dashed: true, animated: false, color: 'emerald' }
    ]
  }
}

export function duplicateCanvas(source) {
  const nodeIdMap = new Map()
  const portIdMap = new Map()
  const nodes = (source.nodes || []).map(node => {
    const nextId = createTopologyId('node')
    nodeIdMap.set(node.id, nextId)
    const ports = Array.isArray(node.ports)
      ? node.ports.map(p => {
          const nextPortId = createTopologyId('port')
          portIdMap.set(`${node.id}:${p.id}`, nextPortId)
          return { ...p, id: nextPortId }
        })
      : []
    return { ...node, id: nextId, ports }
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
      target: nodeIdMap.get(edge.target),
      source_interface_id: edge.source_interface_id ? (portIdMap.get(`${edge.source}:${edge.source_interface_id}`) || '') : '',
      target_interface_id: edge.target_interface_id ? (portIdMap.get(`${edge.target}:${edge.target_interface_id}`) || '') : ''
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

export function captureCanvasSnapshot(canvas) {
  return cloneCanvasData({
    id: canvas?.id || '',
    name: canvas?.name || '',
    description: canvas?.description || '',
    zones: Array.isArray(canvas?.zones) ? canvas.zones : [],
    nodes: Array.isArray(canvas?.nodes) ? canvas.nodes : [],
    edges: Array.isArray(canvas?.edges) ? canvas.edges : []
  })
}

export function canvasSnapshotSignature(canvas) {
  return JSON.stringify(captureCanvasSnapshot(canvas))
}

export function documentCanvasesSignature(canvases) {
  if (!Array.isArray(canvases)) return '[]'
  return JSON.stringify(canvases.map(c => captureCanvasSnapshot(c)))
}

export function createCanvasHistory(canvas, maxSteps = 60) {
  const snap = captureCanvasSnapshot(canvas)
  const sig = JSON.stringify(snap)
  return {
    stack: [snap],
    sigs: [sig],
    index: 0,
    maxSteps
  }
}

export function commitCanvasHistory(history, canvas) {
  if (!history || !Array.isArray(history.stack) || !history.stack.length) {
    return createCanvasHistory(canvas)
  }
  const snap = captureCanvasSnapshot(canvas)
  const sig = JSON.stringify(snap)
  if (history.sigs[history.index] === sig) {
    return history
  }
  const maxSteps = history.maxSteps || 60
  const stack = history.stack.slice(0, history.index + 1)
  const sigs = history.sigs.slice(0, history.index + 1)
  stack.push(snap)
  sigs.push(sig)
  while (stack.length > maxSteps) {
    stack.shift()
    sigs.shift()
  }
  return {
    stack,
    sigs,
    index: stack.length - 1,
    maxSteps
  }
}

export function canUndoCanvasHistory(history, currentCanvas = null) {
  if (!history || !Array.isArray(history.stack) || !history.stack.length) return false
  if (history.index > 0) return true
  if (currentCanvas) {
    return canvasSnapshotSignature(currentCanvas) !== history.sigs[history.index]
  }
  return false
}

export function canRedoCanvasHistory(history, currentCanvas = null) {
  if (!history || !Array.isArray(history.stack) || !history.stack.length) return false
  if (currentCanvas && canvasSnapshotSignature(currentCanvas) !== history.sigs[history.index]) {
    return false
  }
  return history.index < history.stack.length - 1
}

export function stepCanvasUndo(history, currentCanvas = null) {
  if (!history || !Array.isArray(history.stack) || !history.stack.length) {
    return { history, snapshot: null }
  }
  let working = history
  if (currentCanvas) {
    const liveSig = canvasSnapshotSignature(currentCanvas)
    if (liveSig !== working.sigs[working.index]) {
      working = commitCanvasHistory(working, currentCanvas)
    }
  }
  if (working.index <= 0) {
    return { history: working, snapshot: null }
  }
  const nextIndex = working.index - 1
  return {
    history: {
      ...working,
      index: nextIndex
    },
    snapshot: cloneCanvasData(working.stack[nextIndex])
  }
}

export function stepCanvasRedo(history, currentCanvas = null) {
  if (!canRedoCanvasHistory(history, currentCanvas)) {
    return { history, snapshot: null }
  }
  const nextIndex = history.index + 1
  return {
    history: {
      ...history,
      index: nextIndex
    },
    snapshot: cloneCanvasData(history.stack[nextIndex])
  }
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

function clampCoord(val, fallback = 0) {
  const num = Number(val)
  if (!Number.isFinite(num)) return fallback
  return Math.max(-50000, Math.min(50000, Math.round(num * 10) / 10))
}

const TOPOLOGY_ID_RE = /^[a-zA-Z0-9_-]{1,64}$/
const VALID_ICON_SOURCES = new Set(['builtin', 'imported', 'uploads'])
const VALID_ICON_EXTS = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'ico', 'svg'])

function normalizeTopologyId(raw, prefix, usedSet) {
  const trimmed = String(raw || '').trim()
  if (TOPOLOGY_ID_RE.test(trimmed) && !usedSet.has(trimmed)) {
    usedSet.add(trimmed)
    return trimmed
  }
  for (let i = 0; i < 64; i++) {
    const candidate = createTopologyId(prefix)
    if (TOPOLOGY_ID_RE.test(candidate) && !usedSet.has(candidate)) {
      usedSet.add(candidate)
      return candidate
    }
  }
  const fallback = `${prefix}_${usedSet.size + 1}`
  usedSet.add(fallback)
  return fallback
}

function cleanHttpUrl(raw) {
  const s = String(raw || '').trim()
  if (!s || s.length > 512 || /[\r\n]/.test(s)) return ''
  const tryParse = candidate => {
    try {
      const u = new URL(candidate)
      if ((u.protocol === 'http:' || u.protocol === 'https:') && u.host) return candidate
    } catch {
      // Ignore parse failures
    }
    return ''
  }
  const direct = tryParse(s)
  if (direct) return direct
  if (!s.includes('://') && !/[\s]/.test(s) && s.length + 7 <= 512) {
    return tryParse(`http://${s}`)
  }
  return ''
}

function cleanIconRef(raw) {
  const s = String(raw || '').trim()
  if (!s.startsWith('/icons/') || s.length > 256) return ''
  const rel = s.slice('/icons/'.length)
  if (!rel || rel.length > 1024 || rel.startsWith('/') || rel.endsWith('/') || rel.includes('//')) return ''
  if (/[\\:%?#\u0000-\u001f\u007f]/.test(rel) || rel.includes('/.')) return ''
  const segments = rel.split('/')
  if (segments.length < 2) return ''
  if (!VALID_ICON_SOURCES.has(segments[0])) return ''
  for (const seg of segments) {
    if (!seg || seg === '.' || seg === '..') return ''
  }
  const base = segments[segments.length - 1]
  if (base.trim() !== base) return ''
  const dot = base.lastIndexOf('.')
  if (dot <= 0) return ''
  const ext = base.slice(dot + 1).toLowerCase()
  if (!VALID_ICON_EXTS.has(ext)) return ''
  return '/icons/' + rel
}

export function sanitizeCanvasForSave(canvas, index = 0, usedCanvasIds = new Set()) {
  const name = String(canvas?.name || '').trim().slice(0, 64) || `网络拓扑 ${index + 1}`
  const description = String(canvas?.description || '').trim().slice(0, 200)
  const vpRaw = canvas?.viewport || {}
  const zoomNum = Number(vpRaw.zoom)
  const viewport = {
    x: clampCoord(vpRaw.x, 0),
    y: clampCoord(vpRaw.y, 0),
    zoom: Number.isFinite(zoomNum) && zoomNum > 0 ? Math.max(0.2, Math.min(3, zoomNum)) : 1
  }

  const usedZoneIds = new Set()
  const zones = (Array.isArray(canvas?.zones) ? canvas.zones : []).slice(0, 40).map(z => ({
    id: normalizeTopologyId(z?.id, 'zone', usedZoneIds),
    title: String(z?.title || '').trim().slice(0, 64) || '未命名区域',
    x: clampCoord(z?.x, 0),
    y: clampCoord(z?.y, 0),
    width: Math.max(120, Math.min(8000, clampCoord(z?.width, 360))),
    height: Math.max(80, Math.min(8000, clampCoord(z?.height, 220))),
    color: TOPOLOGY_COLOR_MAP[z?.color] ? z.color : 'brand'
  }))

  const usedNodeIds = new Set()
  const nodeIdMap = new Map()
  const portIdMapByNode = new Map()
  const portSetByNode = new Map()
  const nodes = (Array.isArray(canvas?.nodes) ? canvas.nodes : []).slice(0, 200).map((n, ni) => {
    const type = TOPOLOGY_NODE_TYPE_MAP[n?.type] ? n.type : 'custom'
    const meta = TOPOLOGY_NODE_TYPE_MAP[type]
    const rawNid = String(n?.id || '').trim()
    const nid = normalizeTopologyId(rawNid, 'node', usedNodeIds)
    if (rawNid && !nodeIdMap.has(rawNid)) nodeIdMap.set(rawNid, nid)
    nodeIdMap.set(nid, nid)

    const usedPortIds = new Set()
    const pMap = new Map()
    const ports = (Array.isArray(n?.ports) ? n.ports : []).slice(0, MAX_PORTS_PER_NODE).map((p, pi) => {
      const rawPid = String(p?.id || '').trim()
      const pid = normalizeTopologyId(rawPid, 'port', usedPortIds)
      if (rawPid && !pMap.has(rawPid)) pMap.set(rawPid, pid)
      pMap.set(pid, pid)
      return {
        id: pid,
        name: String(p?.name || '').trim().slice(0, 24) || buildNextPort(type, pi).name,
        role: normalizePortRole(p?.role),
        rate: String(p?.rate || '').trim().slice(0, 24)
      }
    })
    portIdMapByNode.set(nid, pMap)
    portSetByNode.set(nid, new Set(ports.map(p => p.id)))
    return {
      id: nid,
      type,
      name: String(n?.name || '').trim().slice(0, 64) || meta.defaultName || `设备 ${ni + 1}`,
      subtitle: String(n?.subtitle || '').trim().slice(0, 80),
      ip: String(n?.ip || '').trim().slice(0, 80),
      icon: cleanIconRef(n?.icon),
      color: TOPOLOGY_COLOR_MAP[n?.color] ? n.color : meta.defaultColor,
      size: n?.size === 'compact' ? 'compact' : 'normal',
      url: cleanHttpUrl(n?.url),
      notes: String(n?.notes || '').trim().slice(0, 500),
      x: clampCoord(n?.x, 0),
      y: clampCoord(n?.y, 0),
      ports
    }
  })

  const validPorts = new Set(['top', 'right', 'bottom', 'left'])
  const validStyles = new Set(['orthogonal', 'bezier', 'straight'])
  const usedEdgeIds = new Set()
  const edges = []
  for (const e of (Array.isArray(canvas?.edges) ? canvas.edges : [])) {
    if (!e || edges.length >= 400) break
    const src = nodeIdMap.get(String(e.source || '').trim()) || ''
    const dst = nodeIdMap.get(String(e.target || '').trim()) || ''
    if (!src || !dst || src === dst || !portSetByNode.has(src) || !portSetByNode.has(dst)) continue
    const srcPortMap = portIdMapByNode.get(src)
    const dstPortMap = portIdMapByNode.get(dst)
    const srcPorts = portSetByNode.get(src)
    const dstPorts = portSetByNode.get(dst)
    const rawSrcIface = String(e.source_interface_id || '').trim()
    const rawDstIface = String(e.target_interface_id || '').trim()
    const resolvedSrcIface = rawSrcIface ? (srcPortMap?.get(rawSrcIface) || '') : ''
    const resolvedDstIface = rawDstIface ? (dstPortMap?.get(rawDstIface) || '') : ''
    edges.push({
      id: normalizeTopologyId(e.id, 'edge', usedEdgeIds),
      source: src,
      source_port: validPorts.has(e.source_port) ? e.source_port : 'right',
      source_interface_id: resolvedSrcIface && srcPorts.has(resolvedSrcIface) ? resolvedSrcIface : '',
      target: dst,
      target_port: validPorts.has(e.target_port) ? e.target_port : 'left',
      target_interface_id: resolvedDstIface && dstPorts.has(resolvedDstIface) ? resolvedDstIface : '',
      label: String(e.label || '').trim().slice(0, 48),
      style: validStyles.has(e.style) ? e.style : 'orthogonal',
      dashed: Boolean(e.dashed),
      animated: Boolean(e.animated),
      color: TOPOLOGY_COLOR_MAP[e.color] ? e.color : 'brand'
    })
  }

  return {
    id: normalizeTopologyId(canvas?.id, 'canvas', usedCanvasIds),
    name,
    description,
    updated_at: new Date().toISOString(),
    viewport,
    zones,
    nodes,
    edges
  }
}

export function sanitizeDocumentForSave(canvases, activeCanvasId = '') {
  const rawList = Array.isArray(canvases) && canvases.length
    ? canvases.slice(0, 32)
    : [createEmptyCanvas('家庭网络拓扑', '记录家庭网络结构与设备连接关系')]
  const usedCanvasIds = new Set()
  const canvasIdMap = new Map()
  const cleaned = rawList.map((c, idx) => {
    const rawId = String(c?.id || '').trim()
    const item = sanitizeCanvasForSave(c, idx, usedCanvasIds)
    if (rawId && !canvasIdMap.has(rawId)) canvasIdMap.set(rawId, item.id)
    canvasIdMap.set(item.id, item.id)
    return item
  })
  const mappedActive = canvasIdMap.get(String(activeCanvasId || '').trim())
  return {
    version: 1,
    active_canvas_id: mappedActive || cleaned[0].id,
    canvases: cleaned
  }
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
  const sanitized = sanitizeCanvasForSave(rawCanvas, 0)
  const cloned = duplicateCanvas(sanitized)
  cloned.name = String(rawCanvas.name || '导入的拓扑图').trim().slice(0, 64) || '导入的拓扑图'
  return cloned
}
