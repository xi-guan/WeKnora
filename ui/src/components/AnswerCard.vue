<script setup lang="ts">
import { computed, ref } from 'vue'
import type { SearchRow } from '@/api/types'
import type { Turn } from '@/chat/useChat'
import { checkName, seconds, thousands } from '@/format'
import { materials, splitAnswer } from '@/process/model'
import { matchQuotes, renderAnswer } from '@/render/answer'
import { sanitize } from '@/render/sanitize'

const props = defineProps<{ turn: Turn; active: boolean }>()
const emit = defineEmits<{
  process: []
  passage: [p: { chunkId?: string; chunk?: SearchRow; quote?: string }]
  rate: [rating: 1 | -1, comment: string]
  retry: []
}>()

const p = computed(() => props.turn.process)
const question = computed(() => (p.value.steps[0]?.kind === 'question' ? p.value.steps[0].text : ''))
const parts = computed(() => splitAnswer(p.value.answer))
const passages = computed(() => materials(p.value).flatMap((m) => m.chunks))
const quotes = computed(() => matchQuotes(parts.value.body, passages.value))
const rendered = computed(() =>
  renderAnswer(
    parts.value.body,
    quotes.value.map((q) => q.chunk?.knowledge_title || '在交给 AI 的材料里找不到这段原文'),
  ),
)
const html = computed(() => sanitize(rendered.value.html))

// documents the answer points to, by citation tag or by a quote found in a passage
const sources = computed(() => {
  const docs = new Map<string, { title: string; chunkId?: string; chunk?: SearchRow }>()
  for (const c of rendered.value.citations) if (c.doc && !docs.has(c.doc)) docs.set(c.doc, { title: c.doc, chunkId: c.chunkId })
  for (const q of quotes.value) {
    const t = q.chunk?.knowledge_title
    if (t && !docs.has(t)) docs.set(t, { title: t, chunk: q.chunk })
  }
  return [...docs.values()]
})

// the grey line above a streaming answer: what the agent is doing now
const current = computed(() => {
  if (p.value.status !== 'running') return ''
  const s = p.value.steps.findLast((x) => 'running' in x && x.running)
  if (s?.kind === 'search') return s.origin.by === 'check' ? `正在${checkName(s.origin.check)}: ${s.query}` : `正在搜索: ${s.query}`
  if (s?.kind === 'thinking') return '正在思考'
  if (s?.kind === 'tool') return `正在调用 ${s.name}`
  return p.value.answer ? '' : '正在准备'
})

const showWarnings = ref(false)
const downOpen = ref(false)
const comment = ref('')

function onClick(e: MouseEvent) {
  const el = e.target as HTMLElement
  const quote = el.closest<HTMLElement>('.quote')
  if (quote) {
    const q = quotes.value[Number(quote.dataset.quote)]
    if (q) emit('passage', { chunk: q.chunk, quote: q.quote })
    return
  }
  const cite = el.closest<HTMLElement>('span.cite')
  if (cite?.dataset.chunkId) emit('passage', { chunkId: cite.dataset.chunkId })
}

function submitDown() {
  emit('rate', -1, comment.value.trim())
  downOpen.value = false
}
</script>

<template>
  <article class="turn">
    <div class="question">{{ question }}</div>
    <div class="answer" :class="{ active }">
      <p v-if="current" class="current muted small"><span class="spinner" /> {{ current }}</p>
      <!-- sanitized in render/sanitize.ts -->
      <div v-if="parts.body" class="markdown" @click="onClick" v-html="html" />
      <div v-if="parts.warnings.length" class="warning small">
        <button class="link" :aria-expanded="showWarnings" @click="showWarnings = !showWarnings">
          ⚠ {{ parts.warnings[0] }}<template v-if="parts.warnings.length > 1"> 等 {{ parts.warnings.length }} 条</template>
        </button>
        <ul v-if="showWarnings">
          <li v-for="w in parts.warnings" :key="w">{{ w }}</li>
        </ul>
      </div>
      <div v-if="sources.length" class="sources">
        <button
          v-for="s in sources"
          :key="s.title"
          class="source small"
          @click="emit('passage', { chunkId: s.chunkId, chunk: s.chunk })"
        >
          {{ s.title }}
        </button>
      </div>
      <p v-if="p.status === 'error'" class="error small" role="alert">
        {{ p.error }} <button class="link" @click="emit('retry')">重试</button>
      </p>
      <p v-if="p.status === 'stopped'" class="muted small">已停止</p>
      <footer v-if="p.status !== 'running'" class="meta small">
        <span v-if="p.totalMs">用时 {{ seconds(p.totalMs) }}</span>
        <span v-if="p.rounds">{{ p.rounds }} 步</span>
        <span v-if="p.usage?.prompt_tokens">输入 {{ thousands(p.usage.prompt_tokens) }} / 输出 {{ thousands(p.usage.completion_tokens) }} token</span>
        <span class="spacer" />
        <template v-if="p.assistantMessageId">
          <button class="link" :class="{ on: turn.rating === 1 }" :aria-pressed="turn.rating === 1" @click="emit('rate', 1, '')">赞</button>
          <button class="link" :class="{ on: turn.rating === -1 }" :aria-pressed="turn.rating === -1" @click="downOpen = !downOpen">踩</button>
        </template>
        <button class="link" @click="emit('process')">查看过程</button>
      </footer>
      <form v-if="downOpen" class="down" @submit.prevent="submitDown">
        <input v-model="comment" placeholder="哪里不对 (可以不填)" aria-label="意见" />
        <button type="submit">提交</button>
      </form>
    </div>
  </article>
</template>

<style scoped>
.turn {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin-bottom: 28px;
}

.question {
  align-self: flex-end;
  max-width: 80%;
  background: var(--bg-soft);
  border-radius: 10px;
  padding: 8px 12px;
  white-space: pre-wrap;
}

.answer {
  border-left: 2px solid transparent;
  padding-left: 12px;
}

.answer.active {
  border-left-color: var(--accent);
}

.current {
  margin: 0 0 6px;
}

.warning {
  margin-top: 10px;
  background: var(--warn-bg);
  border: 1px solid var(--warn-line);
  border-radius: var(--radius);
  padding: 6px 10px;
  color: var(--warn);
}

.warning .link {
  color: var(--warn);
  text-align: left;
}

.warning ul {
  margin: 6px 0 0;
  padding-left: 18px;
}

.sources {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.source {
  border-radius: 12px;
  padding: 1px 10px;
  color: var(--muted);
  background: var(--bg-soft);
  border-color: transparent;
}

.error {
  color: var(--danger);
}

.meta {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-top: 10px;
  color: var(--faint);
}

.spacer {
  flex: 1;
}

.meta .on {
  color: var(--accent);
  font-weight: 600;
}

.down {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}

.down input {
  flex: 1;
}
</style>
