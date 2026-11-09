import type { Knowledge } from '@/api/types'
import { t } from '@/i18n'

// display names for the sources and URL folders of the Swedish import; anything else gets a readable slug
const LABELS: Record<string, string> = {
  'vardpersonal-1177': '1177 vårdpersonal',
  folkhalsomyndigheten: 'Folkhälsomyndigheten',
  'lakemedelsverket-smpc': 'Läkemedelsverket SmPC',
  'socialstyrelsen-foreskrifter': 'Socialstyrelsen föreskrifter',
  'riksdagen-sfs': 'Lagar (Riksdagen)',
  'kliniska-kunskapsstod': 'Kliniska kunskapsstöd',
  vardforlopp: 'Vårdförlopp',
  'smittsamma-sjukdomar': 'Smittsamma sjukdomar',
  vaccinationer: 'Vaccinationer',
}

export const NO_SOURCE = '-'
const OTHER = '-'

export function label(slug: string): string {
  if (slug === NO_SOURCE) return t('library.uncategorised')
  if (LABELS[slug]) return LABELS[slug]
  let s = slug
  try {
    s = decodeURIComponent(slug)
  } catch {
    // keep the raw slug
  }
  s = s.replace(/[-_]+/g, ' ').trim()
  return s.charAt(0).toUpperCase() + s.slice(1)
}

export interface Node {
  key: string
  label: string
  count: number
  children: Node[]
}

export interface Tree {
  nodes: Node[]
  // number of distinct sources, without the uncategorised bucket
  sources: number
  // key of the deepest node each document is in
  docKey: Map<string, string>
}

export const sourceOf = (d: Knowledge) => d.metadata?.source || NO_SOURCE

function segmentsOf(url?: string): string[] {
  if (!url) return []
  try {
    return new URL(url).pathname.split('/').filter(Boolean)
  } catch {
    return []
  }
}

// splitDepth is the first folder level where a source's documents differ, or -1 when they never do
function splitDepth(dirs: string[][]): number {
  const max = Math.max(0, ...dirs.map((d) => d.length))
  for (let i = 0; i < max; i++) if (new Set(dirs.map((d) => d[i] ?? OTHER)).size > 1) return i
  return -1
}

const byCount = (a: Node, b: Node) => b.count - a.count || a.label.localeCompare(b.label, 'sv')

// buildTree groups documents by metadata.source, then by the URL folder that splits a source; a KB without sources gives no nodes
export function buildTree(docs: Knowledge[]): Tree {
  const docKey = new Map<string, string>()
  const bySource = new Map<string, Knowledge[]>()
  for (const d of docs) {
    const s = sourceOf(d)
    bySource.set(s, [...(bySource.get(s) ?? []), d])
  }
  if (bySource.size === 1 && bySource.has(NO_SOURCE)) return { nodes: [], sources: 0, docKey }
  const nodes: Node[] = []
  for (const [source, list] of bySource) {
    const node: Node = { key: source, label: label(source), count: list.length, children: [] }
    const segs = list.map((d) => segmentsOf(d.metadata?.source_url))
    // folders of each page: the URL path without the page itself
    const dirs = segs.map((s) => s.slice(0, -1))
    const depth = source === NO_SOURCE ? -1 : splitDepth(dirs)
    if (depth === -1) list.forEach((d) => docKey.set(d.id, source))
    const folders = new Set(depth === -1 ? [] : dirs.flatMap((d) => (d[depth] ? [d[depth]] : [])))
    const subs = new Map<string, Node>()
    list.forEach((d, i) => {
      if (depth === -1) return
      // a folder's own landing page (…/vaccinationer/) has the folder as its last segment
      const own = segs[i]![depth]
      const slug = dirs[i]![depth] ?? (own && folders.has(own) ? own : OTHER)
      const key = `${source}/${slug}`
      let sub = subs.get(key)
      if (!sub) subs.set(key, (sub = { key, label: slug === OTHER ? t('library.other') : label(slug), count: 0, children: [] }))
      sub.count++
      docKey.set(d.id, key)
    })
    node.children = [...subs.values()].sort(byCount)
    nodes.push(node)
  }
  return { nodes: nodes.sort(byCount), sources: [...bySource.keys()].filter((s) => s !== NO_SOURCE).length, docKey }
}

// inCategory tells whether a document sits under the node with this key; '' is everything
export function inCategory(tree: Tree, docId: string, key: string): boolean {
  if (!key) return true
  const k = tree.docKey.get(docId) ?? ''
  return k === key || k.startsWith(`${key}/`)
}

export function findNode(tree: Tree, key: string): { node: Node; parent?: Node } | undefined {
  for (const n of tree.nodes) {
    if (n.key === key) return { node: n }
    const c = n.children.find((x) => x.key === key)
    if (c) return { node: c, parent: n }
  }
  return undefined
}
