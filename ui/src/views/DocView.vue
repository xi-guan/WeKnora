<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { marked } from 'marked'
import { getKnowledge, listChunks } from '@/api/endpoints'
import type { Chunk, Knowledge } from '@/api/types'
import { t } from '@/i18n'
import { buildTree, findNode, label, NO_SOURCE, sourceOf } from '@/library/categories'
import { docTitle, kbDocs } from '@/library/docs'
import { sectionTitles, ymd } from '@/library/passages'
import { sanitize } from '@/render/sanitize'

const route = useRoute()
const doc = shallowRef<Knowledge | null>(null)
const chunks = shallowRef<Chunk[]>([])
const catKey = ref('')
// the KB's documents, for the category; the tree is built in a computed so its names follow the language
const kbList = shallowRef<Knowledge[]>([])
const catLabel = computed(() => (catKey.value ? findNode(buildTree(kbList.value), catKey.value)?.node.label ?? '' : ''))
const error = ref('')
const loading = ref(true)

const knowledgeId = computed(() => String(route.params.knowledgeId ?? ''))
const markedChunk = computed(() => (typeof route.query.chunk === 'string' ? route.query.chunk : ''))
const titles = computed(() => sectionTitles(chunks.value))
const source = computed(() => (doc.value && sourceOf(doc.value) !== NO_SOURCE ? label(sourceOf(doc.value)) : ''))
const back = computed(() => ({
  name: 'knowledge',
  query: { ...(doc.value?.knowledge_base_id ? { kb: doc.value.knowledge_base_id } : {}), ...(catKey.value ? { cat: catKey.value } : {}) },
}))

// the opening heading is shown above the passage, so the text starts after it
const body = (c: Chunk) =>
  sanitize(marked.parse(c.content.replace(/^\s*#{1,6}\s[^\n]*\n*/, ''), { gfm: true, breaks: true, async: false }) as string)

let loads = 0
watch(
  knowledgeId,
  async (id) => {
    const ticket = ++loads
    loading.value = true
    error.value = ''
    doc.value = null
    chunks.value = []
    catKey.value = ''
    kbList.value = []
    try {
      const d = await getKnowledge(id)
      // a document has at most a few hundred chunks; load them all, 100 per call
      const all: Chunk[] = []
      for (let p = 1; ; p++) {
        const r = await listChunks(id, p)
        all.push(...r.data)
        if (all.length >= r.total || r.data.length === 0) break
      }
      if (ticket !== loads) return
      doc.value = d
      chunks.value = all.sort((a, b) => a.chunk_index - b.chunk_index)
      loading.value = false
      void scrollToMarked()
      if (d.knowledge_base_id) void placeInTree(d, ticket)
    } catch (e) {
      if (ticket !== loads) return
      error.value = e instanceof Error ? e.message : String(e)
      loading.value = false
    }
  },
  { immediate: true },
)

// the category needs the whole KB: a source only splits by URL folder when its documents differ there
async function placeInTree(d: Knowledge, ticket: number) {
  const list = await kbDocs(d.knowledge_base_id!).catch(() => [])
  const tree = buildTree(list)
  const key = tree.docKey.get(d.id) ?? ''
  if (ticket !== loads || !key || !findNode(tree, key)) return
  kbList.value = list
  catKey.value = key
}

async function scrollToMarked() {
  await nextTick()
  if (markedChunk.value) document.getElementById(`chunk-${markedChunk.value}`)?.scrollIntoView({ block: 'center' })
}

watch(markedChunk, scrollToMarked)
</script>

<template>
  <main class="doc-page">
    <header class="top">
      <RouterLink class="btn-sm back" :to="back">
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 6-6 6 6 6" /></svg>
        {{ catLabel || source || t('library.title') }}
      </RouterLink>
      <h1>{{ doc ? docTitle(doc) : '' }}</h1>
      <span v-if="doc" class="meta">
        <template v-if="source">{{ source }} · </template>{{ t('library.docMeta', { n: chunks.length, date: ymd(doc.created_at) }) }}
      </span>
    </header>
    <div class="scroll">
      <div class="inner">
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <p v-else-if="loading" class="muted"><span class="spinner" /> {{ t('library.loading') }}</p>
        <template v-else-if="doc">
          <a v-if="doc.metadata?.source_url" class="btn-sm origin" :href="doc.metadata.source_url" target="_blank" rel="noopener noreferrer">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" /></svg>
            {{ t('library.openSource') }}
            <span class="url">{{ doc.metadata.source_url }}</span>
          </a>
          <section aria-labelledby="h-seg" class="section">
            <div class="section-head">
              <h2 id="h-seg">{{ t('library.passages') }}</h2>
              <span class="meta">{{ t('library.passagesNote', { n: chunks.length }) }}</span>
            </div>
            <ol class="card">
              <li
                v-for="(c, i) in chunks"
                :id="`chunk-${c.id}`"
                :key="c.id"
                class="seg"
                :class="{ on: c.id === markedChunk }"
                :aria-current="c.id === markedChunk || undefined"
              >
                <span class="no">§{{ c.chunk_index + 1 }}</span>
                <div class="seg-body">
                  <div v-if="titles[i]" class="seg-h">{{ titles[i] }}</div>
                  <!-- sanitized in render/sanitize.ts -->
                  <div class="seg-tx" v-html="body(c)" />
                </div>
              </li>
            </ol>
            <p v-if="!chunks.length" class="muted">{{ t('library.noPassages') }}</p>
          </section>
        </template>
      </div>
    </div>
  </main>
</template>

<style scoped>
.doc-page {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100vh;
}

.top {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 64px;
  padding: 10px 24px;
  border-bottom: 1px solid var(--line);
  flex: none;
  flex-wrap: wrap;
}

.btn-sm {
  border: 1px solid var(--line-strong);
  border-radius: var(--radius);
  background: var(--surface);
}

.btn-sm:hover {
  background: var(--bg);
  color: var(--fg-2);
}

h1 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.inner {
  max-width: 960px;
  margin: 0 auto;
  padding: 24px 32px 40px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.origin {
  align-self: flex-start;
  max-width: 100%;
}

.url {
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
}

.section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.section-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
}

h2 {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--fg-3);
}

.card {
  list-style: none;
  margin: 0;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  overflow: hidden;
}

.seg {
  display: grid;
  grid-template-columns: 52px minmax(0, 1fr);
  column-gap: 14px;
  align-items: baseline;
  padding: 12px 16px;
  border-top: 1px solid #ededea;
  scroll-margin: 24px;
}

.seg:first-child {
  border-top: 0;
}

.seg.on {
  background: #f3f7fb;
  box-shadow: inset 3px 0 0 var(--accent);
}

.no {
  font-family: var(--mono);
  font-size: 12.5px;
  color: var(--muted);
}

.seg.on .no {
  color: var(--accent-hover);
  font-weight: 500;
}

.seg-h {
  font-size: 12px;
  color: var(--muted);
  margin-bottom: 2px;
}

.seg-tx {
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--fg-2);
  overflow-wrap: anywhere;
}

.seg-tx :deep(p),
.seg-tx :deep(ul),
.seg-tx :deep(ol) {
  margin: 0 0 6px;
}

.seg-tx :deep(ul),
.seg-tx :deep(ol) {
  padding-left: 18px;
}

.seg-tx :deep(:last-child) {
  margin-bottom: 0;
}

.seg-tx :deep(h1),
.seg-tx :deep(h2),
.seg-tx :deep(h3),
.seg-tx :deep(h4),
.seg-tx :deep(h5),
.seg-tx :deep(h6) {
  margin: 8px 0 2px;
  font-size: 13px;
  font-weight: 600;
  color: var(--fg-3);
}

.seg-tx :deep(table) {
  border-collapse: collapse;
  margin: 4px 0 6px;
}

.seg-tx :deep(th),
.seg-tx :deep(td) {
  border-bottom: 1px solid var(--line-soft);
  padding: 4px 8px;
  text-align: left;
}

.error {
  color: var(--danger);
}
</style>
