<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { SearchRow } from '@/api/types'
import type { Turn } from '@/chat/useChat'
import { checkName, seconds, thousands } from '@/format'
import { t } from '@/i18n'
import { isDraft, materials, splitAnswer } from '@/process/model'
import { matchQuotes, renderAnswer } from '@/render/answer'
import { parseNotes } from '@/render/notes'
import { sanitize } from '@/render/sanitize'

const props = defineProps<{ turn: Turn; active: boolean }>()
const emit = defineEmits<{
  process: []
  passage: [p: { chunkId?: string; chunk?: SearchRow; quote?: string }]
  rate: [rating: 1 | -1, comment: string]
  retry: []
  stop: []
}>()

const p = computed(() => props.turn.process)
const running = computed(() => p.value.status === 'running')
const question = computed(() => (p.value.steps[0]?.kind === 'question' ? p.value.steps[0].text : ''))
const parts = computed(() => splitAnswer(p.value.answer))
const notes = computed(() => parseNotes(parts.value.warnings))
const mats = computed(() => materials(p.value))
const passages = computed(() => mats.value.flatMap((m) => m.chunks))
const quotes = computed(() => matchQuotes(parts.value.body, passages.value))
const rendered = computed(() =>
  renderAnswer(parts.value.body, {
    quotes: quotes.value.map((q) =>
      q.chunk
        ? { tip: t('chat.quoteTip', { doc: q.chunk.knowledge_title ?? '', n: (q.chunk.chunk_index ?? 0) + 1 }) }
        : { tip: t('chat.quoteMissing'), missing: true },
    ),
    marks: notes.value.unquoted.previews.map((pv) => pv.replace(/…$/, '')),
  }),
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

const searches = computed(() => p.value.steps.filter((s) => s.kind === 'search').length)
const thinks = computed(() => p.value.steps.filter((s, i) => s.kind === 'thinking' && !isDraft(p.value.steps, i)).length)

// nothing reached the model, so the answer can only say the knowledge base lacks it
const noAnswer = computed(() => p.value.status === 'done' && !mats.value.length && !!parts.value.body.trim())

// what the agent is doing now, above a streaming answer
const doing = computed(() => {
  const s = p.value.steps.findLast((x) => 'running' in x && x.running)
  if (s?.kind === 'search')
    return s.origin.by === 'check' ? t('chat.doingCheck', { name: checkName(s.origin.check), q: s.query }) : t('chat.doingSearch', { q: s.query })
  if (s?.kind === 'thinking') return t('chat.doingThink')
  if (s?.kind === 'tool') return t('chat.doingTool', { name: s.name })
  return p.value.answer ? t('chat.doingWrite') : t('chat.doingPrepare')
})

// a clock for the elapsed time while the answer streams
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
watch(
  running,
  (r) => {
    clearInterval(timer)
    if (r) timer = setInterval(() => (now.value = Date.now()), 1000)
  },
  { immediate: true },
)
onBeforeUnmount(() => clearInterval(timer))
const elapsed = computed(() => (p.value.startedAt ? Math.max(0, now.value - p.value.startedAt) : undefined))

const warnTitle = computed(() => {
  const n = notes.value
  if (n.noQuotes) return t('chat.noQuotes')
  const out: string[] = []
  if (n.unquoted.count) out.push(t('chat.unquoted', { n: n.unquoted.count }))
  if (n.missing.length) out.push(t('chat.missing', { n: n.missing.length }))
  return out.join(' · ') || n.other[0] || ''
})
const warnItems = computed(() => notes.value.unquoted.previews.length + notes.value.missing.length + notes.value.other.length)
const warnOpen = ref(false)
const lit = ref<string | null>(null)

const body = ref<HTMLElement>()
// a source tag under the pointer lights all its quotes; a quote under the pointer lights only its tag
const hoverDoc = ref<string | null>(null)
const quoteDoc = ref<string | null>(null)

// v-html replaces the nodes, so classes on quotes and markers are set again after each render
watch([hoverDoc, lit, html], () =>
  nextTick(() => {
    body.value?.querySelectorAll<HTMLElement>('.quote').forEach((el) => {
      const q = quotes.value[Number(el.dataset.quote)]
      el.classList.toggle('hl', (!!hoverDoc.value && q?.chunk?.knowledge_title === hoverDoc.value) || lit.value === `q${el.dataset.quote}`)
    })
    body.value?.querySelectorAll<HTMLElement>('.mk').forEach((el) => el.classList.toggle('on', lit.value === `m${el.dataset.mark}`))
  }),
)

function reveal(selector: string, key: string) {
  lit.value = key
  body.value?.querySelector(selector)?.scrollIntoView({ block: 'center', behavior: 'smooth' })
}

const goMark = (k: number) => reveal(`.mk[data-mark="${k}"]`, `m${k}`)

function goQuote(text: string) {
  const i = quotes.value.findIndex((q) => q.quote === text)
  if (i !== -1) reveal(`.quote[data-quote="${i}"]`, `q${i}`)
}

function activate(el: HTMLElement) {
  const quote = el.closest<HTMLElement>('.quote')
  if (quote) {
    const q = quotes.value[Number(quote.dataset.quote)]
    if (q) emit('passage', { chunk: q.chunk, quote: q.quote })
    return true
  }
  const mark = el.closest<HTMLElement>('.mk')
  if (mark) {
    warnOpen.value = true
    lit.value = `m${mark.dataset.mark}`
    return true
  }
  const cite = el.closest<HTMLElement>('span.cite')
  if (cite?.dataset.chunkId) {
    emit('passage', { chunkId: cite.dataset.chunkId })
    return true
  }
  return false
}

const onClick = (e: MouseEvent) => activate(e.target as HTMLElement)

function onKey(e: KeyboardEvent) {
  if ((e.key === 'Enter' || e.key === ' ') && (e.target as HTMLElement).matches('.quote') && activate(e.target as HTMLElement)) e.preventDefault()
}

function onOver(e: MouseEvent) {
  const el = (e.target as HTMLElement).closest<HTMLElement>('.quote')
  quoteDoc.value = el ? quotes.value[Number(el.dataset.quote)]?.chunk?.knowledge_title ?? null : null
}

const downOpen = ref(false)
const comment = ref('')

function submitDown() {
  emit('rate', -1, comment.value.trim())
  downOpen.value = false
}
</script>

<template>
  <div class="turn">
    <div class="question">{{ question }}</div>
    <article class="answer" :aria-label="noAnswer ? t('chat.answerNone') : t('chat.answer')" :aria-busy="running">
      <div v-if="running" class="doing" aria-live="polite"><span class="spinner" aria-hidden="true" />{{ doing }}</div>
      <div v-if="parts.body" :class="{ none: noAnswer }">
        <div v-if="noAnswer" class="none-head">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M8 12h8" /></svg>
          {{ t('chat.notInKb') }}
        </div>
        <!-- sanitized in render/sanitize.ts -->
        <div
          ref="body"
          class="markdown text"
          :class="{ streaming: running }"
          @click="onClick"
          @keydown="onKey"
          @mouseover="onOver"
          @mouseleave="quoteDoc = null"
          v-html="html"
        />
      </div>

      <div v-if="running" class="row">
        <span class="meta num">
          {{ t('chat.elapsed', { t: seconds(elapsed) }) }} · {{ t('chat.searchesN', { n: searches }) }} · {{ t('chat.thinksN', { n: thinks }) }}
        </span>
        <span class="spacer" />
        <button class="btn-sm" @click="emit('stop')">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="6" width="12" height="12" rx="2" /></svg>
          {{ t('chat.stop') }}
        </button>
      </div>

      <div v-if="sources.length && !running" class="row wrap">
        <span class="meta">{{ t('chat.sources') }}</span>
        <button
          v-for="s in sources"
          :key="s.title"
          class="tag"
          :class="{ hl: hoverDoc === s.title || quoteDoc === s.title }"
          @click="emit('passage', { chunkId: s.chunkId, chunk: s.chunk })"
          @mouseenter="hoverDoc = s.title"
          @mouseleave="hoverDoc = null"
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M6 3h8l4 4v14H6z" /><path d="M14 3v4h4" /></svg>
          {{ s.title }}
        </button>
      </div>

      <div v-if="warnTitle && !running" class="warn">
        <button class="warn-head" :aria-expanded="warnItems ? warnOpen : undefined" :disabled="!warnItems" @click="warnOpen = !warnOpen">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4 2.5 20h19z" /><path d="M12 10v4M12 17h.01" /></svg>
          <span class="warn-title">{{ warnTitle }}</span>
          <span class="warn-sub">· {{ t('chat.autoCheck') }}{{ warnItems ? ` · ${t('chat.clickToJump')}` : `, ${t('chat.cannotCheck')}` }}</span>
          <span class="spacer" />
          <template v-if="warnItems">
            <span>{{ warnOpen ? t('chat.hide') : t('chat.show') }}</span>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" :class="{ flip: warnOpen }"><path d="m6 9 6 6 6-6" /></svg>
          </template>
        </button>
        <div v-if="warnOpen && warnItems" class="warn-list">
          <button v-for="(pv, k) in notes.unquoted.previews" :key="`m${k}`" class="wi" :class="{ on: lit === `m${k}` }" @click="goMark(k)">
            <span class="wn">{{ k + 1 }}</span>
            <span>{{ pv.replace(/\*\*|__/g, '') }}</span>
            <span class="chk">{{ t('chat.noQuoteItem') }}</span>
          </button>
          <p v-if="notes.unquoted.count > notes.unquoted.previews.length" class="wi-more">
            {{ t('chat.moreUnlisted', { n: notes.unquoted.count - notes.unquoted.previews.length }) }}
          </p>
          <button v-for="q in notes.missing" :key="`q${q}`" class="wi" @click="goQuote(q)">
            <span class="wn">!</span>
            <span>「{{ q }}」</span>
            <span class="chk">{{ t('chat.notFoundItem') }}</span>
          </button>
          <p v-for="o in notes.other" :key="o" class="wi-more">{{ o }}</p>
        </div>
      </div>

      <div v-if="p.status === 'error'" class="err" role="alert">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 8v5M12 16h.01" /></svg>
        <div class="err-text">
          <div class="err-title">{{ t('chat.errTitle') }}</div>
          <div>{{ p.error }}</div>
          <div v-if="p.requestId" class="mono small">{{ t('chat.requestId', { id: p.requestId }) }}</div>
        </div>
        <button class="primary retry" @click="emit('retry')">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 11a8 8 0 1 0-2.3 5.7" /><path d="M20 4v7h-7" /></svg>
          {{ t('chat.retry') }}
        </button>
      </div>
      <p v-if="p.status === 'stopped'" class="meta">{{ t('chat.stopped') }}</p>

      <div v-if="!running" class="row wrap">
        <template v-if="p.status !== 'error'">
          <span v-if="p.totalMs" class="meta num">{{ seconds(p.totalMs) }}</span>
          <span v-if="p.totalMs" class="dot">·</span>
          <span class="meta num">{{ t('chat.searchesN', { n: searches }) }}</span>
          <span class="dot">·</span>
          <span class="meta num">{{ t('chat.thinksN', { n: thinks }) }}</span>
        </template>
        <template v-if="p.usage?.prompt_tokens">
          <span class="dot">·</span>
          <span class="meta num">{{ t('chat.tokens', { i: thousands(p.usage.prompt_tokens), o: thousands(p.usage.completion_tokens) }) }}</span>
        </template>
        <span class="spacer" />
        <template v-if="p.assistantMessageId">
          <button class="iconbtn" :class="{ on: turn.rating === 1 }" :aria-label="t('chat.up')" :title="t('chat.up')" :aria-pressed="turn.rating === 1" @click="emit('rate', 1, '')">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 11v9H4v-9zM7 11l4-8a2 2 0 0 1 2 2v4h5.5a2 2 0 0 1 2 2.3l-1.2 6.5a2 2 0 0 1-2 1.7H7" /></svg>
          </button>
          <button class="iconbtn" :class="{ on: turn.rating === -1 }" :aria-label="t('chat.down')" :title="t('chat.down')" :aria-pressed="turn.rating === -1" :aria-expanded="downOpen" @click="downOpen = !downOpen">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 13V4H4v9zM7 13l4 8a2 2 0 0 0 2-2v-4h5.5a2 2 0 0 0 2-2.3l-1.2-6.5A2 2 0 0 0 17.3 4H7" /></svg>
          </button>
        </template>
        <button class="btn-sm" :class="{ on: active }" :aria-pressed="active" @click="emit('process')">
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2" /><path d="M14 4v16" /></svg>
          {{ t('chat.viewProcess') }}
        </button>
      </div>
      <form v-if="downOpen" class="down" @submit.prevent="submitDown">
        <input v-model="comment" :placeholder="t('chat.commentPh')" :aria-label="t('chat.comment')" />
        <button type="submit" class="btn-sm">{{ t('chat.submit') }}</button>
      </form>
    </article>
  </div>
</template>

<style scoped>
.turn {
  display: flex;
  flex-direction: column;
  gap: 28px;
}

.question {
  align-self: flex-end;
  max-width: 80%;
  background: var(--hover-soft);
  border-radius: 12px;
  padding: 10px 14px;
  font-size: 15px;
  white-space: pre-wrap;
}

.answer {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.doing {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13.5px;
  color: var(--muted);
}

.text {
  font-size: 15px;
  line-height: 1.7;
}

.text.streaming > :deep(:last-child)::after {
  content: '';
  display: inline-block;
  width: 7px;
  height: 1.1em;
  margin-left: 2px;
  vertical-align: -0.15em;
  background: var(--accent);
  animation: blink 1s steps(2) infinite;
}

@keyframes blink {
  50% {
    opacity: 0;
  }
}

.none {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 2px 0 2px 16px;
  border-left: 3px solid var(--none-line);
}

.none .text {
  color: var(--fg-3);
}

.none-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 500;
  color: #4f535a;
}

.text :deep(.quote) {
  position: relative;
}

.text :deep(.quote.hl) {
  background: var(--accent-soft-2);
}

.text :deep(.quote.missing) {
  background: none;
  box-shadow: none;
  text-decoration: underline dashed #b8901a;
  text-underline-offset: 5px;
}

/* the dark tooltip of the design: document · § · click to see the source */
.text :deep(.quote[data-tip]:hover)::after,
.text :deep(.quote[data-tip]:focus-visible)::after {
  content: attr(data-tip);
  position: absolute;
  left: 0;
  bottom: calc(100% + 8px);
  white-space: nowrap;
  background: var(--fg);
  color: var(--bg);
  font-size: 12px;
  line-height: 1.45;
  padding: 7px 10px;
  border-radius: 6px;
  z-index: 5;
  box-shadow: 0 4px 12px rgb(0 0 0 / 12%);
  pointer-events: none;
}

.text :deep(.mk),
.wn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 17px;
  height: 17px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: var(--warn-chip);
  color: var(--warn-ink);
  font-family: var(--mono);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
}

.text :deep(.mk) {
  vertical-align: super;
  margin-left: 3px;
  cursor: pointer;
}

.text :deep(.mk:hover),
.text :deep(.mk.on) {
  background: #e9cf6e;
}

.text :deep(.mk.on) {
  box-shadow: 0 0 0 3px #f9e7ae;
}

.row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.row.wrap {
  flex-wrap: wrap;
}

.spacer {
  flex: 1;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  margin: 0;
}

.dot {
  color: var(--faint);
  font-size: 12px;
}

.tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--line);
  background: var(--surface);
  font-size: 12.5px;
  color: var(--fg-2);
}

.tag:hover:not(:disabled),
.tag.hl {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent-hover);
}

.warn {
  border: 1px solid var(--warn-line);
  background: var(--warn-bg);
  border-radius: 8px;
  color: var(--warn);
}

.warn-head {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 40px;
  padding: 0 12px;
  border: 0;
  background: transparent;
  text-align: left;
  color: var(--warn);
  font-size: 13px;
}

.warn-head:hover:not(:disabled) {
  background: transparent;
}

.warn-head:disabled {
  opacity: 1;
}

.warn-title {
  font-weight: 500;
  flex: none;
}

.warn-sub {
  color: #6e5410;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.flip {
  transform: rotate(180deg);
}

.warn-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 0 6px 8px;
}

.wi {
  display: grid;
  grid-template-columns: 18px minmax(0, 1fr) auto;
  column-gap: 10px;
  align-items: baseline;
  width: 100%;
  padding: 7px 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  text-align: left;
  color: #3d2e00;
  font-size: 13px;
}

.wi:hover:not(:disabled) {
  background: #faedc0;
}

.wi.on {
  background: #f7e3a0;
}

.chk {
  font-size: 12px;
  color: var(--warn);
  white-space: nowrap;
}

.wi-more {
  margin: 0;
  padding: 4px 8px 0 36px;
  font-size: 12px;
  color: #6e5410;
}

.err {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 16px;
  border: 1px solid var(--danger-line);
  background: var(--danger-bg);
  border-radius: 10px;
  color: var(--danger-ink);
}

.err > svg {
  flex: none;
  margin-top: 2px;
}

.err-text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
  min-width: 0;
  font-size: 13px;
  color: var(--danger);
  overflow-wrap: anywhere;
}

.err-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--danger-ink);
}

.retry {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 14px;
  border-radius: 8px;
  font-size: 13px;
  flex: none;
}

.iconbtn.on {
  color: var(--accent);
  background: var(--accent-soft);
}

.down {
  display: flex;
  gap: 8px;
}

.down input {
  flex: 1;
}
</style>
