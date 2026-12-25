export const TOPOLOGY_AI_HISTORY_KEY = 'gatehome.topology.ai.history.v1'
export const LEGACY_TOPOLOGY_AI_SESSION_KEY = 'gatehome.topology.ai.threads.v1'

const MAX_CONVERSATIONS = 30
const MAX_MESSAGES_PER_CONVERSATION = 36
const MAX_STORAGE_BYTES = 1_800_000

function defaultStorage() {
  return typeof globalThis !== 'undefined' && globalThis.localStorage ? globalThis.localStorage : null
}

export function sanitizeHistoryMessage(m) {
  if (!m || (m.role !== 'user' && m.role !== 'assistant') || m.streaming) return null
  const content = String(m.content || '').trim()
  if (!content) return null
  return {
    id: String(m.id || ''),
    role: m.role,
    content,
    displayContent: String(m.displayContent || ''),
    selectionTag: String(m.selectionTag || ''),
    model: String(m.model || ''),
    hint: String(m.hint || ''),
    canvas: m.canvas && typeof m.canvas === 'object' ? m.canvas : null,
    canvasSig: String(m.canvasSig || ''),
    summary: m.summary && typeof m.summary === 'object' ? m.summary : null
  }
}

export function normalizeConversationEntry(raw) {
  if (!raw || typeof raw !== 'object' || !raw.id || !Array.isArray(raw.messages)) return null
  const messages = raw.messages
    .map(sanitizeHistoryMessage)
    .filter(Boolean)
    .slice(-MAX_MESSAGES_PER_CONVERSATION)
  if (!messages.length) return null
  const firstUser = messages.find(m => m.role === 'user')
  const fallbackTitle = (firstUser?.displayContent || firstUser?.content || '拓扑编排对话')
    .replace(/\s+/g, ' ')
    .slice(0, 48)
  return {
    id: String(raw.id),
    canvasId: String(raw.canvasId || ''),
    canvasName: String(raw.canvasName || '').slice(0, 64),
    title: String(raw.title || fallbackTitle).replace(/\s+/g, ' ').slice(0, 64),
    provider: String(raw.provider || ''),
    binding: String(raw.binding || ''),
    model: String(raw.model || ''),
    updated: Number.isFinite(raw.updated) ? raw.updated : Date.now(),
    messages
  }
}

export function readTopologyAIHistory(storage = defaultStorage()) {
  if (!storage) return []
  try {
    const raw = storage.getItem(TOPOLOGY_AI_HISTORY_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .map(normalizeConversationEntry)
      .filter(Boolean)
      .sort((a, b) => b.updated - a.updated)
      .slice(0, MAX_CONVERSATIONS)
  } catch {
    return []
  }
}

function trimToStorageBudget(entries, maxBytes = MAX_STORAGE_BYTES) {
  const list = entries.slice(0, MAX_CONVERSATIONS).map(row => ({
    ...row,
    messages: row.messages.map(m => ({ ...m }))
  }))
  if (JSON.stringify(list).length <= maxBytes) return list

  // First pass: keep text in older conversations while pruning heavy canvas snapshots from oldest rows
  for (let i = list.length - 1; i >= 1; i--) {
    let changed = false
    for (const msg of list[i].messages) {
      if (msg.canvas) {
        msg.canvas = null
        changed = true
      }
    }
    if (changed && JSON.stringify(list).length <= maxBytes) return list
  }

  // Second pass: drop oldest conversations until within budget (always keeping at least the newest)
  while (list.length > 1 && JSON.stringify(list).length > maxBytes) {
    list.pop()
  }
  return list
}

export function writeTopologyAIHistory(entries, storage = defaultStorage(), maxBytes = MAX_STORAGE_BYTES) {
  const cleaned = entries
    .map(normalizeConversationEntry)
    .filter(Boolean)
    .sort((a, b) => b.updated - a.updated)
  const bounded = trimToStorageBudget(cleaned, maxBytes)
  if (storage) {
    try {
      storage.setItem(TOPOLOGY_AI_HISTORY_KEY, JSON.stringify(bounded))
    } catch {
      // Keep in-memory history even when storage quota is unavailable
    }
  }
  return bounded
}

export function upsertTopologyAIConversation(existingList, entry, storage = defaultStorage(), maxBytes = MAX_STORAGE_BYTES) {
  const normalized = normalizeConversationEntry(entry)
  const base = Array.isArray(existingList) ? existingList : readTopologyAIHistory(storage)
  if (!normalized) return base
  const filtered = base.filter(row => row.id !== normalized.id)
  filtered.unshift(normalized)
  return writeTopologyAIHistory(filtered, storage, maxBytes)
}

export function removeTopologyAIConversation(existingList, conversationId, storage = defaultStorage()) {
  const base = Array.isArray(existingList) ? existingList : readTopologyAIHistory(storage)
  const filtered = base.filter(row => row.id !== conversationId)
  return writeTopologyAIHistory(filtered, storage)
}

export function clearTopologyAIHistory(storage = defaultStorage()) {
  if (storage) {
    try {
      storage.removeItem(TOPOLOGY_AI_HISTORY_KEY)
    } catch {
      // Ignore storage failures
    }
  }
  try {
    if (typeof globalThis !== 'undefined' && globalThis.sessionStorage) {
      globalThis.sessionStorage.removeItem(LEGACY_TOPOLOGY_AI_SESSION_KEY)
    }
  } catch {
    // Ignore storage failures
  }
  return []
}
