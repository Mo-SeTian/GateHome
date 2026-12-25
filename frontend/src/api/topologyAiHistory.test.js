import test from 'node:test'
import assert from 'node:assert/strict'
import {
  TOPOLOGY_AI_HISTORY_KEY,
  clearTopologyAIHistory,
  readTopologyAIHistory,
  removeTopologyAIConversation,
  upsertTopologyAIConversation
} from './topologyAiHistory.js'

function createMemoryStorage() {
  const map = new Map()
  return {
    getItem: key => (map.has(key) ? map.get(key) : null),
    setItem: (key, val) => map.set(key, String(val)),
    removeItem: key => map.delete(key)
  }
}

test('upsert, read, sort, remove, and clear persist topology AI chat history cleanly', () => {
  const storage = createMemoryStorage()
  let list = readTopologyAIHistory(storage)
  assert.deepEqual(list, [])

  list = upsertTopologyAIConversation(list, {
    id: 'conv_1',
    canvasId: 'home-network',
    canvasName: '家庭网络拓扑',
    title: '生成光猫主路由交换机拓扑',
    provider: 'default',
    model: 'gpt-4o',
    updated: 1000,
    messages: [
      { id: 'm1', role: 'user', content: '生成光猫主路由交换机拓扑', displayContent: '生成光猫主路由交换机拓扑' },
      { id: 'm2', role: 'assistant', content: '已生成基础家庭拓扑', canvas: { id: 'home-network', nodes: [{ id: 'n1', name: '主路由' }] } },
      { id: 'm3', role: 'assistant', content: '半截流式消息', streaming: true }
    ]
  }, storage)

  assert.equal(list.length, 1)
  // Streaming message must be stripped on persist
  assert.equal(list[0].messages.length, 2)

  list = upsertTopologyAIConversation(list, {
    id: 'conv_2',
    canvasId: 'office-net',
    canvasName: '办公室方案',
    updated: 2000,
    messages: [
      { id: 'm4', role: 'user', content: '规划三层办公网' },
      { id: 'm5', role: 'assistant', content: '已完成三层办公网规划' }
    ]
  }, storage)

  const reloaded = readTopologyAIHistory(storage)
  assert.equal(reloaded.length, 2)
  assert.equal(reloaded[0].id, 'conv_2')
  assert.equal(reloaded[0].title, '规划三层办公网')
  assert.equal(reloaded[1].id, 'conv_1')

  // Remove one entry
  const afterRemove = removeTopologyAIConversation(reloaded, 'conv_2', storage)
  assert.equal(afterRemove.length, 1)
  assert.equal(afterRemove[0].id, 'conv_1')

  // Clear all
  const cleared = clearTopologyAIHistory(storage)
  assert.deepEqual(cleared, [])
  assert.equal(storage.getItem(TOPOLOGY_AI_HISTORY_KEY), null)
})

test('storage budget prunes older canvas snapshots before dropping conversation text', () => {
  const storage = createMemoryStorage()
  const bigCanvas = { id: 'c1', nodes: Array.from({ length: 40 }, (_, i) => ({ id: `n${i}`, name: `设备-${i}`, notes: 'x'.repeat(100) })) }

  let list = upsertTopologyAIConversation([], {
    id: 'conv_old',
    canvasId: 'c1',
    updated: 1000,
    messages: [
      { id: 'u1', role: 'user', content: '旧对话问题' },
      { id: 'a1', role: 'assistant', content: '旧对话回复', canvas: bigCanvas }
    ]
  }, storage, 9000)

  list = upsertTopologyAIConversation(list, {
    id: 'conv_new',
    canvasId: 'c1',
    updated: 2000,
    messages: [
      { id: 'u2', role: 'user', content: '新对话问题' },
      { id: 'a2', role: 'assistant', content: '新对话回复', canvas: bigCanvas }
    ]
  }, storage, 9000)

  assert.equal(list.length, 2)
  assert.equal(list[0].id, 'conv_new')
  assert.ok(list[0].messages[1].canvas, 'newest conversation keeps its canvas snapshot')
  assert.equal(list[1].id, 'conv_old')
  assert.equal(list[1].messages[1].canvas, null, 'older conversation prunes heavy canvas snapshot to fit budget')
  assert.equal(list[1].messages[1].content, '旧对话回复', 'older conversation text is preserved')
})
