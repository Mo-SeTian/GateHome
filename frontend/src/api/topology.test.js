import test from 'node:test'
import assert from 'node:assert/strict'
import {
  computeEdgePath,
  computeFitViewport,
  createHomeTemplateCanvas,
  duplicateCanvas,
  exportCanvasToJSON,
  getPortPosition,
  parseImportedCanvasJSON,
  snapValue
} from './topology.js'

test('snapValue snaps to grid when enabled and rounds cleanly when disabled', () => {
  assert.equal(snapValue(33, true, 20), 40)
  assert.equal(snapValue(29, true, 20), 20)
  assert.equal(snapValue(33.46, false, 20), 33.5)
})

test('getPortPosition and computeEdgePath produce valid SVG paths', () => {
  const a = { id: 'a', x: 100, y: 100, size: 'normal' }
  const b = { id: 'b', x: 500, y: 220, size: 'compact' }

  const pRight = getPortPosition(a, 'right')
  assert.deepEqual(pRight, { x: 312, y: 141 })

  for (const style of ['orthogonal', 'bezier', 'straight']) {
    const res = computeEdgePath(a, 'right', b, 'left', style)
    assert.ok(res.d.startsWith('M '), `expected SVG path for ${style}`)
    assert.ok(Number.isFinite(res.labelX) && Number.isFinite(res.labelY))
  }
})

test('template canvas, duplicateCanvas, and JSON export/import preserve topology graph', () => {
  const template = createHomeTemplateCanvas('我家测试拓扑')
  assert.equal(template.nodes.length, 7)
  assert.equal(template.edges.length, 6)
  assert.equal(template.zones.length, 2)

  const copy = duplicateCanvas(template)
  assert.notEqual(copy.id, template.id)
  assert.equal(copy.nodes.length, template.nodes.length)
  assert.equal(copy.edges.length, template.edges.length)
  assert.notEqual(copy.nodes[0].id, template.nodes[0].id)

  const nodeIds = new Set(copy.nodes.map(n => n.id))
  for (const edge of copy.edges) {
    assert.ok(nodeIds.has(edge.source))
    assert.ok(nodeIds.has(edge.target))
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
