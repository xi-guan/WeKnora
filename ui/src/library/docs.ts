import { listKnowledge } from '@/api/endpoints'
import type { Knowledge } from '@/api/types'
import { t } from '@/i18n'

const PAGE = 1000
const cache = new Map<string, Promise<Knowledge[]>>()

async function fetchAll(kbId: string): Promise<Knowledge[]> {
  const out: Knowledge[] = []
  for (let page = 1; ; page++) {
    const r = await listKnowledge(kbId, page, PAGE)
    out.push(...r.data)
    if (out.length >= r.total || r.data.length === 0) return out
  }
}

// kbDocs is every document of a KB, sorted by title; categories need them all, so they load once per tab
export function kbDocs(kbId: string): Promise<Knowledge[]> {
  let p = cache.get(kbId)
  if (!p) {
    p = fetchAll(kbId).then((docs) => docs.sort((a, b) => docTitle(a).localeCompare(docTitle(b), 'sv')))
    p.catch(() => cache.delete(kbId))
    cache.set(kbId, p)
  }
  return p
}

export const docTitle = (d: Knowledge) => d.title || d.file_name || t('library.untitled')
