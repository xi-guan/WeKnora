import { checkName, matchType, seconds } from '@/format'
import { t, type Key } from '@/i18n'
import { isDraft, materials, splitAnswer, summarize, type Process, type Step, type Summary } from './model'

export function searchTitle(s: Extract<Step, { kind: 'search' }>): string {
  if (s.origin.by === 'check') return t('process.searchAuto', { name: checkName(s.origin.check) })
  if (s.origin.by === 'forced') return t('process.searchForced')
  return t('process.search')
}

const TOOL_NAMES: Record<string, Key> = {
  read_document: 'process.toolRead',
  list_documents: 'process.toolList',
  query_knowledge_graph: 'process.toolGraph',
  web_search: 'process.toolWebSearch',
  web_fetch: 'process.toolWebFetch',
}

export function toolName(s: Extract<Step, { kind: 'tool' }>): string {
  const key = TOOL_NAMES[s.name]
  return key ? t(key) : s.name
}

export const toolArgs = (s: Extract<Step, { kind: 'tool' }>) =>
  Object.entries(s.args)
    .map(([k, v]) => `${k}=${typeof v === 'string' ? v : JSON.stringify(v)}`)
    .join(' ')

export function toolTitle(s: Extract<Step, { kind: 'tool' }>): string {
  const args = toolArgs(s)
  return `${toolName(s)}${args ? ` ${args}` : ''}`
}

// originParts names who started the searches: the forced first round, the model, the answer checks
export function originParts(o: Summary['byOrigin']): string[] {
  return [
    o.forced ? t('process.originForced', { n: o.forced }) : '',
    o.model ? t('process.originModel', { n: o.model }) : '',
    o.check ? t('process.originCheck', { n: o.check }) : '',
  ].filter(Boolean)
}

// processText is the whole process as plain text in the chosen language, for pasting to someone else
export function processText(p: Process): string {
  const sum = summarize(p)
  const origin = originParts(sum.byOrigin).join(' + ')
  const failed = (error?: string) => (error ? ` · ${t('process.failedWith', { error })}` : '')
  const out: string[] = [
    t('process.summary', {
      time: seconds(sum.totalMs) || '-',
      n: String(sum.searches),
      origin: origin ? ` (${origin})` : '',
      p: sum.passages,
      i: sum.promptTokens ?? '-',
      o: sum.completionTokens ?? '-',
    }),
    '',
  ]
  p.steps.forEach((s, i) => {
    const n = `${i + 1}.`
    switch (s.kind) {
      case 'question':
        out.push(`${n} ${t('process.ask')}: ${s.text}`)
        break
      case 'search':
        out.push(`${n} ${searchTitle(s)} "${s.query}" · ${t('process.results', { n: s.count })} · ${seconds(s.durationMs)}${failed(s.error)}`)
        s.results.forEach((r, j) =>
          out.push(`   ${j + 1}. ${r.knowledge_title ?? ''} · ${r.score?.toFixed(2) ?? '-'} · ${matchType(r.match_type)}`),
        )
        break
      case 'thinking':
        out.push(`${n} ${isDraft(p.steps, i) ? t('process.draft') : t('process.think')} ${seconds(s.durationMs)}`, indent(s.text))
        break
      case 'tool':
        out.push(`${n} ${toolTitle(s)} · ${seconds(s.durationMs)}${failed(s.error)}`)
        break
      case 'note':
        out.push(`${n} ${isDraft(p.steps, i) ? t('process.draft') : t('process.note')}`, indent(s.text))
        break
    }
  })
  out.push('', `${t('process.mat')}:`)
  for (const m of materials(p))
    out.push(`- ${m.title}: ${t('process.passagesN', { n: m.chunks.length })}${m.chunks.some((c) => c.cited) ? ` (${t('process.citedLower')})` : ''}`)
  const parts = splitAnswer(p.answer)
  out.push('', `${t('process.answer')} ${seconds(p.answerMs)}:`, parts.body)
  if (parts.warnings.length) out.push('', `${t('process.checkNotes')}:`, ...parts.warnings.map((w) => `- ${w}`))
  return out.join('\n')
}

const indent = (t: string) =>
  t
    .trim()
    .split('\n')
    .map((l) => `   ${l}`)
    .join('\n')
