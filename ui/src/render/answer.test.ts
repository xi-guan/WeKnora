import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setLocale } from '@/i18n'
import { findQuote, matchQuotes, renderAnswer } from './answer'

// the marker labels below are asserted in Chinese
setLocale('zh')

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
  assert.match(r.html, /<span class="quote" data-quote="0" role="button" tabindex="0">「1 g x 3 i 10 dygn」<\/span>/)
  assert.match(r.html, /data-quote="1" [^>]*>「2 g x 3」/)
  assert.match(r.html, /<table>/)
})

test('a quote gets its tooltip, and a quote no passage holds is marked missing', () => {
  const r = renderAnswer('「a b c d」 och 「e f g h」', { quotes: [{ tip: 'Erysipelas.md · §4' }, { tip: 'saknas', missing: true }] })
  assert.match(r.html, /<span class="quote" data-quote="0" [^>]*data-tip="Erysipelas.md · §4">/)
  assert.match(r.html, /<span class="quote missing" data-quote="1"/)
})

test('each paragraph the quote check listed gets a numbered marker at its end', () => {
  const body = 'Enligt källmaterialet ska PcV ges i 10 dygn.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n- Detta gäller med fortsatta besvär.\n- Detta gäller med fortsatta besvär.'
  // the check drops list markers before it previews a line
  const r = renderAnswer(body, { marks: ['Enligt källmaterialet', 'Detta gäller med', 'Detta gäller med', 'finns inte'] })
  assert.match(r.html, /10 dygn\. <button type="button" class="mk" data-mark="0" aria-label="第 1 段没有附原文引用">1<\/button><\/p>/)
  // two lines with the same start get one marker each
  assert.match(r.html, /besvär\. <button[^>]*data-mark="1"[^>]*>2<\/button><\/li>\s*<li>Detta gäller med fortsatta besvär\. <button[^>]*data-mark="2"/)
  assert.ok(!r.html.includes('data-mark="3"'))
})

test('a numbered list item matches the preview the check made without its number', () => {
  const r = renderAnswer('1. **云梭**\n2. **轻霜**（部分章节写作“青霜”）', { marks: ['**轻霜**（部分章节写作“青霜”）'] })
  assert.match(r.html, /<li><strong>轻霜<\/strong>（部分章节写作“青霜”） <button[^>]*data-mark="0"/)
})

test('a marker after a bold line leaves the bold closed', () => {
  const html = renderAnswer('**结论：莫衣是武功最高的人。**', { marks: ['**结论：莫衣是武功最高'] }).html
  assert.match(html, /<strong>结论：莫衣是武功最高的人。<\/strong>/)
  assert.doesNotMatch(html, /\*\*/)
})

test('bold marks inside a quote are dropped', () => {
  assert.match(renderAnswer('「但是**道法奥妙，需见众生**。」').html, /「但是道法奥妙，需见众生。」/)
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

test('quotes match as the quote check does: punctuation folded, … between found parts, short terms', () => {
  const passages = [
    { chunk_id: 'a', content: '李寒衣抱住了那缓缓闭上双眼的赵玉真，朝天怒吼：“不！”\n\n天雷忽降。' },
    { chunk_id: 'b', content: '李寒衣一愣，二十七根银针已到眼前，她猛地提起真气。\n\n赵玉真手中桃花剑上的虹光扫过，他持剑挡在了李寒衣的面前。' },
    { chunk_id: 'c', content: '“小仙女，我要死了。\n\n“赵玉真，你怎么了？”他已入地仙之境。' },
  ]
  const got = matchQuotes(
    '「李寒衣抱住了那缓缓闭上双眼的赵玉真，朝天怒吼：『不！』」「李寒衣一愣，二十七根银针已到眼前……赵玉真手中桃花剑上的虹光扫过」「小仙女，我要死了。不过死前」「地仙」',
    passages,
  )
  assert.deepEqual(got.map((g) => g.chunk?.chunk_id), ['a', 'b', undefined, 'c'])
  // the passage view marks the quote: other quote marks, and from the first part to the last across …
  const a = passages[0]!.content
  assert.equal(a.slice(...findQuote(a, '李寒衣抱住了那缓缓闭上双眼的赵玉真，朝天怒吼：『不！』')!), '李寒衣抱住了那缓缓闭上双眼的赵玉真，朝天怒吼：“不')
  const b = passages[1]!.content
  assert.equal(b.slice(...findQuote(b, '李寒衣一愣……他持剑挡在了李寒衣的面前')!), b.slice(0, b.indexOf('面前') + 2))
})
