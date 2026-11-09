import { chunkById, listChunks } from '@/api/endpoints'
import type { Chunk, SearchRow } from '@/api/types'
import type { Process, Step } from './model'

const PAGE = 100

// neighbours is the passages at index-1..index+1 of a document, in order, and how many passages it has
export async function neighbours(knowledgeId: string, index: number): Promise<{ chunks: Chunk[]; total: number }> {
  const want = [index - 1, index, index + 1].filter((i) => i >= 0)
  const pages = [...new Set(want.map((i) => Math.floor(i / PAGE) + 1))]
  const got = await Promise.all(pages.map((p) => listChunks(knowledgeId, p, PAGE)))
  const total = got[0]?.total ?? 0
  const chunks = got
    .flatMap((g) => g.data)
    .filter((c) => want.includes(c.chunk_index))
    .sort((a, b) => a.chunk_index - b.chunk_index)
  return { chunks, total }
}

export interface Located {
  knowledgeId?: string
  title: string
  index?: number
  content: string
  chunkId?: string
}

// locate finds a passage the answer pointed at: in the searches first, else by id from the backend
export async function locate(p: Process, f: { chunkId?: string; chunk?: SearchRow }): Promise<Located | null> {
  const id = f.chunk?.chunk_id ?? f.chunkId
  const known = f.chunk ?? searchRows(p.steps).find((r) => r.chunk_id === id)
  if (known)
    return {
      knowledgeId: known.knowledge_id,
      title: known.knowledge_title || '',
      index: known.chunk_index,
      content: known.content || known.match_snippet || '',
      chunkId: known.chunk_id,
    }
  if (!id) return null
  const c = await chunkById(id)
  return { knowledgeId: c.knowledge_id, title: '', index: c.chunk_index, content: c.content, chunkId: c.id }
}

const searchRows = (steps: Step[]) => steps.flatMap((s) => (s.kind === 'search' ? s.results : []))

// rankOf tells where a passage first came up: the search's position among all searches and the passage's rank in it
export function rankOf(steps: Step[], chunkId?: string): { search: number; rank: number; score?: number } | null {
  if (!chunkId) return null
  let n = 0
  for (const s of steps) {
    if (s.kind !== 'search') continue
    n++
    const r = s.results.findIndex((x) => x.chunk_id === chunkId)
    if (r !== -1) return { search: n, rank: r + 1, score: s.results[r]!.score }
  }
  return null
}

// heading splits a passage's leading markdown heading from its text
export function heading(content: string): { title: string; text: string } {
  const m = /^\s*#{1,6}\s+(.+)\n+/.exec(content)
  return m ? { title: m[1]!.trim(), text: content.slice(m[0].length) } : { title: '', text: content }
}
