export function seconds(ms?: number): string {
  if (ms === undefined) return ''
  const s = ms / 1000
  return s < 10 ? `${s.toFixed(1)} 秒` : `${Math.round(s)} 秒`
}

export const thousands = (n?: number) => (n === undefined ? '' : n.toLocaleString('en-US'))

export function when(iso: string, now = new Date()): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (d.toDateString() === now.toDateString()) return hm
  const md = `${d.getMonth() + 1}月${d.getDate()}日`
  return d.getFullYear() === now.getFullYear() ? md : `${d.getFullYear()}年${md}`
}

const MATCH_TYPES: Record<number, string> = {
  0: '向量',
  1: '关键词',
  2: '相邻段落',
  3: '历史',
  4: '父段落',
  5: '关系',
  6: '图谱',
  7: '网页',
  9: '数据分析',
}

export const matchType = (t?: number) => (t === undefined ? '' : MATCH_TYPES[t] ?? `类型 ${t}`)

const CHECKS: Record<string, string> = {
  quote: '核对引用',
  grounding: '核对依据',
  number: '核对数字',
  answer: '核对回答',
}

export const checkName = (check: string) => CHECKS[check] ?? `核对 ${check}`
