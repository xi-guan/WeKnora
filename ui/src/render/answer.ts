import { marked } from 'marked'
import type { SearchRow } from '@/api/types'
import { t } from '@/i18n'

export interface Citation {
  chunkId: string
  doc: string
}

export interface QuoteSource {
  quote: string
  chunk?: SearchRow
}

const KB_TAG = /<kb\s([^>]*?)\/?>/g
const WEB_TAG = /<web\s([^>]*?)\/?>/g
const QUOTE = /「([^「」\n]+)」/g
// a tag still streaming in has no closing ">" yet
const PARTIAL_TAG = /<(?:kb|web)\b[^>]*$/

const unescape = (s: string) =>
  s.replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&')
const escape = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

function attrs(raw: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const m of raw.matchAll(/(\w+)="([^"]*)"/g)) out[m[1]!] = unescape(m[2]!)
  return out
}

// the rules of quote_check.go: … leaves text out, and punctuation of any kind is one separator (『不！』 is “不！”)
const OMISSION = /…+|\.{3,}/
const quoteKey = (s: string) =>
  s
    .replace(/\*/g, '')
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim()
    .toLowerCase()

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

// findQuote locates a quote in passage text where line breaks and spacing differ, as in PDF chunks
export function findQuote(text: string, quote: string): [number, number] | null {
  const words = quote.replace(/\*\*|__|`/g, '').trim().split(/\s+/).filter(Boolean)
  if (!words.length) return null
  const m = new RegExp(words.map(escapeRe).join('\\s+'), 'i').exec(text)
  return m ? [m.index, m.index + m[0].length] : findLoose(text, quote)
}

// findLoose matches by letters only, as matchQuotes does, and spans a quote with … from its first part to its last
function findLoose(text: string, quote: string): [number, number] | null {
  const parts = quote
    .split(OMISSION)
    .map((p) => p.replace(/\*/g, '').match(/[\p{L}\p{N}]+/gu))
    .filter((w) => w !== null)
    .map((w) => new RegExp(w.map(escapeRe).join('[^\\p{L}\\p{N}]+'), 'iu'))
  const first = parts[0]?.exec(text)
  if (!first) return null
  let end = first.index + first[0].length
  const last = parts.length > 1 ? parts.at(-1)!.exec(text.slice(end)) : null
  if (last) end += last.index + last[0].length
  return [first.index, end]
}

// matchQuotes finds, for each 「」 quote, a passage handed to the model that contains it; with … every part has to be found
export function matchQuotes(body: string, passages: SearchRow[]): QuoteSource[] {
  const texts = passages.map((p) => quoteKey(p.content || p.match_snippet || ''))
  return [...body.matchAll(QUOTE)].map((m) => {
    const parts = m[1]!.split(OMISSION).map(quoteKey).filter(Boolean)
    const found = parts.length > 0 && parts.every((k) => texts.some((t) => t.includes(k)))
    const i = found ? texts.findIndex((t) => t.includes(parts[0]!)) : -1
    return { quote: m[1]!, chunk: i === -1 ? undefined : passages[i] }
  })
}

// checkedLine is a line as the quote check previews it: tags and the list marker gone (unquotedParagraphs in quote_check.go)
const checkedLine = (l: string) =>
  l
    .trim()
    .replace(/<[^>]*>/g, '')
    .replace(/^(?:[-*+]|\d+[.)、])\s+/, '')
    .trim()

export interface Rendered {
  // HTML before sanitizing; quote spans carry data-quote (index into matchQuotes), citations data-chunk-id, markers data-mark
  html: string
  citations: Citation[]
}

export interface RenderOptions {
  // per 「」 quote in order: its tooltip, and whether no passage handed to the model holds it
  quotes?: { tip: string; missing?: boolean }[]
  // paragraph previews from the quote check's note; the first line starting with each gets a numbered marker
  marks?: string[]
}

// renderAnswer turns answer markdown into HTML with quote, citation and paragraph markers; sanitize the result before showing it
export function renderAnswer(body: string, opts: RenderOptions = {}): Rendered {
  const citations: Citation[] = []
  const slots: string[] = []
  const slot = (html: string) => `\u0000${slots.push(html) - 1}\u0000`

  let text = body.replace(PARTIAL_TAG, '')
  if (opts.marks?.length) {
    const lines = text.split('\n')
    const used = new Set<number>()
    opts.marks.forEach((m, k) => {
      const i = m ? lines.findIndex((l, j) => !used.has(j) && checkedLine(l).startsWith(m)) : -1
      if (i === -1) return
      used.add(i)
      // the space lets a closing ** after punctuation still close (CommonMark flanking rule)
      lines[i] = lines[i]!.trimEnd() + ' ' + slot(`<button type="button" class="mk" data-mark="${k}" aria-label="${escape(t('chat.markLabel', { n: k + 1 }))}">${k + 1}</button>`)
    })
    text = lines.join('\n')
  }
  text = text.replace(KB_TAG, (_, raw: string) => {
    const a = attrs(raw)
    if (!a.chunk_id) return ''
    citations.push({ chunkId: a.chunk_id, doc: a.doc || '' })
    return slot(`<span class="cite" data-chunk-id="${escape(a.chunk_id)}" title="${escape(a.doc || '')}">${escape(a.doc || t('chat.citeFallback'))}</span>`)
  })
  text = text.replace(WEB_TAG, (_, raw: string) => {
    const a = attrs(raw)
    if (!a.url) return ''
    return slot(`<a class="cite" href="${escape(a.url)}" target="_blank" rel="noopener">${escape(a.title || a.url)}</a>`)
  })
  let n = 0
  text = text.replace(QUOTE, (_, q: string) => {
    const i = n++
    const info = opts.quotes?.[i]
    const tip = info?.tip ? ` data-tip="${escape(info.tip)}"` : ''
    return slot(`<span class="quote${info?.missing ? ' missing' : ''}" data-quote="${i}" role="button" tabindex="0"${tip}>「${escape(q.replace(/\*\*|__/g, ''))}」</span>`)
  })

  const html = (marked.parse(text, { gfm: true, breaks: true, async: false }) as string).replace(
    /\u0000(\d+)\u0000/g,
    (_, i: string) => slots[Number(i)] ?? '',
  )
  return { html, citations }
}
