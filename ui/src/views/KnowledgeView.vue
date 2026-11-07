<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { listChunks, listKnowledge, listKnowledgeBases } from '@/api/endpoints'
import type { Chunk, Knowledge, KnowledgeBase } from '@/api/types'
import { when } from '@/format'

const PAGE = 50
const kbs = ref<KnowledgeBase[]>([])
const kbId = ref('')
const keyword = ref('')
const docs = ref<Knowledge[]>([])
const total = ref(0)
const page = ref(1)
const error = ref('')
const loading = ref(false)

const doc = ref<Knowledge | null>(null)
const chunks = ref<Chunk[]>([])
const chunkTotal = ref(0)
const chunkError = ref('')

const kb = computed(() => kbs.value.find((k) => k.id === kbId.value))
const pages = computed(() => Math.max(1, Math.ceil(total.value / PAGE)))

const host = (url?: string) => {
  try {
    return url ? new URL(url).host : ''
  } catch {
    return ''
  }
}

onMounted(async () => {
  try {
    kbs.value = await listKnowledgeBases()
    kbId.value = kbs.value[0]?.id ?? ''
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  }
})

async function load() {
  if (!kbId.value) return
  loading.value = true
  error.value = ''
  try {
    const r = await listKnowledge(kbId.value, page.value, PAGE, keyword.value.trim())
    docs.value = r.data
    total.value = r.total
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

watch(kbId, () => {
  page.value = 1
  doc.value = null
  void load()
})
watch(page, load)

let typing: ReturnType<typeof setTimeout> | undefined
watch(keyword, () => {
  clearTimeout(typing)
  typing = setTimeout(() => {
    page.value = 1
    void load()
  }, 300)
})

async function openDoc(d: Knowledge) {
  doc.value = d
  chunks.value = []
  chunkTotal.value = 0
  chunkError.value = ''
  try {
    // a document has at most a few hundred chunks; load them all, 100 per call
    for (let p = 1; ; p++) {
      const r = await listChunks(d.id, p)
      if (doc.value !== d) return
      chunks.value.push(...r.data)
      chunkTotal.value = r.total
      if (chunks.value.length >= r.total || r.data.length === 0) break
    }
  } catch (e) {
    chunkError.value = e instanceof Error ? e.message : String(e)
  }
}
</script>

<template>
  <div class="page">
    <header class="top">
      <RouterLink to="/" class="back">← 问答</RouterLink>
      <h1>资料</h1>
      <select v-if="kbs.length > 1" v-model="kbId" aria-label="知识库">
        <option v-for="k in kbs" :key="k.id" :value="k.id">{{ k.name }}</option>
      </select>
      <span v-else class="muted">{{ kb?.name }}</span>
      <input v-model="keyword" type="search" placeholder="按文档名搜索" aria-label="按文档名搜索" />
      <span class="muted small">{{ kb?.knowledge_count ?? total }} 篇文档</span>
    </header>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div class="body">
      <section class="list">
        <table>
          <thead>
            <tr><th>文档名</th><th>来源</th><th>收录日期</th></tr>
          </thead>
          <tbody>
            <tr v-for="d in docs" :key="d.id" :class="{ current: doc?.id === d.id }" tabindex="0" @click="openDoc(d)" @keydown.enter="openDoc(d)">
              <td>{{ d.title || d.file_name }}</td>
              <td class="muted small">{{ host(d.source) }}</td>
              <td class="muted small">{{ when(d.created_at) }}</td>
            </tr>
          </tbody>
        </table>
        <p v-if="!loading && !docs.length" class="muted">没有找到文档</p>
        <nav class="pager small">
          <button :disabled="page <= 1" @click="page--">上一页</button>
          <span>{{ page }} / {{ pages }}</span>
          <button :disabled="page >= pages" @click="page++">下一页</button>
        </nav>
      </section>
      <section v-if="doc" class="doc">
        <h2>{{ doc.title || doc.file_name }}</h2>
        <p class="small">
          <a v-if="doc.source" :href="doc.source" target="_blank" rel="noopener">{{ doc.source }}</a>
          <span class="muted"> · {{ chunkTotal }} 个段落</span>
        </p>
        <p v-if="chunkError" class="error">{{ chunkError }}</p>
        <ol class="chunks">
          <li v-for="c in chunks" :key="c.id">
            <span class="n muted small">第 {{ c.chunk_index + 1 }} 段</span>
            <div class="text small">{{ c.content }}</div>
          </li>
        </ol>
      </section>
    </div>
  </div>
</template>

<style scoped>
.page {
  height: 100vh;
  display: flex;
  flex-direction: column;
}

.top {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 20px;
  border-bottom: 1px solid var(--line);
}

.top h1 {
  font-size: 16px;
  margin: 0;
}

.top input {
  width: 260px;
}

.back {
  color: var(--muted);
  text-decoration: none;
}

.body {
  flex: 1;
  display: flex;
  min-height: 0;
}

.list {
  flex: 1;
  overflow-y: auto;
  padding: 8px 20px;
}

.doc {
  width: 46%;
  overflow-y: auto;
  border-left: 1px solid var(--line);
  padding: 16px 20px;
}

table {
  width: 100%;
  border-collapse: collapse;
}

th {
  text-align: left;
  font-weight: 500;
  color: var(--muted);
  font-size: 12px;
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
}

td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
}

tbody tr {
  cursor: pointer;
}

tbody tr:hover,
tbody tr.current {
  background: var(--bg-soft);
}

.pager {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 0;
}

.doc h2 {
  font-size: 16px;
  margin: 0 0 4px;
}

.chunks {
  list-style: none;
  padding: 0;
}

.chunks li {
  border-top: 1px solid var(--line);
  padding: 8px 0;
}

.text {
  white-space: pre-wrap;
}

.error {
  color: var(--danger);
  padding: 0 20px;
}
</style>
