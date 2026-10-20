import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

import { parseModelInput, parseModelOutput, toolCallsOf } from './feedbackContext.ts'

const hit = (title: string, content: string) => ({ knowledge_title: title, content, score: 0.9 })

test('agent turn: every tool call with the passages it returned, the forced search marked', () => {
  const message = {
    agent_steps: [
      { tool_calls: [{ id: 'forced_search', name: 'search_knowledge', args: { query: '雷轰' },
        result: { output: 'Knowledge search returned 2 result(s)', data: { results: [hit('卷1', '雷轰出剑'), hit('卷2', '五大剑仙')] } } }] },
      { tool_calls: [{ id: 'call_1', name: 'list_knowledge_chunks', args: { knowledge_id: 'k-1' },
        result: { output: 'chunk list', data: {} } }] },
    ],
  }
  const calls = toolCallsOf(message)
  assert.equal(calls.length, 2)
  assert.equal(calls[0].forced, true)
  assert.equal(calls[0].query, '雷轰')
  assert.deepEqual(calls[0].passages.map((p) => p.title), ['卷1', '卷2'])
  assert.equal(calls[1].forced, false)
  assert.equal(calls[1].output, 'chunk list')
  assert.equal(calls[1].passages.length, 0)
})

test('quick answer: the references are the passages', () => {
  const calls = toolCallsOf({ knowledge_references: [hit('卷3', '天下坊')], agent_steps: [] })
  assert.equal(calls.length, 1)
  assert.equal(calls[0].passages[0].content, '天下坊')
})

test('a deleted chat has no context', () => {
  assert.deepEqual(toolCallsOf(null), [])
})

test('model input: system prompt, user turn, tool calls and tool results in order', () => {
  const input = JSON.stringify([
    { role: 'system', content: 'You are WeKnora' },
    { role: 'user', content: [{ type: 'text', text: '<forced_search>…</forced_search>' }, { type: 'text', text: '问题' }] },
    { role: 'assistant', content: '', tool_calls: [{ function: { name: 'search_knowledge', arguments: '{"query":"雷轰"}' } }] },
    { role: 'tool', content: '卷1: 雷轰出剑', name: 'search_knowledge' },
  ])
  const turns = parseModelInput(input)
  assert.ok(turns)
  assert.deepEqual(turns.map((m) => m.role), ['system', 'user', 'assistant', 'tool'])
  assert.equal(turns[1].content, '<forced_search>…</forced_search>\n问题')
  assert.match(turns[2].toolCalls ?? '', /search_knowledge\(\{"query":"雷轰"\}\)/)
  assert.equal(parseModelInput('not json'), null)
})

test('the KB page shows the tab only to those the API lets in, and never falls through to a blank page', () => {
  const page = readFileSync(new URL('../KnowledgeBase.vue', import.meta.url), 'utf8')
  assert.match(page, /if \(canManage\.value\) \{\s*tabs\.push\(\{ key: 'feedback'/)
  assert.match(page, /<KbFeedbackPanel v-if="shownKbTab === 'feedback' && kbId"/)
  assert.match(page, /<template v-if="shownKbTab === 'documents'">/)
})

test('model output: the answer text, plus any tool calls it asked for', () => {
  assert.equal(parseModelOutput('{"content":"赵玉真……"}'), '赵玉真……')
  assert.equal(parseModelOutput('plain text'), 'plain text')
  assert.match(parseModelOutput(JSON.stringify({ content: '', tool_calls: [{ function: { name: 'grep_chunks', arguments: '{}' } }] })),
    /grep_chunks\(\{\}\)/)
})
