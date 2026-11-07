import { marked } from 'marked'
import type { SearchRow } from '@/api/types'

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

const squash = (s: string) => s.replace(/\*\*|__|`/g, '').replace(/\s+/g, ' ').trim().toLowerCase()

const escapeRe = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

// findQuote locates a quote in passage text where line breaks and spacing differ, as in PDF chunks
export function findQuote(text: string, quote: string): [number, number] | null {
  const words = quote.replace(/\*\*|__|`/g, '').trim().split(/\s+/).filter(Boolean)
  if (!words.length) return null
  const m = new RegExp(words.map(escapeRe).join('\\s+'), 'i').exec(text)
  return m ? [m.index, m.index + m[0].length] : null
}

// matchQuotes finds, for each 「」 quote, a passage handed to the model that contains it
export function matchQuotes(body: string, passages: SearchRow[]): QuoteSource[] {
  const texts = passages.map((p) => squash(p.content || p.match_snippet || ''))
  return [...body.matchAll(QUOTE)].map((m) => {
    const q = squash(m[1]!)
    const i = q.length >= 4 ? texts.findIndex((t) => t.includes(q)) : -1
    return { quote: m[1]!, chunk: i === -1 ? undefined : passages[i] }
  })
}

export interface Rendered {
  // HTML before sanitizing; quote spans carry data-quote (index into matchQuotes), citations data-chunk-id
  html: string
  citations: Citation[]
}

// renderAnswer turns answer markdown into HTML with quote and citation markers; sanitize the result before showing it
export function renderAnswer(body: string, quoteTitles: string[] = []): Rendered {
  const citations: Citation[] = []
  const slots: string[] = []
  const slot = (html: string) => `\u0000${slots.push(html) - 1}\u0000`

  let text = body.replace(PARTIAL_TAG, '')
  text = text.replace(KB_TAG, (_, raw: string) => {
    const a = attrs(raw)
    if (!a.chunk_id) return ''
    citations.push({ chunkId: a.chunk_id, doc: a.doc || '' })
    return slot(`<span class="cite" data-chunk-id="${escape(a.chunk_id)}" title="${escape(a.doc || '')}">${escape(a.doc || '来源')}</span>`)
  })
  text = text.replace(WEB_TAG, (_, raw: string) => {
    const a = attrs(raw)
    if (!a.url) return ''
    return slot(`<a class="cite" href="${escape(a.url)}" target="_blank" rel="noopener">${escape(a.title || a.url)}</a>`)
  })
  let n = 0
  text = text.replace(QUOTE, (_, q: string) => {
    const i = n++
    const title = quoteTitles[i] ? ` title="${escape(quoteTitles[i])}"` : ''
    return slot(`<span class="quote" data-quote="${i}"${title}>「${escape(q)}」</span>`)
  })

  const html = (marked.parse(text, { gfm: true, breaks: true, async: false }) as string).replace(
    /\u0000(\d+)\u0000/g,
    (_, i: string) => slots[Number(i)] ?? '',
  )
  return { html, citations }
}
