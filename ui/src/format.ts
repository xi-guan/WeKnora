import { t, tag, type Key } from '@/i18n'

export function seconds(ms?: number): string {
  if (ms === undefined) return ''
  const s = ms / 1000
  const n = s < 10 ? s.toLocaleString(tag(), { minimumFractionDigits: 1, maximumFractionDigits: 1 }) : Math.round(s).toLocaleString(tag())
  return t('common.seconds', { n })
}

export const thousands = (n?: number) => (n === undefined ? '' : n.toLocaleString(tag()))

export function when(iso: string, now = new Date()): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  if (d.toDateString() === now.toDateString()) return `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const year = d.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' as const }
  return new Intl.DateTimeFormat(tag(), { ...year, month: 'short', day: 'numeric' }).format(d)
}

const dayStart = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()

export type Day = 'today' | 'yesterday' | 'earlier'

export function dayOf(iso: string, now = new Date()): Day {
  const days = Math.round((dayStart(now) - dayStart(new Date(iso))) / 86_400_000)
  return days <= 0 ? 'today' : days === 1 ? 'yesterday' : 'earlier'
}

export const dayName = (d: Day) => t(`common.${d}`)

// byDay keeps the order of the items and groups them under today / yesterday / earlier; the label of each item is a clock time for the first two
export function byDay<T>(items: T[], at: (t: T) => string, now = new Date()): { day: Day; items: { item: T; label: string }[] }[] {
  const groups: { day: Day; items: { item: T; label: string }[] }[] = []
  for (const item of items) {
    const iso = at(item)
    const day = dayOf(iso, now)
    const label = day === 'earlier' ? when(iso, now) : when(iso, new Date(iso))
    let g = groups.find((x) => x.day === day)
    if (!g) groups.push((g = { day, items: [] }))
    g.items.push({ item, label })
  }
  return groups
}

const MATCH_TYPES: Record<number, Key> = {
  0: 'common.matchVector',
  1: 'common.matchKeyword',
  2: 'common.matchNeighbour',
  3: 'common.matchHistory',
  4: 'common.matchParent',
  5: 'common.matchRelation',
  6: 'common.matchGraph',
  7: 'common.matchWeb',
  9: 'common.matchData',
}

export const matchType = (n?: number) => (n === undefined ? '' : MATCH_TYPES[n] ? t(MATCH_TYPES[n]) : t('common.matchOther', { n }))

const CHECKS: Record<string, Key> = {
  quote: 'common.checkQuote',
  grounding: 'common.checkGrounding',
  number: 'common.checkNumber',
  answer: 'common.checkAnswer',
}

export const checkName = (check: string) => (CHECKS[check] ? t(CHECKS[check]) : t('common.checkOther', { name: check }))

// clock is the time of day with seconds, for a step in the process
export function clock(ms?: number): string {
  if (ms === undefined) return ''
  const d = new Date(ms)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}
