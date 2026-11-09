import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { StreamFrame } from '@/api/types'
import { setLocale } from '@/i18n'
import { applyFrame, newProcess } from './model'
import { processText } from './text'

const frames: StreamFrame[] = [
  { response_type: 'tool_call', data: { tool_call_id: 'forced_search_0', tool_name: 'search_knowledge', arguments: { query: 'rosfeber' } } },
  {
    response_type: 'tool_result',
    data: { tool_call_id: 'forced_search_0', duration_ms: 1100, results: [{ chunk_id: 'k1', knowledge_title: 'Erysipelas.md', score: 0.9, match_type: 0 }] },
  },
  { response_type: 'thinking', content: 'The user asks …', data: { event_id: 't1' } },
  { response_type: 'thinking', done: true, data: { event_id: 't1', duration_ms: 2300 } },
  { response_type: 'tool_call', data: { tool_call_id: 'quote_check_0', tool_name: 'search_knowledge', arguments: { query: '10 dygn' } } },
  { response_type: 'tool_result', data: { tool_call_id: 'quote_check_0', duration_ms: 400, results: [] } },
  {
    response_type: 'complete',
    data: { total_duration_ms: 9000, final_content: 'Svar <kb doc="Erysipelas.md" chunk_id="k1" kb_id="kb" />\n\n> ⚠ 原文核对\n> - 没有附原文引用的段落 (1 段): "Svar"', usage: { prompt_tokens: 100, completion_tokens: 20 } },
  },
]

const run = () => {
  const p = newProcess('Hur länge?')
  frames.forEach((f) => applyFrame(p, f))
  return p
}

test('the copied text follows the chosen language; backend text stays as sent', () => {
  setLocale('en')
  const en = processText(run())
  assert.match(en, /^Total 9\.0 s · searches: 2 \(1 automatic \+ 1 check\) · passages to AI: 1 · tokens in 100 \/ out 20/)
  assert.match(en, /\n1\. Question: Hur länge\?/)
  assert.match(en, /\n2\. Search \(auto, first round\) "rosfeber" · 1 result · 1\.1 s/)
  assert.match(en, /\n {3}1\. Erysipelas\.md · 0\.90 · Vector/)
  // the thinking right before a check is the draft it looked at
  assert.match(en, /\n3\. Answer draft \(before checks\) 2\.3 s/)
  assert.match(en, /\n4\. Quote check \(auto\) "10 dygn" · 0 results/)
  assert.match(en, /\nMaterial given to AI:\n- Erysipelas\.md: 1 passage \(cited\)/)
  assert.match(en, /\nCheck notes:\n- 没有附原文引用的段落/)

  setLocale('sv')
  const sv = processText(run())
  assert.match(sv, /^Total tid 9,0 s · sökningar: 2 \(1 automatisk \+ 1 kontroll\) · avsnitt till AI: 1/)
  assert.match(sv, /\n2\. Sökning \(auto, första omgången\) "rosfeber" · 1 träff · 1,1 s/)
  assert.match(sv, /\n4\. Citatkontroll \(auto\) "10 dygn" · 0 träffar/)
  assert.match(sv, /\nMaterial till AI:\n- Erysipelas\.md: 1 avsnitt \(citerad\)/)

  setLocale('zh')
  const zh = processText(run())
  assert.match(zh, /^总耗时 9\.0 秒 · 2 次搜索 \(1 自动 \+ 1 核对\) · 交给 AI 1 段/)
  assert.match(zh, /\n2\. 搜索 \(自动, 第一轮\) "rosfeber" · 1 条 · 1\.1 秒/)
})
