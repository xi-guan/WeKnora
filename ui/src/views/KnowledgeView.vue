<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { listAgents, listKnowledgeBases } from '@/api/endpoints'
import type { Knowledge, KnowledgeBase } from '@/api/types'
import { AGENT_KEY } from '@/chat/sessions'
import { thousands } from '@/format'
import { t } from '@/i18n'
import { buildTree, findNode, inCategory, label, NO_SOURCE, sourceOf } from '@/library/categories'
import { docTitle, kbDocs } from '@/library/docs'
import { ymd } from '@/library/passages'

const PAGE = 20
const route = useRoute()
const router = useRouter()

const kbs = ref<KnowledgeBase[]>([])
const docs = shallowRef<Knowledge[]>([])
const loading = ref(false)
const error = ref('')

// the KB, category, search and page live in the query, so the document page can link back to the same list
const param = (k: string) => (typeof route.query[k] === 'string' ? (route.query[k] as string) : '')
// without a KB in the query, the one the chosen workspace searches
const preferred = ref('')
const kbId = computed(() => param('kb') || preferred.value || kbs.value[0]?.id || '')
const cat = computed(() => param('cat'))
const page = computed(() => Math.max(1, Number(param('page')) || 1))
const keyword = ref(param('q'))

function go(patch: Record<string, string | undefined>) {
  const query: Record<string, string> = {}
  for (const [k, v] of Object.entries({ ...route.query, ...patch })) if (typeof v === 'string' && v) query[k] = v
  void router.replace({ query })
}

onMounted(async () => {
  try {
    const [list, agents] = await Promise.all([listKnowledgeBases(), listAgents().catch(() => [])])
    const agent = agents.find((a) => a.id === localStorage.getItem(AGENT_KEY))
    preferred.value = agent?.config?.knowledge_bases?.find((id) => list.some((k) => k.id === id)) ?? ''
    kbs.value = list
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
})

let loads = 0
watch(kbId, async (id) => {
  docs.value = []
  if (!id) return
  const ticket = ++loads
  loading.value = true
  error.value = ''
  try {
    const all = await kbDocs(id)
    if (ticket === loads) docs.value = all
  } catch (e) {
    if (ticket === loads) error.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (ticket === loads) loading.value = false
  }
}, { immediate: true })

let typing: ReturnType<typeof setTimeout> | undefined
watch(keyword, (k) => {
  clearTimeout(typing)
  typing = setTimeout(() => go({ q: k.trim(), page: undefined }), 250)
})

const tree = computed(() => buildTree(docs.value))
const picked = computed(() => (cat.value ? findNode(tree.value, cat.value)?.node : undefined))
const matches = computed(() => {
  const k = keyword.value.trim().toLocaleLowerCase('sv')
  return docs.value.filter((d) => inCategory(tree.value, d.id, cat.value) && (!k || docTitle(d).toLocaleLowerCase('sv').includes(k)))
})
const pages = computed(() => Math.max(1, Math.ceil(matches.value.length / PAGE)))
const shown = computed(() => matches.value.slice((page.value - 1) * PAGE, page.value * PAGE))
const first = computed(() => (matches.value.length ? (page.value - 1) * PAGE + 1 : 0))

const pickKb = (id: string) => {
  keyword.value = ''
  go({ kb: id, cat: undefined, q: undefined, page: undefined })
}
const pickCat = (key: string) => go({ cat: key || undefined, page: undefined })
const turn = (n: number) => go({ page: n > 1 ? String(n) : undefined })
const sourceName = (d: Knowledge) => (sourceOf(d) === NO_SOURCE ? '' : label(sourceOf(d)))
</script>

<template>
  <main class="lib">
    <header class="top">
      <h1>{{ t('library.title') }}</h1>
      <div v-if="kbs.length > 1" class="seg" role="group" :aria-label="t('library.kb')">
        <button v-for="k in kbs" :key="k.id" :class="{ on: k.id === kbId }" :aria-pressed="k.id === kbId" @click="pickKb(k.id)">
          {{ k.name }}
        </button>
      </div>
      <span v-else class="muted">{{ kbs[0]?.name }}</span>
      <span class="grow" />
      <div class="search">
        <label for="doc-q" class="sr">{{ t('library.search') }}</label>
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="6" /><path d="m20 20-4.5-4.5" /></svg>
        <input id="doc-q" v-model="keyword" type="search" :placeholder="t('library.search')" />
      </div>
    </header>
    <div class="stats">
      <span><b>{{ thousands(docs.length) }}</b> {{ t('library.docsUnit', { n: docs.length }) }}</span>
      <span v-if="tree.sources"><b>{{ tree.sources }}</b> {{ t('library.sourcesUnit', { n: tree.sources }) }}</span>
    </div>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div class="body">
      <nav class="tree" :aria-label="t('library.categories')">
        <button class="item flat" :class="{ on: !cat }" :aria-current="!cat || undefined" @click="pickCat('')">
          {{ t('library.all') }}<span class="n">{{ docs.length }}</span>
        </button>
        <template v-for="n in tree.nodes" :key="n.key">
          <button
            v-if="n.children.length"
            class="group"
            :class="{ on: cat === n.key }"
            :aria-current="cat === n.key || undefined"
            @click="pickCat(n.key)"
          >
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            {{ n.label }}<span class="n">{{ n.count }}</span>
          </button>
          <button
            v-for="c in n.children"
            :key="c.key"
            class="item"
            :class="{ on: cat === c.key }"
            :aria-current="cat === c.key || undefined"
            @click="pickCat(c.key)"
          >
            {{ c.label }}<span class="n">{{ c.count }}</span>
          </button>
          <button
            v-if="!n.children.length"
            class="item flat"
            :class="{ on: cat === n.key }"
            :aria-current="cat === n.key || undefined"
            @click="pickCat(n.key)"
          >
            {{ n.label }}<span class="n">{{ n.count }}</span>
          </button>
        </template>
      </nav>
      <section class="list">
        <div class="list-head">
          <h2>{{ picked?.label ?? t('library.allDocs') }}</h2>
          <span class="meta">{{ t('library.countSorted', { n: matches.length }) }}</span>
        </div>
        <p v-if="loading" class="muted"><span class="spinner" /> {{ t('library.loading') }}</p>
        <template v-else>
          <div class="card">
            <table class="tbl">
              <thead>
                <tr>
                  <th scope="col">{{ t('library.colName') }}</th>
                  <th scope="col">{{ t('library.colSource') }}</th>
                  <th scope="col">{{ t('library.colDate') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="d in shown" :key="d.id">
                  <td class="name">
                    <RouterLink :to="{ name: 'doc', params: { knowledgeId: d.id } }">{{ docTitle(d) }}</RouterLink>
                  </td>
                  <td>{{ sourceName(d) }}</td>
                  <td>{{ ymd(d.created_at) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!shown.length" class="none muted">{{ t('library.none') }}</p>
          </div>
          <div class="pager">
            <span class="meta">{{ t('library.range', { from: first, to: first ? first + shown.length - 1 : 0, n: matches.length }) }}</span>
            <div class="buttons">
              <button class="btn-sm" :disabled="page <= 1" @click="turn(page - 1)">{{ t('library.prev') }}</button>
              <button class="btn-sm" :disabled="page >= pages" @click="turn(page + 1)">{{ t('library.next') }}</button>
            </div>
          </div>
        </template>
      </section>
    </div>
  </main>
</template>

<style scoped>
.lib {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100vh;
}

.top {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  row-gap: 8px;
  min-height: 64px;
  padding: 12px 24px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

h1 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.seg {
  display: inline-flex;
  padding: 3px;
  border-radius: 8px;
  background: var(--hover-soft);
  gap: 2px;
  max-width: 100%;
  overflow-x: auto;
}

.seg button {
  height: 30px;
  padding: 0 12px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  font-size: 13px;
  color: #45494f;
  white-space: nowrap;
}

.seg button:hover:not(.on) {
  background: transparent;
  color: var(--fg);
}

.seg button.on {
  background: var(--surface);
  color: var(--fg);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  font-weight: 500;
}

.grow {
  flex: 1;
}

.search {
  position: relative;
  width: 320px;
  max-width: 100%;
  color: #6a6e75;
}

.search svg {
  position: absolute;
  left: 11px;
  top: 11px;
}

.search input {
  width: 100%;
  height: 38px;
  padding: 0 12px 0 34px;
  border-radius: 8px;
  font-size: 13.5px;
}

.stats {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 10px 24px;
  border-bottom: 1px solid #ededea;
  background: var(--surface-2);
  font-size: 13px;
  color: var(--fg-3);
  flex: none;
}

.stats b {
  font-weight: 600;
}

.body {
  flex: 1;
  min-height: 0;
  display: flex;
}

.tree {
  flex: 0 0 280px;
  padding: 16px 12px;
  border-right: 1px solid var(--line);
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.tree button {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 32px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  text-align: left;
  font-size: 13px;
}

.tree .group {
  padding: 0 8px;
  margin-top: 8px;
  font-weight: 500;
  color: var(--fg-2);
}

.tree .item {
  padding: 0 8px 0 28px;
  color: var(--fg-3);
}

.tree .item.flat {
  padding-left: 8px;
}

.tree .item:not(.flat) + .item.flat {
  margin-top: 8px;
}

.tree button:hover:not(:disabled) {
  background: var(--hover-soft);
}

.tree button.on {
  background: var(--accent-soft);
  color: var(--accent-hover);
  font-weight: 500;
}

.tree button.on:hover {
  background: #dfeaf4;
}

.n {
  margin-left: auto;
  font-size: 12px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  font-weight: 400;
}

.list {
  flex: 1 1 0;
  min-width: 0;
  overflow: auto;
  padding: 16px 24px 24px;
}

.list-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-bottom: 12px;
}

h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.card {
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  overflow-x: auto;
}

.tbl {
  width: 100%;
  border-collapse: collapse;
  font-size: 13.5px;
}

.tbl th {
  text-align: left;
  font-weight: 500;
  font-size: 12px;
  color: var(--muted);
  padding: 0 16px;
  height: 36px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-2);
}

.tbl td {
  padding: 0 16px;
  height: 44px;
  border-bottom: 1px solid #ededea;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.tbl tr:last-child td {
  border-bottom: 0;
}

.tbl tr:hover td {
  background: var(--surface-2);
}

.tbl td.name {
  white-space: normal;
  width: 60%;
}

.tbl a {
  color: var(--fg);
  font-weight: 500;
}

.tbl a:hover {
  color: var(--accent-hover);
  text-decoration: underline;
}

.none {
  margin: 0;
  padding: 16px;
}

.pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 12px;
}

.buttons {
  display: flex;
  gap: 6px;
}

.error {
  color: var(--danger);
  padding: 0 24px;
}
</style>
