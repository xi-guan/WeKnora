<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { getKnowledge } from '@/api/endpoints'
import type { Chunk, Knowledge, SearchRow } from '@/api/types'
import { t } from '@/i18n'
import { label, NO_SOURCE, sourceOf } from '@/library/categories'
import { materials, type Process } from '@/process/model'
import { heading, locate, neighbours, rankOf, type Located } from '@/process/passage'
import { findQuote } from '@/render/answer'

const props = defineProps<{ process: Process; focus: { chunkId?: string; chunk?: SearchRow; quote?: string }; used: Set<string> }>()
const emit = defineEmits<{ back: []; close: [] }>()
const router = useRouter()

const at = ref<Located | null>(null)
const around = ref<Chunk[]>([])
const total = ref<number | null>(null)
const doc = ref<Knowledge | null>(null)
const error = ref('')

watch(
  () => props.focus,
  async (f) => {
    at.value = null
    around.value = []
    total.value = null
    doc.value = null
    error.value = ''
    try {
      const found = await locate(props.process, f)
      if (props.focus !== f) return
      if (!found) {
        error.value = t('process.notFound')
        return
      }
      at.value = found
      if (!found.knowledgeId) return
      // the neighbours and the document's source are extras: the passage itself is already shown
      const [n, d] = await Promise.all([
        found.index === undefined ? null : neighbours(found.knowledgeId, found.index).catch(() => null),
        getKnowledge(found.knowledgeId).catch(() => null),
      ])
      if (props.focus !== f) return
      if (n) {
        around.value = n.chunks
        total.value = n.total
      }
      doc.value = d
    } catch (e) {
      error.value = e instanceof Error ? e.message : String(e)
    }
  },
  { immediate: true },
)

interface Block {
  index?: number
  title: string
  pieces: { text: string; mark: boolean }[]
  current: boolean
}

// the passage split around the quote so the quote can be marked without v-html
function split(content: string, quote?: string): { text: string; mark: boolean }[] {
  const pos = quote ? findQuote(content, quote) : null
  if (!pos) return [{ text: content, mark: false }]
  return [
    { text: content.slice(0, pos[0]), mark: false },
    { text: content.slice(pos[0], pos[1]), mark: true },
    { text: content.slice(pos[1]), mark: false },
  ]
}

// markdown marks read as noise in a passage shown as text
const plain = (t: string) => t.replace(/^#{1,6}\s+/gm, '').replace(/\*\*|__/g, '')

const body = ref<HTMLElement>()
watch(around, () => void nextTick(() => body.value?.querySelector('.src.on')?.scrollIntoView({ block: 'nearest' })))

const blocks = computed<Block[]>(() => {
  const a = at.value
  if (!a) return []
  const fetched = around.value.some((c) => c.chunk_index === a.index)
  const list = fetched ? around.value : [{ id: a.chunkId ?? '', chunk_index: a.index ?? 0, content: a.content }]
  return list.map((c) => {
    const current = c.chunk_index === a.index
    const h = heading(c.content)
    return { index: c.chunk_index, title: h.title, pieces: split(plain(h.text.trim()), current ? props.focus.quote : undefined), current }
  })
})

const title = computed(() => at.value?.title || doc.value?.title || t('process.sourceText'))
const rank = computed(() => rankOf(props.process.steps, at.value?.chunkId))
const handed = computed(() => !!at.value?.chunkId && materials(props.process).some((m) => m.chunks.some((c) => c.chunk_id === at.value?.chunkId)))
const cited = computed(() => !!at.value?.chunkId && props.used.has(at.value.chunkId))
const sourceUrl = computed(() => doc.value?.metadata?.source_url)
// the source's name as the knowledge page shows it, else the site's host
const sourceName = computed(() => {
  if (doc.value && sourceOf(doc.value) !== NO_SOURCE) return label(sourceOf(doc.value))
  try {
    return sourceUrl.value ? new URL(sourceUrl.value).host : ''
  } catch {
    return ''
  }
})
// the knowledge page adds this route; without it there is no link
const libraryLink = computed(() =>
  at.value?.knowledgeId && router.hasRoute('doc')
    ? { name: 'doc', params: { knowledgeId: at.value.knowledgeId }, query: at.value.chunkId ? { chunk: at.value.chunkId } : {} }
    : null,
)
</script>

<template>
  <div class="pv">
    <div class="head">
      <button class="btn-sm" @click="emit('back')">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 6-6 6 6 6" /></svg>
        {{ t('process.panel') }}
      </button>
      <span class="divider" />
      <h2>{{ title }}</h2>
      <span v-if="at?.index !== undefined" class="meta">§{{ at.index + 1 }}<template v-if="total"> / {{ total }}</template></span>
      <span class="spacer" />
      <RouterLink v-if="libraryLink" :to="libraryLink" class="btn-sm open">{{ t('process.openLib') }}</RouterLink>
      <button class="iconbtn" :aria-label="t('process.closePanel')" @click="emit('close')">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
      </button>
    </div>
    <div v-if="at" class="info">
      <span v-if="sourceUrl">{{ t('process.source') }} <a :href="sourceUrl" target="_blank" rel="noopener noreferrer">{{ sourceName || sourceUrl }}</a></span>
      <span v-if="rank">{{ t('process.rankInfo', { search: rank.search, rank: rank.rank }) }}<template v-if="rank.score !== undefined"> · {{ rank.score.toFixed(2) }}</template></span>
      <span>{{ handed ? t('process.given') : t('process.notGiven') }}<template v-if="cited"> · {{ t('process.citedLower') }}</template></span>
    </div>
    <div ref="body" class="body">
      <p v-if="error" class="meta">{{ error }}</p>
      <p v-else-if="!at" class="meta"><span class="spinner" /> {{ t('process.loading') }}</p>
      <div v-for="b in blocks" :key="b.index" class="src" :class="{ on: b.current }">
        <div class="src-h">
          <span class="mono n">§{{ (b.index ?? 0) + 1 }}</span>
          <span v-if="b.current && cited" class="badge cited">{{ t('process.cited') }}</span>
        </div>
        <div v-if="b.title" class="src-t">{{ b.title }}</div>
        <div class="src-text"><template v-for="(x, i) in b.pieces" :key="i"><mark v-if="x.mark">{{ x.text }}</mark><template v-else>{{ x.text }}</template></template></div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.pv {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
}

.head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 56px;
  flex: none;
  padding: 0 12px;
  border-bottom: 1px solid var(--line);
}

.divider {
  width: 1px;
  height: 18px;
  background: var(--line);
  flex: none;
}

h2 {
  margin: 0 0 0 4px;
  font-size: 14px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  flex: none;
}

.spacer {
  flex: 1;
}

.open {
  flex: none;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius);
  background: var(--surface);
}

.open:hover {
  background: var(--bg);
}

.info {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  padding: 10px 20px;
  border-bottom: 1px solid #ededea;
  background: var(--surface-2);
  font-size: 12.5px;
  color: var(--icon);
}

.body {
  flex: 1;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 20px;
}

.src {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 12px 14px;
  font-size: 14px;
  line-height: 1.7;
  color: #6a6e75;
}

.src.on {
  border-color: var(--accent-line);
  color: var(--fg);
  box-shadow: 0 0 0 3px #eef4fa;
}

.src-h {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
}

.n {
  font-size: 11.5px;
}

.src.on .n {
  color: var(--accent-hover);
}

.src-t {
  font-weight: 600;
  margin-bottom: 2px;
}

.src-text {
  white-space: pre-wrap;
}

/* neighbours are context: a few lines each */
.src:not(.on) .src-text {
  display: -webkit-box;
  -webkit-line-clamp: 4;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.badge.cited {
  display: inline-flex;
  align-items: center;
  height: 20px;
  font-size: 11.5px;
  padding: 0 6px;
  border-radius: 4px;
  border: 1px solid var(--accent-line);
  background: var(--accent-soft);
  color: var(--accent-hover);
}

mark {
  background: #e1ecf6;
  color: var(--accent-ink);
  box-shadow: inset 0 -2px 0 #8fb1d3;
  padding: 1px 2px;
  border-radius: 2px;
}
</style>
