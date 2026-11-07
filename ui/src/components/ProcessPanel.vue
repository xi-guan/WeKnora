<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { chunkById } from '@/api/endpoints'
import type { SearchRow } from '@/api/types'
import { matchType, seconds, thousands } from '@/format'
import { citedChunkIds, isDraft, materials, splitAnswer, summarize, type Process } from '@/process/model'
import { processText, searchTitle, toolTitle } from '@/process/text'
import { findQuote, matchQuotes } from '@/render/answer'

export interface Focus {
  chunkId?: string
  chunk?: SearchRow
  quote?: string
}

const props = defineProps<{ process: Process; focus: Focus | null }>()
const emit = defineEmits<{ close: []; back: [] }>()

const sum = computed(() => summarize(props.process))
const mats = computed(() => materials(props.process))
// passages the answer used: a citation tag or a quote found in them
const used = computed(() => {
  const ids = citedChunkIds(props.process.answer)
  const passages = mats.value.flatMap((m) => m.chunks)
  for (const q of matchQuotes(splitAnswer(props.process.answer).body, passages)) if (q.chunk?.chunk_id) ids.add(q.chunk.chunk_id)
  return ids
})

const copied = ref(false)
async function copy() {
  await navigator.clipboard.writeText(processText(props.process))
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}

// passage view
const passage = ref<{ title: string; index?: number; content: string } | null>(null)
const passageError = ref('')
watch(
  () => props.focus,
  async (f) => {
    passage.value = null
    passageError.value = ''
    if (!f) return
    const known = f.chunk ?? mats.value.flatMap((m) => m.chunks).find((c) => c.chunk_id === f.chunkId)
    if (known) {
      passage.value = { title: known.knowledge_title || '', index: known.chunk_index, content: known.content || known.match_snippet || '' }
      return
    }
    if (!f.chunkId) {
      passageError.value = '在交给 AI 的材料里找不到这段原文。'
      return
    }
    try {
      const c = await chunkById(f.chunkId)
      passage.value = { title: '', index: c.chunk_index, content: c.content }
    } catch (e) {
      passageError.value = e instanceof Error ? e.message : String(e)
    }
  },
  { immediate: true },
)

// the passage split around the quote so the quote can be marked without v-html
const pieces = computed(() => {
  const text = passage.value?.content ?? ''
  const at = props.focus?.quote ? findQuote(text, props.focus.quote) : null
  if (!at) return [{ text, mark: false }]
  return [
    { text: text.slice(0, at[0]), mark: false },
    { text: text.slice(at[0], at[1]), mark: true },
    { text: text.slice(at[1]), mark: false },
  ]
})

const scoreWidth = (s?: number) => `${Math.round(Math.max(0, Math.min(1, s ?? 0)) * 100)}%`
</script>

<template>
  <aside class="panel" aria-label="过程">
    <header>
      <template v-if="focus">
        <button class="link" @click="emit('back')">← 返回过程</button>
        <span class="spacer" />
      </template>
      <template v-else>
        <div class="summary small">
          <span>总耗时 {{ seconds(sum.totalMs) || '-' }}</span>
          <span>{{ sum.searches }} 次搜索</span>
          <span>交给 AI {{ sum.passages }} 段</span>
          <span v-if="sum.promptTokens">{{ thousands((sum.promptTokens ?? 0) + (sum.completionTokens ?? 0)) }} token</span>
        </div>
        <button class="small" @click="copy">{{ copied ? '已复制' : '复制为文本' }}</button>
      </template>
      <button class="link close" aria-label="关闭" @click="emit('close')">✕</button>
    </header>

    <section v-if="focus" class="passage">
      <p v-if="passageError" class="muted">{{ passageError }}</p>
      <template v-else-if="passage">
        <h3>{{ passage.title }}<span v-if="passage.index !== undefined" class="muted small"> · 第 {{ passage.index + 1 }} 段</span></h3>
        <div class="text"><template v-for="(x, i) in pieces" :key="i"><mark v-if="x.mark">{{ x.text }}</mark><template v-else>{{ x.text }}</template></template></div>
      </template>
      <p v-else class="muted"><span class="spinner" /> 加载原文</p>
    </section>

    <ol v-else class="timeline">
      <li v-for="(s, i) in process.steps" :key="s.id" :class="['step', s.kind, { auto: s.kind === 'search' && s.origin.by !== 'model' }]">
        <template v-if="s.kind === 'question'">
          <div class="head"><span class="icon">问</span><span class="title">提问</span></div>
          <p class="body">{{ s.text }}</p>
        </template>

        <details v-else-if="s.kind === 'search'">
          <summary class="head">
            <span class="icon">搜</span>
            <span class="title">{{ searchTitle(s) }} <span class="q">"{{ s.query }}"</span></span>
            <span class="tail small">
              <span v-if="s.running" class="spinner" />
              <template v-else>{{ s.error ? '失败' : `${s.count} 条` }} · {{ seconds(s.durationMs) }}</template>
            </span>
          </summary>
          <p v-if="s.error" class="error small">{{ s.error }}</p>
          <p v-else-if="!s.running && !s.results.length" class="muted small body">0 条</p>
          <ol class="results">
            <li v-for="(r, i) in s.results" :key="r.chunk_id ?? i" :class="{ used: !!r.chunk_id && used.has(r.chunk_id) }">
              <div class="row small">
                <span class="rank">{{ i + 1 }}</span>
                <span class="doc">{{ r.knowledge_title }}</span>
                <span class="score" :title="String(r.score ?? '')"><span :style="{ width: scoreWidth(r.score) }" /></span>
                <span class="num">{{ r.score?.toFixed(2) }}</span>
                <span class="type muted">{{ matchType(r.match_type) }}</span>
                <span v-if="r.chunk_id && used.has(r.chunk_id)" class="badge">被引用</span>
              </div>
              <details class="snippet">
                <summary class="small muted">{{ (r.match_snippet || r.content || '').slice(0, 220) }}</summary>
                <div class="full small">{{ r.content }}</div>
              </details>
            </li>
          </ol>
        </details>

        <details v-else-if="s.kind === 'thinking'">
          <summary class="head">
            <span class="icon">想</span>
            <span class="title">{{ isDraft(process.steps, i) ? '回答草稿 (核对前)' : '思考' }}</span>
            <span class="tail small"><span v-if="s.running" class="spinner" /><template v-else>{{ seconds(s.durationMs) }}</template></span>
          </summary>
          <div class="thought mono small">{{ s.text.trim() }}</div>
        </details>

        <details v-else-if="s.kind === 'tool'">
          <summary class="head">
            <span class="icon">具</span>
            <span class="title">{{ toolTitle(s) }}</span>
            <span class="tail small"><span v-if="s.running" class="spinner" /><template v-else>{{ s.error ? '失败' : '' }} {{ seconds(s.durationMs) }}</template></span>
          </summary>
          <pre class="mono small body">{{ JSON.stringify(s.args, null, 2) }}</pre>
          <p v-if="s.error" class="error small">{{ s.error }}</p>
        </details>

        <details v-else-if="s.kind === 'note'">
          <summary class="head"><span class="icon">注</span><span class="title">{{ isDraft(process.steps, i) ? '回答草稿 (核对前)' : '回答前的说明' }}</span></summary>
          <p class="body small">{{ s.text }}</p>
        </details>
      </li>

      <li class="step materials">
        <details :open="process.status !== 'running'">
          <summary class="head">
            <span class="icon">料</span>
            <span class="title">交给 AI 的材料</span>
            <span class="tail small">{{ sum.passages }} 段 · {{ mats.length }} 篇</span>
          </summary>
          <div v-for="m in mats" :key="m.title" class="doc-group">
            <div class="doc-title small">{{ m.title }} <span class="muted">· {{ m.chunks.length }} 段</span></div>
            <details v-for="(c, i) in m.chunks" :key="c.chunk_id ?? i" class="snippet" :class="{ used: !!c.chunk_id && used.has(c.chunk_id) }">
              <summary class="small">
                <span class="muted">第 {{ (c.chunk_index ?? 0) + 1 }} 段</span>
                <span v-if="c.chunk_id && used.has(c.chunk_id)" class="badge">被引用</span>
                {{ (c.content || c.match_snippet || '').slice(0, 160) }}
              </summary>
              <div class="full small">{{ c.content }}</div>
            </details>
          </div>
        </details>
      </li>

      <li class="step answer-step">
        <div class="head">
          <span class="icon">答</span>
          <span class="title">回答</span>
          <span class="tail small">
            <span v-if="process.status === 'running'" class="spinner" />
            <template v-else>{{ seconds(process.answerMs) }}</template>
          </span>
        </div>
      </li>
    </ol>
  </aside>
</template>

<style scoped>
.panel {
  width: 40%;
  min-width: 420px;
  flex: none;
  height: 100vh;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--line);
  background: var(--bg);
}

header {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--line);
}

.summary {
  flex: 1;
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  color: var(--muted);
}

.spacer {
  flex: 1;
}

.close {
  font-size: 16px;
}

.timeline,
.passage {
  flex: 1;
  overflow-y: auto;
  margin: 0;
  padding: 14px 16px 40px;
}

.timeline {
  list-style: none;
}

.step {
  position: relative;
  border: 1px solid var(--line);
  border-radius: var(--radius);
  margin-bottom: 10px;
  padding: 8px 10px;
}

.step.auto {
  border-style: dashed;
  background: var(--bg-soft);
}

.head {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  list-style: none;
}

.head::-webkit-details-marker {
  display: none;
}

.icon {
  flex: none;
  width: 20px;
  height: 20px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  font-size: 11px;
  background: var(--accent-soft);
  color: var(--accent);
}

.title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.q {
  color: var(--muted);
}

.tail {
  flex: none;
  color: var(--faint);
}

.body {
  margin: 6px 0 0 28px;
  white-space: pre-wrap;
}

pre.body {
  overflow-x: auto;
}

.thought {
  margin: 6px 0 0 28px;
  color: var(--muted);
  white-space: pre-wrap;
}

.results {
  list-style: none;
  margin: 8px 0 0;
  padding: 0 0 0 28px;
}

.results > li {
  padding: 6px 0;
  border-top: 1px solid var(--line);
}

.results > li.used .doc,
.snippet.used > summary {
  color: var(--accent);
  font-weight: 600;
}

.row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.rank {
  width: 16px;
  color: var(--faint);
}

.doc {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.score {
  width: 48px;
  height: 4px;
  background: var(--line);
  border-radius: 2px;
  overflow: hidden;
}

.score span {
  display: block;
  height: 100%;
  background: var(--accent);
}

.num {
  width: 30px;
  text-align: right;
  color: var(--muted);
}

.badge {
  font-size: 11px;
  color: var(--accent);
  border: 1px solid var(--accent);
  border-radius: 8px;
  padding: 0 5px;
  font-weight: normal;
}

.snippet {
  margin-top: 4px;
}

.snippet > summary {
  cursor: pointer;
  list-style: none;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.snippet[open] > summary {
  display: none;
}

.full {
  white-space: pre-wrap;
  background: var(--bg-soft);
  border-radius: 4px;
  padding: 6px 8px;
}

.materials {
  border-color: var(--accent);
}

.doc-group {
  margin: 8px 0 0 28px;
}

.doc-title {
  font-weight: 600;
}

.error {
  color: var(--danger);
  margin: 6px 0 0 28px;
}

.passage h3 {
  margin: 0 0 10px;
  font-size: 15px;
}

.passage .text {
  white-space: pre-wrap;
}
</style>
