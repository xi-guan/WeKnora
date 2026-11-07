import { checkName, matchType, seconds } from '@/format'
import { isDraft, materials, splitAnswer, summarize, type Process, type Step } from './model'

export function searchTitle(s: Extract<Step, { kind: 'search' }>): string {
  if (s.origin.by === 'check') return `${checkName(s.origin.check)} (自动)`
  if (s.origin.by === 'forced') return '搜索 (自动, 第一轮)'
  return '搜索'
}

const TOOL_NAMES: Record<string, string> = {
  read_document: '读文档',
  list_documents: '列出文档',
  query_knowledge_graph: '查知识图谱',
  web_search: '网页搜索',
  web_fetch: '读网页',
}

export function toolTitle(s: Extract<Step, { kind: 'tool' }>): string {
  const args = Object.entries(s.args)
    .map(([k, v]) => `${k}=${typeof v === 'string' ? v : JSON.stringify(v)}`)
    .join(' ')
  return `${TOOL_NAMES[s.name] ?? s.name}${args ? ` ${args}` : ''}`
}

// processText is the whole process as plain text, for pasting to someone else
export function processText(p: Process): string {
  const sum = summarize(p)
  const out: string[] = [
    `总耗时 ${seconds(sum.totalMs) || '-'} · ${sum.searches} 次搜索 · 交给 AI ${sum.passages} 段 · token 输入 ${sum.promptTokens ?? '-'} / 输出 ${sum.completionTokens ?? '-'}`,
    '',
  ]
  p.steps.forEach((s, i) => {
    const n = `${i + 1}.`
    switch (s.kind) {
      case 'question':
        out.push(`${n} 提问: ${s.text}`)
        break
      case 'search':
        out.push(`${n} ${searchTitle(s)} "${s.query}" · ${s.count} 条 · ${seconds(s.durationMs)}${s.error ? ` · 失败: ${s.error}` : ''}`)
        s.results.forEach((r, j) =>
          out.push(`   ${j + 1}. ${r.knowledge_title ?? ''} · ${r.score?.toFixed(2) ?? '-'} · ${matchType(r.match_type)}`),
        )
        break
      case 'thinking':
        out.push(`${n} ${isDraft(p.steps, i) ? '回答草稿 (核对前)' : '思考'} ${seconds(s.durationMs)}`, indent(s.text))
        break
      case 'tool':
        out.push(`${n} ${toolTitle(s)} · ${seconds(s.durationMs)}${s.error ? ` · 失败: ${s.error}` : ''}`)
        break
      case 'note':
        out.push(`${n} ${isDraft(p.steps, i) ? '回答草稿 (核对前)' : '说明'}`, indent(s.text))
        break
    }
  })
  out.push('', '交给 AI 的材料:')
  for (const m of materials(p)) out.push(`- ${m.title}: ${m.chunks.length} 段${m.chunks.some((c) => c.cited) ? ' (被引用)' : ''}`)
  const parts = splitAnswer(p.answer)
  out.push('', `回答 ${seconds(p.answerMs)}:`, parts.body)
  if (parts.warnings.length) out.push('', '核对提示:', ...parts.warnings.map((w) => `- ${w}`))
  return out.join('\n')
}

const indent = (t: string) =>
  t
    .trim()
    .split('\n')
    .map((l) => `   ${l}`)
    .join('\n')
