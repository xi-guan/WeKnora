<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { SearchRow } from '@/api/types'
import PassageView from '@/components/process/PassageView.vue'
import Timeline from '@/components/process/Timeline.vue'
import { seconds, thousands } from '@/format'
import { t, type Key } from '@/i18n'
import { citedChunkIds, materials, splitAnswer, summarize, timeSplit, type Process } from '@/process/model'
import { originParts, processText } from '@/process/text'
import { matchQuotes } from '@/render/answer'

export interface Focus {
  chunkId?: string
  chunk?: SearchRow
  quote?: string
}

const props = defineProps<{ process: Process; focus: Focus | null }>()
const emit = defineEmits<{ close: []; back: [] }>()

const running = computed(() => props.process.status === 'running')

// a running answer's clock ticks once a second
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
watch(
  running,
  (r) => {
    clearInterval(timer)
    timer = r ? setInterval(() => (now.value = Date.now()), 1000) : undefined
    now.value = Date.now()
  },
  { immediate: true },
)
onBeforeUnmount(() => clearInterval(timer))

const sum = computed(() => summarize(props.process))
const time = computed(() => timeSplit(props.process, now.value))
// passages the answer used: a citation tag or a quote found in them
const used = computed(() => {
  const ids = citedChunkIds(props.process.answer)
  const passages = materials(props.process).flatMap((m) => m.chunks)
  for (const q of matchQuotes(splitAnswer(props.process.answer).body, passages)) if (q.chunk?.chunk_id) ids.add(q.chunk.chunk_id)
  return ids
})

const origin = computed(() => {
  const parts = originParts(sum.value.byOrigin)
  return parts.length > 1 ? parts.join(' + ') : ''
})

const tokens = computed(() => {
  const { promptTokens: i, completionTokens: o } = sum.value
  return i === undefined && o === undefined ? null : { total: (i ?? 0) + (o ?? 0), i: i ?? 0, o: o ?? 0 }
})

// bar parts in the board's order; a part without a stored duration is left out and falls into the outside-steps part
const bar = computed(() => {
  const s = time.value
  return [
    { key: 'think', label: t('process.tThink'), ms: s.thinkMs },
    { key: 'search', label: t('process.tSearch'), ms: s.searchMs },
    { key: 'gen', label: t('process.tGen'), ms: s.answerMs },
    { key: 'out', label: t('process.tOut'), ms: s.otherMs },
  ].filter((x): x is { key: string; label: string; ms: number } => x.ms !== undefined && (x.ms > 0 || x.key === 'out'))
})
// what the outside-steps part also holds because history kept no duration for it
const missing = computed<Key | null>(() => {
  const think = time.value.thinkMs === undefined
  const gen = time.value.answerMs === undefined && !running.value
  return think && gen ? 'process.outMissingBoth' : think ? 'process.outMissingThink' : gen ? 'process.outMissingGen' : null
})
const barLabel = computed(() =>
  t(running.value ? 'process.barLabelLive' : 'process.barLabel', { parts: bar.value.map((x) => `${x.label} ${seconds(x.ms)}`).join(', ') }),
)

const copied = ref(false)
async function copy() {
  await navigator.clipboard.writeText(processText(props.process))
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}

// a passage opened from inside the panel; the parent's focus wins whenever it changes
const local = ref<Focus | null>(null)
watch(
  () => props.focus,
  () => (local.value = null),
)
const shown = computed(() => local.value ?? props.focus)
const scroller = ref<HTMLElement>()
let kept = 0
function openPassage(chunk: SearchRow) {
  kept = scroller.value?.scrollTop ?? 0
  local.value = { chunk }
}
function back() {
  if (!local.value) return emit('back')
  local.value = null
  // the timeline remounts, so put the reader back where they were
  requestAnimationFrame(() => scroller.value?.scrollTo({ top: kept }))
}
</script>

<template>
  <aside class="panel" :aria-label="t('process.panel')">
    <PassageView v-if="shown" :process="process" :focus="shown" :used="used" @back="back" @close="emit('close')" />
    <template v-else>
      <div class="head">
        <h2>{{ t('process.panel') }}</h2>
        <span class="q">{{ (process.steps[0] as { text?: string })?.text }}</span>
        <span v-if="running" class="pill">{{ t('process.running') }}</span>
        <span class="spacer" />
        <button class="btn-sm" @click="copy">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V5a2 2 0 0 1 2-2h8" /></svg>
          {{ copied ? t('process.copied') : t('process.copy') }}
        </button>
        <button class="iconbtn" :aria-label="t('process.closePanel')" @click="emit('close')">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
        </button>
      </div>

      <div ref="scroller" class="scroll">
        <div class="sum">
          <div class="kvs">
            <div class="kv"><b>{{ seconds(time.totalMs) || '-' }}</b><span>{{ running ? t('process.elapsed') : t('process.total') }}</span></div>
            <div class="kv"><b>{{ sum.searches }}</b><span>{{ t('process.searches', { n: sum.searches }) }}</span><em v-if="origin">{{ origin }}</em></div>
            <div class="kv"><b>{{ sum.passages }}</b><span>{{ t('process.toAi', { n: sum.passages }) }}</span></div>
            <div class="kv">
              <b>{{ tokens ? thousands(tokens.total) : '—' }}</b><span>{{ t('process.tokens') }}</span>
              <em v-if="tokens">{{ t('process.tokSub', { i: thousands(tokens.i), o: thousands(tokens.o) }) }}</em>
            </div>
          </div>
          <div v-if="time.totalMs > 0" class="timing">
            <div class="bar" role="img" :aria-label="barLabel">
              <span v-for="x in bar" :key="x.key" :class="x.key" :style="{ flex: `${x.ms} 0 0%` }" />
            </div>
            <div class="legend">
              <span v-for="x in bar" :key="x.key" class="lg" :title="x.key === 'out' ? t('process.tOutTitle') : undefined">
                <i :class="x.key" />{{ x.label }} {{ seconds(x.ms) }}<template v-if="x.key === 'out'"> · {{ missing ? t(missing) : t('process.tOutSub') }}</template>
              </span>
              <span v-if="running" class="lg live">{{ t('process.running') }}</span>
            </div>
          </div>
        </div>

        <Timeline :process="process" :used="used" @passage="openPassage" />
      </div>
    </template>
  </aside>
</template>

<style scoped>
.panel {
  width: 40%;
  min-width: 440px;
  max-width: 640px;
  flex: none;
  height: 100vh;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--line);
  background: var(--surface);
}

.head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 56px;
  flex: none;
  padding: 0 12px 0 20px;
  border-bottom: 1px solid var(--line);
}

h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  flex: none;
}

.q {
  font-size: 12.5px;
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  min-width: 0;
}

.pill {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 8px;
  border-radius: 11px;
  background: var(--accent-soft);
  color: var(--accent-hover);
  font-size: 12px;
  flex: none;
}

.spacer {
  flex: 1;
}

.btn-sm,
.iconbtn {
  flex: none;
}

.scroll {
  flex: 1;
  overflow-y: auto;
}

.sum {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px 20px 14px;
  border-bottom: 1px solid #ededea;
  background: var(--surface-2);
}

.kvs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 22px;
}

.kv {
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.kv b {
  font-size: 14px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.kv span {
  font-size: 12px;
  color: var(--muted);
}

.kv em {
  font-style: normal;
  font-size: 12px;
  color: #6a6e75;
}

.timing {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.bar {
  display: flex;
  gap: 2px;
  height: 8px;
  border-radius: 4px;
  overflow: hidden;
}

.bar span {
  min-width: 4px;
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  font-size: 12px;
  color: #45494f;
  font-variant-numeric: tabular-nums;
}

.lg {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.lg i {
  display: inline-block;
  width: 9px;
  height: 9px;
  border-radius: 2px;
  flex: none;
}

.lg.live {
  color: var(--accent-hover);
}

.think {
  background: #6a6e75;
}

.search {
  background: var(--accent);
}

.gen {
  background: var(--accent-line);
}

.out {
  background: repeating-linear-gradient(135deg, #c9cbc6 0 3px, #ededea 3px 6px);
}
</style>
