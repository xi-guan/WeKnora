import type { Message, SearchRow, StreamFrame, TokenUsage, ToolResultData } from '@/api/types'

// Who started a search: the model, the fork's forced first search, or one of the answer checks (quote, grounding, number, answer).
export type SearchOrigin = { by: 'model' } | { by: 'forced' } | { by: 'check'; check: string }

export type Step =
  | { kind: 'question'; id: string; text: string }
  | { kind: 'search'; id: string; origin: SearchOrigin; query: string; count: number; results: SearchRow[]; durationMs?: number; error?: string; running: boolean }
  | { kind: 'tool'; id: string; name: string; args: Record<string, unknown>; durationMs?: number; error?: string; running: boolean }
  | { kind: 'thinking'; id: string; eventId?: string; text: string; durationMs?: number; running: boolean }
  | { kind: 'note'; id: string; text: string }

export type Status = 'running' | 'done' | 'stopped' | 'error'

export interface Process {
  steps: Step[]
  // answer text as it streams, keyed by event id in arrival order; replaced by final_content on complete
  segments: { id: string; text: string }[]
  answer: string
  answerMs?: number
  totalMs?: number
  // model rounds of the agent loop
  rounds?: number
  usage?: TokenUsage
  status: Status
  error?: string
  assistantMessageId?: string
  title?: string
}

const CHECK_ID = /^([a-z]+)_check_\d+$/
export const QUOTE_CHECK_HEADING = '> ⚠ 原文核对'
export const SEARCH_TOOL = 'search_knowledge'

export function searchOrigin(toolCallId: string): SearchOrigin {
  if (toolCallId.startsWith('forced_search_')) return { by: 'forced' }
  const m = CHECK_ID.exec(toolCallId)
  return m ? { by: 'check', check: m[1]! } : { by: 'model' }
}

export function newProcess(question: string): Process {
  return { steps: [{ kind: 'question', id: 'question', text: question }], segments: [], answer: '', status: 'running' }
}

const str = (v: unknown) => (typeof v === 'string' ? v : '')
const num = (v: unknown) => (typeof v === 'number' ? v : undefined)

function toolStep(id: string, name: string, args: Record<string, unknown>): Step {
  return name === SEARCH_TOOL
    ? { kind: 'search', id, origin: searchOrigin(id), query: str(args.query), count: 0, results: [], running: true }
    : { kind: 'tool', id, name, args, running: true }
}

function finishTool(step: Step, data: ToolResultData, fallbackError: string) {
  if (step.kind !== 'search' && step.kind !== 'tool') return
  step.running = false
  step.durationMs = data.duration_ms
  step.error = data.success === false ? data.error || fallbackError || '失败' : undefined
  if (step.kind === 'search') {
    step.results = data.results ?? []
    step.count = data.count ?? step.results.length
    if (data.query) step.query = data.query
  }
}

const joined = (p: Process) => p.segments.map((s) => s.text).join('')

// applyFrame folds one stream frame into the process; frames of a replay (continue-stream) fold the same way.
export function applyFrame(p: Process, f: StreamFrame) {
  const data = f.data ?? {}
  const eventId = str(data.event_id)
  const content = f.content ?? ''
  switch (f.response_type) {
    case 'agent_query':
      p.assistantMessageId = str(data.assistant_message_id) || p.assistantMessageId
      break
    case 'thinking': {
      // the same event id comes back after its done frame when a held draft answer streams as thinking: that is a new step
      let step = p.steps.findLast((s): s is Extract<Step, { kind: 'thinking' }> => s.kind === 'thinking' && s.eventId === eventId)
      if (!step || (!step.running && content !== '')) {
        step = { kind: 'thinking', id: `${eventId}#${p.steps.length}`, eventId, text: '', running: true }
        p.steps.push(step)
      }
      step.text += content
      if (f.done) {
        step.running = false
        step.durationMs = num(data.duration_ms)
      }
      break
    }
    case 'answer': {
      let seg = p.segments.find((s) => s.id === eventId)
      if (!seg) {
        seg = { id: eventId, text: '' }
        p.segments.push(seg)
      }
      seg.text = data.replace ? content : seg.text + content
      if (f.done) p.answerMs = num(data.duration_ms) ?? p.answerMs
      p.answer = joined(p)
      break
    }
    case 'progress': {
      // a progress snapshot with an answer segment's id takes that text back
      const i = p.segments.findIndex((s) => s.id === eventId)
      if (i !== -1) {
        p.segments.splice(i, 1)
        p.answer = joined(p)
      }
      break
    }
    case 'tool_call': {
      const id = str(data.tool_call_id)
      if (!id || p.steps.some((s) => s.id === id)) break
      // answer text streamed before a tool call was a preamble, not the answer
      for (const seg of p.segments) if (seg.text.trim()) p.steps.push({ kind: 'note', id: `note-${seg.id}`, text: seg.text })
      p.segments = []
      p.answer = ''
      const args = (data.arguments ?? {}) as Record<string, unknown>
      p.steps.push(toolStep(id, str(data.tool_name), args))
      break
    }
    case 'tool_result': {
      const id = str(data.tool_call_id)
      let step = p.steps.find((s) => s.id === id)
      if (!step) {
        step = toolStep(id, str(data.tool_name), {})
        p.steps.push(step)
      }
      finishTool(step, data as ToolResultData, content)
      break
    }
    case 'complete':
      p.totalMs = num(data.total_duration_ms)
      p.rounds = num(data.total_steps)
      p.usage = (data.usage as TokenUsage | undefined) ?? p.usage
      if (typeof data.final_content === 'string') p.answer = data.final_content
      p.status = 'done'
      settle(p)
      break
    case 'error':
      if (data.tool_name) break
      p.status = 'error'
      p.error = content || str(data.error) || '出错了'
      settle(p)
      break
    case 'stop':
      p.status = 'stopped'
      settle(p)
      break
    case 'session_title':
      p.title = str(data.title) || content
      break
  }
}

const isCheck = (s?: Step) => s?.kind === 'search' && s.origin.by === 'check'

// isDraft tells the answer draft a check looked at: the stream sends it as thinking and storage keeps it as the round's text, with no flag in either
export function isDraft(steps: Step[], i: number): boolean {
  const s = steps[i]
  return (s?.kind === 'thinking' || s?.kind === 'note') && !isCheck(s) && isCheck(steps[i + 1])
}

// settle closes what a finished turn left open
function settle(p: Process) {
  for (const s of p.steps) if ('running' in s) s.running = false
}

// fromMessage rebuilds a stored answer's process; stored steps keep no thinking durations
export function fromMessage(question: string, m: Message): Process {
  const p = newProcess(question)
  p.assistantMessageId = m.id
  m.agent_steps?.forEach((st, i) => {
    if (st.reasoning_content?.trim()) p.steps.push({ kind: 'thinking', id: `stored-${i}`, text: st.reasoning_content, running: false })
    const calls = st.tool_calls ?? []
    if (st.thought?.trim() && calls.length > 0) p.steps.push({ kind: 'note', id: `stored-note-${i}`, text: st.thought })
    for (const c of calls) {
      const step = toolStep(c.id, c.name, c.args ?? {})
      finishTool(step, { ...(c.result?.data ?? {}), success: c.result?.success, error: c.result?.error, duration_ms: c.duration }, '')
      p.steps.push(step)
    }
  })
  p.answer = m.content
  p.totalMs = m.agent_duration_ms
  p.rounds = m.agent_steps?.length
  p.usage = m.usage
  p.status = m.is_completed === false ? 'running' : 'done'
  return p
}

export interface AnswerParts {
  body: string
  // lines of the quote check's note, without the "> - " prefix
  warnings: string[]
}

export function splitAnswer(text: string): AnswerParts {
  const at = text.indexOf(QUOTE_CHECK_HEADING)
  if (at === -1) return { body: text, warnings: [] }
  const warnings = text
    .slice(at + QUOTE_CHECK_HEADING.length)
    .split('\n')
    .map((l) => l.replace(/^>\s*-?\s*/, '').trim())
    .filter(Boolean)
  return { body: text.slice(0, at).trimEnd(), warnings }
}

const KB_TAG = /<kb\s[^>]*?chunk_id="([^"]+)"[^>]*\/?>/g

export function citedChunkIds(text: string): Set<string> {
  return new Set([...text.matchAll(KB_TAG)].map((m) => m[1]!))
}

export interface Material {
  title: string
  knowledgeId?: string
  chunks: (SearchRow & { cited: boolean })[]
}

const rowKey = (r: SearchRow) => r.chunk_id || `${r.knowledge_id}#${r.chunk_index}`

// materials is every passage the searches handed to the model, once each, grouped by document in first-seen order
export function materials(p: Process): Material[] {
  const cited = citedChunkIds(p.answer)
  const seen = new Set<string>()
  const byDoc = new Map<string, Material>()
  for (const s of p.steps) {
    if (s.kind !== 'search') continue
    for (const r of s.results) {
      const key = rowKey(r)
      if (seen.has(key)) continue
      seen.add(key)
      const title = r.knowledge_title || '未命名文档'
      let doc = byDoc.get(title)
      if (!doc) {
        doc = { title, knowledgeId: r.knowledge_id, chunks: [] }
        byDoc.set(title, doc)
      }
      doc.chunks.push({ ...r, cited: !!r.chunk_id && cited.has(r.chunk_id) })
    }
  }
  return [...byDoc.values()]
}

export interface Summary {
  totalMs?: number
  searches: number
  passages: number
  citedDocs: number
  promptTokens?: number
  completionTokens?: number
}

export function summarize(p: Process): Summary {
  const mats = materials(p)
  return {
    totalMs: p.totalMs,
    searches: p.steps.filter((s) => s.kind === 'search').length,
    passages: mats.reduce((n, m) => n + m.chunks.length, 0),
    citedDocs: mats.filter((m) => m.chunks.some((c) => c.cited)).length,
    promptTokens: p.usage?.prompt_tokens,
    completionTokens: p.usage?.completion_tokens,
  }
}
