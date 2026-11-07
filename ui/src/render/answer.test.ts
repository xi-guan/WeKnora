import { test } from 'node:test'
import assert from 'node:assert/strict'
import { findQuote, matchQuotes, renderAnswer } from './answer'

test('a quote is found across the line breaks of a PDF chunk', () => {
  const text = 'Kontraindikationer\nPatienter med \nbloddyskrasier (t.ex. [x]).'
  const at = findQuote(text, 'patienter med bloddyskrasier (t.ex. [x])')
  assert.ok(at)
  assert.equal(text.slice(...at), 'Patienter med \nbloddyskrasier (t.ex. [x])')
  assert.equal(findQuote(text, 'inte här'), null)
})

test('kb tags become citation spans and are listed once each', () => {
  const r = renderAnswer('Dosen är 1 g x 3 <kb doc="Erysipelas &amp; sår.md" chunk_id="c-1" kb_id="kb" />.')
  assert.deepEqual(r.citations, [{ chunkId: 'c-1', doc: 'Erysipelas & sår.md' }])
  assert.match(r.html, /<span class="cite" data-chunk-id="c-1" title="Erysipelas &amp; sår.md">Erysipelas &amp; sår.md<\/span>/)
  assert.ok(!r.html.includes('<kb'))
})

test('a citation tag still streaming in is not shown', () => {
  const r = renderAnswer('Svar <kb doc="Erysi')
  assert.equal(r.citations.length, 0)
  assert.ok(!r.html.includes('kb'))
})

test('quotes get numbered spans and markdown around them still renders', () => {
  const r = renderAnswer('**Dos:** 「1 g x 3 i 10 dygn」 och 「2 g x 3」\n\n| a | b |\n|---|---|\n| 1 | 2 |')
  assert.match(r.html, /<strong>Dos:<\/strong>/)
  assert.match(r.html, /<span class="quote" data-quote="0">「1 g x 3 i 10 dygn」<\/span>/)
  assert.match(r.html, /data-quote="1">「2 g x 3」/)
  assert.match(r.html, /<table>/)
})

test('quote text is escaped inside its span', () => {
  assert.match(renderAnswer('「<img src=x>」').html, /「&lt;img src=x&gt;」/)
})

test('quotes match the passage that contains them, ignoring case, spacing and bold marks', () => {
  const passages = [
    { chunk_id: 'a', content: 'Vuxna < 90 kg: fenoximetylpenicillin (PcV) 1 g x 3 i 10 dygn.' },
    { chunk_id: 'b', content: 'Infektioner förorsakade av betahemolyserande  streptokocker behandlas i 10 dagar' },
  ]
  const got = matchQuotes('「PcV) 1 g x 3 i **10 dygn**」 och 「infektioner förorsakade av betahemolyserande streptokocker」 och 「okänd text här」', passages)
  assert.deepEqual(got.map((g) => g.chunk?.chunk_id), ['a', 'b', undefined])
})
