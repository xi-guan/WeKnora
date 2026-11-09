import { test } from 'node:test'
import assert from 'node:assert/strict'
import { parseNotes } from './notes'

test('the quote check note reads back into counts, previews and missing quotes', () => {
  const n = parseNotes([
    '找不到出处的引用: 「1 g x 3」、「i 10 dygn」',
    '没有附原文引用的段落 (5 段): "Detta gäller med for…"、"Se "Behandling" ned…"、"Kort rad"',
  ])
  assert.equal(n.noQuotes, false)
  assert.deepEqual(n.missing, ['1 g x 3', 'i 10 dygn'])
  assert.equal(n.unquoted.count, 5)
  // a cut preview keeps its … for the list; the marker match drops it
  assert.deepEqual(n.unquoted.previews, ['Detta gäller med for…', 'Se "Behandling" ned…', 'Kort rad'])
  assert.deepEqual(n.other, [])
})

test('an answer without any quote and an unknown line', () => {
  const n = parseNotes(['本回答没有附任何原文引用, 内容无法核对。', '别的提示'])
  assert.equal(n.noQuotes, true)
  assert.deepEqual(n.other, ['别的提示'])
})
