import type { Chunk } from '@/api/types'

const HEADING = /^#{1,6}\s+(.+?)\s*#*\s*$/gm

// sectionTitles gives each passage the heading it opens with, or else the last heading before it
export function sectionTitles(chunks: Chunk[]): string[] {
  let last = ''
  return chunks.map((c) => {
    const found = [...c.content.matchAll(HEADING)]
    const opens = /^\s*#{1,6}\s/.test(c.content)
    const title = opens ? found[0]![1]! : last
    if (found.length) last = found.at(-1)![1]!
    return title
  })
}

// ymd is a local date as YYYY-MM-DD
export function ymd(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}
