import test from 'node:test'
import assert from 'node:assert/strict'
import {
  canRedoCanvasHistory,
  canUndoCanvasHistory,
  commitCanvasHistory,
  computeEdgePath,
  computeFitViewport,
  computeMarqueeSelection,
  computeSelectionBounds,
  createCanvasHistory,
  createDefaultPorts,
  createEmptyCanvas,
  createHomeTemplateCanvas,
  documentCanvasesSignature,
  duplicateCanvas,
  exportCanvasToJSON,
  findInterfaceAtWorldPoint,
  getInterfacePortPosition,
  getNodePortLayout,
  getPortPosition,
  parseImportedCanvasJSON,
  resizeNodePorts,
  sanitizeCanvasForSave,
  sanitizeDocumentForSave,
  snapValue,
  stepCanvasRedo,
  stepCanvasUndo
} from './topology.js'

test('snapValue snaps to grid when enabled and rounds cleanly when disabled', () => {
  assert.equal(snapValue(33, true, 20), 40)
  assert.equal(snapValue(29, true, 20), 20)
  assert.equal(snapValue(33.46, false, 20), 33.5)
})

test('getPortPosition and computeEdgePath produce valid SVG paths for side and interface ports', () => {
  const a = { id: 'a', type: 'modem', x: 100, y: 100, size: 'normal', ports: createDefaultPorts('modem') }
  const b = { id: 'b', type: 'vm', x: 120, y: 320, size: 'normal', ports: createDefaultPorts('vm') }

  const pRight = getPortPosition({ id: 'plain', x: 100, y: 100, size: 'normal' }, 'right')
  assert.deepEqual(pRight, { x: 312, y: 141 })

  const ifacePos = getInterfacePortPosition(a, a.ports[1].id, 'bottom')
  assert.ok(ifacePos && Number.isFinite(ifacePos.x) && Number.isFinite(ifacePos.y))

  for (const style of ['orthogonal', 'bezier', 'straight']) {
    const res = computeEdgePath(a, 'bottom', b, 'top', style, a.ports[1].id, b.ports[0].id)
    assert.ok(res.d.startsWith('M '), `expected SVG path for ${style}`)
    assert.ok(Number.isFinite(res.labelX) && Number.isFinite(res.labelY))
  }
})

test('resizeNodePorts grows, shrinks, clamps and reports removed port ids', () => {
  const vm = { id: 'vm1', type: 'vm', ports: createDefaultPorts('vm') }
  assert.equal(vm.ports.length, 2)

  const grown = resizeNodePorts(vm, 5)
  assert.equal(grown.ports.length, 5)
  assert.equal(grown.removedIds.length, 0)
  assert.equal(grown.ports[4].name, 'eth4')

  const shrunk = resizeNodePorts({ ...vm, ports: grown.ports }, 2)
  assert.equal(shrunk.ports.length, 2)
  assert.equal(shrunk.removedIds.length, 3)

  const layout16 = getNodePortLayout({ type: 'switch', size: 'normal', ports: resizeNodePorts(vm, 16).ports })
  assert.equal(layout16.rows, 2)
  assert.equal(layout16.cols, 8)
})

test('template canvas, duplicateCanvas, and JSON export/import preserve VM nodes and port mappings', () => {
  const template = createHomeTemplateCanvas('我家测试拓扑')
  assert.equal(template.nodes.length, 7)
  assert.equal(template.edges.length, 6)
  assert.equal(template.zones.length, 3)
  assert.ok(template.nodes.some(n => n.type === 'vm'))

  const copy = duplicateCanvas(template)
  assert.notEqual(copy.id, template.id)
  assert.equal(copy.nodes.length, template.nodes.length)
  assert.equal(copy.edges.length, template.edges.length)

  const nodeMap = new Map(copy.nodes.map(n => [n.id, new Set((n.ports || []).map(p => p.id))]))
  for (const edge of copy.edges) {
    assert.ok(nodeMap.has(edge.source))
    assert.ok(nodeMap.has(edge.target))
    if (edge.source_interface_id) {
      assert.ok(nodeMap.get(edge.source).has(edge.source_interface_id))
    }
    if (edge.target_interface_id) {
      assert.ok(nodeMap.get(edge.target).has(edge.target_interface_id))
    }
  }

  const json = exportCanvasToJSON(template)
  const imported = parseImportedCanvasJSON(json)
  assert.equal(imported.name, '我家测试拓扑')
  assert.equal(imported.nodes.length, template.nodes.length)
  assert.equal(imported.edges.length, template.edges.length)
})

test('computeFitViewport centers content inside container bounds', () => {
  const template = createHomeTemplateCanvas()
  const vp = computeFitViewport(template, 1200, 720)
  assert.ok(vp.zoom >= 0.22 && vp.zoom <= 1.25)
  assert.ok(Number.isFinite(vp.x) && Number.isFinite(vp.y))
  const mobileVp = computeFitViewport(template, 356, 680)
  assert.ok(mobileVp.zoom >= 0.22 && mobileVp.zoom < 0.35)
})

test('findInterfaceAtWorldPoint hits exact interface slot across single and multi-row port bars', () => {
  const sw = {
    id: 'sw1',
    type: 'switch',
    size: 'normal',
    x: 100,
    y: 200,
    ports: resizeNodePorts({ type: 'switch', ports: [] }, 16).ports
  }
  const posP3 = getInterfacePortPosition(sw, sw.ports[2].id, 'bottom')
  // Hit first row P3 (approx 42px above bottom of 2-row bar)
  const hitRow1 = findInterfaceAtWorldPoint(sw, { x: posP3.x, y: posP3.y - 54 })
  assert.equal(hitRow1?.id, sw.ports[2].id)
  // Hit second row P11 (same column 2, row 2 -> index 10)
  const hitRow2 = findInterfaceAtWorldPoint(sw, { x: posP3.x, y: posP3.y - 18 })
  assert.equal(hitRow2?.id, sw.ports[10].id)
  // Outside node returns null
  assert.equal(findInterfaceAtWorldPoint(sw, { x: 20, y: 20 }), null)
})

test('sanitizeCanvasForSave and parseImportedCanvasJSON clean empty names, unsafe URLs, and invalid coords', () => {
  const dirtyRaw = JSON.stringify({
    canvas: {
      name: '   ',
      nodes: [
        {
          id: 'n1',
          type: 'vm',
          name: '   ',
          url: 'javascript:alert(1)',
          icon: '/icons/../secret.svg',
          x: 'not-a-number',
          y: 120,
          ports: [{ id: 'p1', name: '  ', rate: '2.5G' }]
        }
      ],
      edges: [
        { id: 'e1', source: 'n1', target: 'missing' }
      ]
    }
  })
  const imported = parseImportedCanvasJSON(dirtyRaw)
  assert.equal(imported.name, '导入的拓扑图')
  assert.equal(imported.nodes[0].name, '虚拟机')
  assert.equal(imported.nodes[0].url, '')
  assert.equal(imported.nodes[0].icon, '')
  assert.equal(imported.nodes[0].x, 0)
  assert.equal(imported.nodes[0].ports[0].name, 'eth0')
  assert.equal(imported.edges.length, 0)

  const saved = sanitizeCanvasForSave({ id: 'c1', name: '', nodes: [{ id: 'a', type: 'router', name: '' }], edges: [], zones: [] }, 0)
  assert.equal(saved.name, '网络拓扑 1')
  assert.equal(saved.nodes[0].name, '主路由')
})

test('Word-style canvas history supports multi-step undo, redo, live uncommitted capture, and branch truncation', () => {
  const canvas = createEmptyCanvas('历史测试画布')
  const baselineDocSig = documentCanvasesSignature([canvas])
  let history = createCanvasHistory(canvas, 5)

  assert.equal(canUndoCanvasHistory(history, canvas), false)
  assert.equal(canRedoCanvasHistory(history, canvas), false)

  // Step 1: Add router node
  canvas.nodes.push({ id: 'n1', type: 'router', name: '主路由', x: 100, y: 100, ports: [] })
  history = commitCanvasHistory(history, canvas)
  assert.equal(canUndoCanvasHistory(history, canvas), true)
  assert.equal(canRedoCanvasHistory(history, canvas), false)
  assert.notEqual(documentCanvasesSignature([canvas]), baselineDocSig)

  // Step 2: Add VM node
  canvas.nodes.push({ id: 'n2', type: 'vm', name: 'OpenWrt VM', x: 100, y: 280, ports: [] })
  history = commitCanvasHistory(history, canvas)
  assert.equal(history.stack.length, 3)
  assert.equal(history.index, 2)

  // Simulate live uncommitted input change (e.g. typing in inspector before blur) then pressing Ctrl+Z
  canvas.nodes[1].name = 'OpenWrt VM 正在输入'
  assert.equal(canUndoCanvasHistory(history, canvas), true)
  let res = stepCanvasUndo(history, canvas)
  history = res.history
  Object.assign(canvas, res.snapshot)
  // First undo reverts the uncommitted typing back to committed Step 2 ('OpenWrt VM')
  assert.equal(canvas.nodes.length, 2)
  assert.equal(canvas.nodes[1].name, 'OpenWrt VM')
  assert.equal(canRedoCanvasHistory(history, canvas), true)

  // Redo restores the uncommitted typing ('OpenWrt VM 正在输入')!
  res = stepCanvasRedo(history, canvas)
  history = res.history
  Object.assign(canvas, res.snapshot)
  assert.equal(canvas.nodes[1].name, 'OpenWrt VM 正在输入')

  // Undo 3 times all the way back to initial empty baseline
  for (let i = 0; i < 3; i++) {
    res = stepCanvasUndo(history, canvas)
    history = res.history
    Object.assign(canvas, res.snapshot)
  }
  assert.equal(canvas.nodes.length, 0)
  assert.equal(canUndoCanvasHistory(history, canvas), false)
  assert.equal(canRedoCanvasHistory(history, canvas), true)
  // Signature matches initial saved baseline again (not dirty!)
  assert.equal(documentCanvasesSignature([canvas]), baselineDocSig)

  // Step forward once, then make a new edit -> forward branch is truncated cleanly
  res = stepCanvasRedo(history, canvas)
  history = res.history
  Object.assign(canvas, res.snapshot)
  assert.equal(canvas.nodes.length, 1)

  canvas.nodes.push({ id: 'n_branch', type: 'nas', name: '新分支 NAS', x: 380, y: 100, ports: [] })
  history = commitCanvasHistory(history, canvas)
  assert.equal(canRedoCanvasHistory(history, canvas), false)
  assert.equal(history.stack.length, 3)
})

test('computeMarqueeSelection and computeSelectionBounds accurately hit nodes, zones, and bounding frame', () => {
  const canvas = {
    zones: [
      { id: 'z1', title: '弱电箱', x: 60, y: 40, width: 520, height: 220 },
      { id: 'z2', title: '书房', x: 700, y: 40, width: 320, height: 220 }
    ],
    nodes: [
      { id: 'n1', type: 'modem', name: '光猫', x: 100, y: 100, ports: [] },
      { id: 'n2', type: 'router', name: '主路由', x: 340, y: 100, ports: [] },
      { id: 'n3', type: 'nas', name: 'NAS', x: 760, y: 100, ports: [] }
    ]
  }
  // Box covering n1 and n2 inside z1 without hitting z1 header at (68,48) -> selects only n1 and n2
  const inner = computeMarqueeSelection(canvas, { x1: 90, y1: 90, x2: 560, y2: 200 })
  assert.deepEqual(inner.nodeIds, ['n1', 'n2'])
  assert.deepEqual(inner.zoneIds, [])

  // Box enclosing entire z1 -> selects n1, n2 AND z1
  const fullZone = computeMarqueeSelection(canvas, { x1: 40, y1: 20, x2: 600, y2: 280 })
  assert.deepEqual(fullZone.nodeIds, ['n1', 'n2'])
  assert.deepEqual(fullZone.zoneIds, ['z1'])

  const bounds = computeSelectionBounds(canvas, inner.nodeIds, inner.zoneIds)
  assert.ok(bounds && bounds.x === 100 && bounds.y === 100 && bounds.width === 452 && bounds.height === 82)
})

test('sanitizeDocumentForSave repairs invalid/duplicate IDs, unsafe icon paths, and bare host URLs', () => {
  const dirtyDoc = sanitizeDocumentForSave([
    {
      id: '画布 一',
      name: '测试画布',
      zones: [
        { id: 'dup_z', title: '区域1', x: 0, y: 0, width: 100, height: 60 },
        { id: 'dup_z', title: '区域2', x: 200, y: 0, width: 300, height: 200 }
      ],
      nodes: [
        {
          id: '路由 1',
          type: 'router',
          name: '主路由',
          url: '192.168.1.1:8080',
          icon: '/icons/builtin/network.svg',
          x: 40,
          y: 40,
          ports: [{ id: '网口 1', name: 'LAN1', role: 'WAN', rate: '2.5G' }]
        },
        {
          id: 'node_nas',
          type: 'nas',
          name: 'NAS',
          url: 'javascript:alert(1)',
          icon: '/icons/uploads/bad%20name.png',
          x: 340,
          y: 40,
          ports: [{ id: 'p1', name: 'LAN1', role: 'lan', rate: '2.5G' }, { id: 'p1', name: 'LAN2', role: 'invalid', rate: '2.5G' }]
        }
      ],
      edges: [
        {
          id: '边 1',
          source: '路由 1',
          source_interface_id: '网口 1',
          target: 'node_nas',
          target_interface_id: 'p1'
        }
      ]
    },
    {
      id: '画布 一',
      name: '第二张画布',
      zones: [],
      nodes: [],
      edges: []
    }
  ], '画布 一')

  assert.equal(dirtyDoc.canvases.length, 2)
  const [c1, c2] = dirtyDoc.canvases
  assert.match(c1.id, /^[a-zA-Z0-9_-]{1,64}$/)
  assert.match(c2.id, /^[a-zA-Z0-9_-]{1,64}$/)
  assert.notEqual(c1.id, c2.id)
  assert.equal(dirtyDoc.active_canvas_id, c1.id)
  assert.notEqual(c1.zones[0].id, c1.zones[1].id)
  assert.equal(c1.zones[0].width, 120)
  assert.equal(c1.zones[0].height, 80)
  assert.equal(c1.nodes[0].url, 'http://192.168.1.1:8080')
  assert.equal(c1.nodes[0].icon, '/icons/builtin/network.svg')
  assert.equal(c1.nodes[1].url, '')
  assert.equal(c1.nodes[1].icon, '')
  assert.notEqual(c1.nodes[1].ports[0].id, c1.nodes[1].ports[1].id)
  assert.equal(c1.nodes[0].ports[0].role, 'wan')
  assert.equal(c1.nodes[1].ports[0].role, 'lan')
  assert.equal(c1.nodes[1].ports[1].role, '')
  assert.equal(c1.edges.length, 1)
  assert.equal(c1.edges[0].source, c1.nodes[0].id)
  assert.equal(c1.edges[0].source_interface_id, c1.nodes[0].ports[0].id)
  assert.equal(c1.edges[0].target, c1.nodes[1].id)
  assert.equal(c1.edges[0].target_interface_id, c1.nodes[1].ports[0].id)
})
