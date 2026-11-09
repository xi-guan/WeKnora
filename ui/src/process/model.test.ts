import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import type { Message, StreamFrame } from '@/api/types'
import { applyFrame, fromMessage, isDraft, materials, newProcess, splitAnswer, summarize, timeline, timeSplit, type Process, type Step } from './model'

// q004 of Swedish run 20261107-141240: forced search, thinking, a held draft, 3 grounding checks, thinking, answer with the check's note
const q004 = JSON.parse(readFileSync(new URL('./fixtures/stream-q004.json', import.meta.url), 'utf8')) as {
  question: string
  answer: string
  events: StreamFrame[]
}

const run = (question: string, frames: StreamFrame[]): Process => {
  const p = newProcess(question)
  frames.forEach((f) => applyFrame(p, f))
  return p
}

const brief = (s: Step) => {
  switch (s.kind) {
    case 'search':
      return `search:${s.origin.by === 'check' ? s.origin.check : s.origin.by}:${s.count}`
    case 'thinking':
      return `thinking:${s.durationMs}`
    default:
      return s.kind
  }
}

test('recorded answer: steps in order, durations, final answer and the check note', () => {
  const p = run(q004.question, q004.events)
  assert.deepEqual(p.steps.map(brief), [
    'question',
    'search:forced:2',
    'thinking:1135',
    'thinking:789',
    // calls arrive as grounding_check_2, _0, _1
    'search:grounding:1',
    'search:grounding:1',
    'search:grounding:10',
    'thinking:1213',
  ])
  assert.equal(p.status, 'done')
  // final_content drops the leading blank lines the deltas carried
  assert.equal(p.answer, q004.answer.trimStart())
  assert.equal(p.totalMs, 12345)
  assert.equal(p.answerMs, 804)
  assert.ok(p.steps.every((s) => !('running' in s) || !s.running))
  const parts = splitAnswer(p.answer)
  assert.equal(parts.warnings.length, 1)
  assert.match(parts.warnings[0]!, /^没有附原文引用的段落 \(1 段\)/)
  assert.ok(!parts.body.includes('原文核对'))
  assert.equal(summarize(p).searches, 4)
  assert.equal(summarize(p).promptTokens, 15206)
})

test('the three tool_call frames of one call make one step', () => {
  const call = (id: string): StreamFrame => ({
    response_type: 'tool_call',
    data: { tool_call_id: id, tool_name: 'search_knowledge', arguments: { query: 'rosfeber' } },
  })
  const p = run('q', [call('c1'), call('c1'), call('c1')])
  assert.deepEqual(p.steps.map((s) => s.kind), ['question', 'search'])
})

test('answer text before a tool call becomes a note; replace overwrites a segment', () => {
  const p = run('q', [
    { response_type: 'answer', content: 'Jag söker först.', data: { event_id: 'a1' } },
    { response_type: 'tool_call', data: { tool_call_id: 'c1', tool_name: 'list_documents', arguments: {} } },
    { response_type: 'answer', content: 'utkast', data: { event_id: 'a2' } },
    { response_type: 'answer', content: 'Svar', data: { event_id: 'a2', replace: true } },
  ])
  assert.deepEqual(p.steps.map((s) => s.kind), ['question', 'note', 'tool'])
  assert.equal(p.answer, 'Svar')
})

test('a failed tool is an error on its step, not on the answer', () => {
  const p = run('q', [
    { response_type: 'tool_call', data: { tool_call_id: 'c1', tool_name: 'search_knowledge', arguments: { query: 'x' } } },
    { response_type: 'tool_result', content: 'boom', data: { tool_call_id: 'c1', tool_name: 'search_knowledge', success: false } },
    { response_type: 'error', content: 'tool failed', data: { tool_name: 'search_knowledge' } },
  ])
  const s = p.steps[1]!
  assert.ok(s.kind === 'search' && s.error === 'boom' && !s.running)
  assert.equal(p.status, 'running')
  applyFrame(p, { response_type: 'error', content: 'model down', data: { stage: 'think' } })
  assert.equal(p.status, 'error')
  assert.equal(p.error, 'model down')
})

test('materials: each passage once, grouped by document, cited from the answer tags', () => {
  const row = (chunk: string, title: string) => ({ chunk_id: chunk, knowledge_title: title, knowledge_id: title, score: 0.9 })
  const p = run('q', [
    { response_type: 'tool_call', data: { tool_call_id: 'c1', tool_name: 'search_knowledge', arguments: { query: 'a' } } },
    { response_type: 'tool_result', data: { tool_call_id: 'c1', results: [row('k1', 'A.md'), row('k2', 'B.md')] } },
    { response_type: 'tool_call', data: { tool_call_id: 'quote_check_0', tool_name: 'search_knowledge', arguments: { query: 'b' } } },
    { response_type: 'tool_result', data: { tool_call_id: 'quote_check_0', results: [row('k1', 'A.md'), row('k3', 'A.md')] } },
    { response_type: 'complete', data: { final_content: 'Svar <kb doc="A.md" chunk_id="k3" kb_id="kb" />' } },
  ])
  const m = materials(p)
  assert.deepEqual(
    m.map((d) => [d.title, d.chunks.map((c) => `${c.chunk_id}${c.cited ? '*' : ''}`)]),
    [
      ['A.md', ['k1', 'k3*']],
      ['B.md', ['k2']],
    ],
  )
  const check = p.steps[2]!
  assert.ok(check.kind === 'search' && check.origin.by === 'check' && check.origin.check === 'quote')
  assert.equal(summarize(p).citedDocs, 1)
})

test('a stored message rebuilds the same kinds of steps, without thinking durations', () => {
  const m: Message = {
    id: 'm1',
    session_id: 's1',
    role: 'assistant',
    content: 'Svar\n\n> ⚠ 原文核对\n> - 本回答没有附任何原文引用, 内容无法核对。',
    agent_duration_ms: 9000,
    usage: { prompt_tokens: 100, completion_tokens: 20 },
    created_at: '2026-11-07T10:00:00Z',
    agent_steps: [
      {
        reasoning_content: 'The user asks …',
        tool_calls: [
          {
            id: 'forced_search_0',
            name: 'search_knowledge',
            args: { query: 'rosfeber' },
            duration: 900,
            result: { success: true, data: { count: 1, results: [{ chunk_id: 'k1', knowledge_title: 'Erysipelas.md' }] } },
          },
        ],
      },
      { thought: 'final', reasoning_content: '' },
    ],
  }
  const p = fromMessage('Hur länge?', m)
  assert.deepEqual(p.steps.map(brief), ['question', 'thinking:undefined', 'search:forced:1'])
  const s = p.steps[2]!
  assert.ok(s.kind === 'search' && s.durationMs === 900 && s.query === 'rosfeber')
  assert.equal(p.totalMs, 9000)
  assert.deepEqual(splitAnswer(p.answer), { body: 'Svar', warnings: ['本回答没有附任何原文引用, 内容无法核对。'] })
})

test('the stored copy of the recorded answer gives the same searches as its stream', () => {
  const [user, assistant] = JSON.parse(readFileSync(new URL('./fixtures/load-q004.json', import.meta.url), 'utf8')) as Message[]
  const stored = fromMessage(user!.content, assistant!)
  const live = run(q004.question, q004.events)
  const searches = (p: Process) =>
    p.steps.flatMap((s) => (s.kind === 'search' ? [`${s.id}:${s.count}:${s.results.map((r) => r.chunk_id).join(',')}`] : [])).sort()
  assert.deepEqual(searches(stored), searches(live))
  assert.equal(stored.answer, live.answer)
  // storage keeps the checks in id order, the stream in arrival order, so compare the passages as sets
  const passages = (p: Process) => materials(p).flatMap((m) => m.chunks.map((c) => `${m.title}/${c.chunk_id}`)).sort()
  assert.deepEqual(passages(stored), passages(live))
})

test('the draft before the checks is found in the stream and in storage alike', () => {
  const [user, assistant] = JSON.parse(readFileSync(new URL('./fixtures/load-q004.json', import.meta.url), 'utf8')) as Message[]
  for (const p of [run(q004.question, q004.events), fromMessage(user!.content, assistant!)]) {
    const drafts = p.steps.flatMap((s, i) => (isDraft(p.steps, i) ? [s] : []))
    assert.equal(drafts.length, 1)
    assert.match((drafts[0] as { text: string }).text, /Enligt riktlinjerna/)
  }
})

test('searches are counted by who started them', () => {
  assert.deepEqual(summarize(run(q004.question, q004.events)).byOrigin, { forced: 1, model: 0, check: 3 })
})

test('time split: parallel checks count once; history folds thinking and the answer into the rest', () => {
  // thinking 1135 + 789 + 1213, forced search 973 + the longest of three parallel checks 3208, answer 804
  assert.deepEqual(timeSplit(run(q004.question, q004.events)), { totalMs: 12345, thinkMs: 3137, searchMs: 4181, answerMs: 804, otherMs: 4223 })
  const [user, assistant] = JSON.parse(readFileSync(new URL('./fixtures/load-q004.json', import.meta.url), 'utf8')) as Message[]
  assert.deepEqual(timeSplit(fromMessage(user!.content, assistant!)), {
    totalMs: 12345,
    thinkMs: undefined,
    searchMs: 973 + 3207,
    answerMs: undefined,
    otherMs: 12345 - 973 - 3207,
  })
})

test('a running answer is timed from when it was asked', () => {
  const p = newProcess('q')
  p.startedAt = 1_000
  applyFrame(p, { response_type: 'thinking', content: 'a', data: { event_id: 't1' } })
  applyFrame(p, { response_type: 'thinking', content: '', done: true, data: { event_id: 't1', duration_ms: 2_000 } })
  const t = timeSplit(p, 9_000)
  assert.equal(t.totalMs, 8_000)
  assert.equal(t.thinkMs, 2_000)
  assert.equal(t.otherMs, 6_000)
})

test('the timeline folds each run of one check into one item and keeps step indexes', () => {
  const items = timeline(run(q004.question, q004.events).steps)
  assert.deepEqual(
    items.map((it) => (it.kind === 'checks' ? `checks:${it.check}:${it.steps.length}:${it.durationMs}@${it.index}` : `${it.step.kind}@${it.index}`)),
    ['question@0', 'search@1', 'thinking@2', 'thinking@3', 'checks:grounding:3:3208@4', 'thinking@7'],
  )
})

test('an answer without the check note is all body', () => {
  assert.deepEqual(splitAnswer('Svar.'), { body: 'Svar.', warnings: [] })
})
