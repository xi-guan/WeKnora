import { test } from 'node:test'
import assert from 'node:assert/strict'
import type { Chunk, Knowledge } from '@/api/types'
import { setLocale } from '@/i18n'
import { buildTree, findNode, inCategory, label } from './categories'
import { sectionTitles } from './passages'

const doc = (id: string, source?: string, url?: string): Knowledge => ({
  id,
  created_at: '2026-10-03T17:10:52+02:00',
  metadata: source ? { source, source_url: url } : null,
})

// one document per URL shape of the Swedish import
const docs = [
  doc('a', 'vardpersonal-1177', 'https://vardpersonal.1177.se/kunskapsstod/kliniska-kunskapsstod/erysipelas/'),
  doc('b', 'vardpersonal-1177', 'https://vardpersonal.1177.se/kunskapsstod/kliniska-kunskapsstod/impetigo/'),
  doc('c', 'vardpersonal-1177', 'https://vardpersonal.1177.se/kunskapsstod/vardforlopp/hoftledsartros/'),
  doc('d', 'folkhalsomyndigheten', 'https://www.folkhalsomyndigheten.se/vara-amnesomraden/vaccinationer/vaccinationer-a-o/tbe/'),
  doc('e', 'folkhalsomyndigheten', 'https://www.folkhalsomyndigheten.se/vara-amnesomraden/smittsamma-sjukdomar/smittsam-sjukdom/borrelia/'),
  // the landing page of the vaccinationer folder (Vaccinationer.md)
  doc('k', 'folkhalsomyndigheten', 'https://www.folkhalsomyndigheten.se/vara-amnesomraden/vaccinationer/'),
  doc('f', 'lakemedelsverket-smpc', 'https://docetp.mpa.se/LMF/Glucagon%20SmPC_09001bee807a3be1.pdf'),
  doc('g', 'lakemedelsverket-smpc', 'https://docetp.mpa.se/LMF/Naloxon%20SmPC_09001bee807a4715.pdf'),
  doc('h', 'socialstyrelsen-foreskrifter', 'https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/20142-om-kunskaper/'),
  doc('i', 'socialstyrelsen-foreskrifter', 'https://www.socialstyrelsen.se/kunskapsstod-och-regler/regler-och-riktlinjer/foreskrifter-och-allmanna-rad/konsoliderade-foreskrifter/20165-om-journalforing/'),
  doc('j', 'riksdagen-sfs', 'https://data.riksdagen.se/dokument/sfs-2017-612.html'),
]

test('sources split by the first URL folder that differs; a file name never makes a level', () => {
  const tree = buildTree(docs)
  const shape = tree.nodes.map((n) => [n.label, n.count, n.children.map((c) => `${c.label} ${c.count}`)])
  assert.deepEqual(shape, [
    ['1177 vårdpersonal', 3, ['Kliniska kunskapsstöd 2', 'Vårdförlopp 1']],
    ['Folkhälsomyndigheten', 3, ['Vaccinationer 2', 'Smittsamma sjukdomar 1']],
    ['Läkemedelsverket SmPC', 2, []],
    ['Socialstyrelsen föreskrifter', 2, []],
    ['Lagar (Riksdagen)', 1, []],
  ])
  assert.equal(tree.sources, 5)
  assert.ok(inCategory(tree, 'a', 'vardpersonal-1177'))
  assert.ok(inCategory(tree, 'a', 'vardpersonal-1177/kliniska-kunskapsstod'))
  assert.ok(!inCategory(tree, 'c', 'vardpersonal-1177/kliniska-kunskapsstod'))
  assert.ok(inCategory(tree, 'f', ''))
  assert.equal(findNode(tree, 'vardpersonal-1177/vardforlopp')?.parent?.label, '1177 vårdpersonal')
})

test('a KB without sources has no categories; a few unsourced documents get their own', () => {
  setLocale('zh')
  assert.deepEqual(buildTree([doc('x'), doc('y')]).nodes, [])
  const mixed = buildTree([doc('x'), docs[0]!])
  assert.deepEqual(
    mixed.nodes.map((n) => [n.label, n.count]),
    [
      ['1177 vårdpersonal', 1],
      ['未分类', 1],
    ],
  )
  assert.equal(mixed.sources, 1)
  setLocale('en')
  assert.equal(buildTree([doc('x'), docs[0]!]).nodes[1]?.label, 'Uncategorised')
})

test('unknown slugs read as words', () => {
  assert.equal(label('nationella-vaccinationsprogram'), 'Nationella vaccinationsprogram')
})

test('a passage is titled by the heading it opens with, else by the last one before it', () => {
  const chunk = (i: number, content: string): Chunk => ({ id: `c${i}`, chunk_index: i, content })
  const titles = sectionTitles([
    chunk(0, '# Erysipelas\n\nKälla: …\n\n## Omfattning av kunskapsstödet\n\nDetta …'),
    chunk(1, '## Utredning\n\n### Symtom\n\nErysipelas kännetecknas …'),
    chunk(2, 'Erysipelas är en klinisk diagnos.\n\n### Provtagningar\n\nCRP …'),
    chunk(3, 'Vid recidiverande erysipelas: …'),
  ])
  assert.deepEqual(titles, ['Erysipelas', 'Utredning', 'Symtom', 'Provtagningar'])
})
