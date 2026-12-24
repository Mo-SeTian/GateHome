import test from 'node:test'
import assert from 'node:assert/strict'
import {
  computeEdgePath,
  computeFitViewport,
  createDefaultPorts,
  createHomeTemplateCanvas,
  duplicateCanvas,
  exportCanvasToJSON,
  getInterfacePortPosition,
  getNodePortLayout,
  getPortPosition,
  parseImportedCanvasJSON,
  resizeNodePorts,
  snapValue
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
