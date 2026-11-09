<script setup lang="ts">
import { computed, reactive } from 'vue'
import type { SearchRow } from '@/api/types'
import { checkName, clock, matchType, seconds } from '@/format'
import { t } from '@/i18n'
import { isDraft, materials, splitAnswer, timeline, type Item, type Process } from '@/process/model'
import { heading } from '@/process/passage'
import { toolArgs, toolName } from '@/process/text'

const props = defineProps<{ process: Process; used: Set<string> }>()
const emit = defineEmits<{ passage: [chunk: SearchRow] }>()

const items = computed(() => timeline(props.process.steps))
const mats = computed(() => materials(props.process))
const passages = computed(() => mats.value.reduce((n, m) => n + m.chunks.length, 0))
const answerBody = computed(() => splitAnswer(props.process.answer).body)

// cards the reader opened or closed; the rest follow their default
const toggled = reactive<Record<string, boolean>>({})
const firstSearch = computed(() => props.process.steps.find((s) => s.kind === 'search')?.id)
const isOpen = (id: string, fallback = false) => toggled[id] ?? fallback
const toggle = (id: string, fallback = false) => (toggled[id] = !isOpen(id, fallback))

const firstLine = (t: string) => t.trim().split('\n')[0] ?? ''
// a passage's heading and the start of its text, without markdown marks
const gist = (t: string) => {
  const h = heading(t)
  const line = firstLine(h.text).replace(/\*\*|__/g, '')
  return h.title ? `${h.title} · ${line}` : line
}
const plain = (t: string) => t.replace(/(^|\s)#{1,6}\s+/g, '$1').replace(/\*\*|__/g, '')
// a long list of passages starts closed so the timeline stays in view
const matsOpen = computed(() => props.process.status !== 'running' && passages.value <= 8)
const sect = (r: SearchRow) => (r.chunk_index === undefined ? '' : `§${r.chunk_index + 1}`)
const barWidth = (s?: number) => `${Math.round(Math.max(0, Math.min(1, s ?? 0)) * 100)}%`
const isUsed = (r: SearchRow) => !!r.chunk_id && props.used.has(r.chunk_id)
const itemId = (it: Item) => (it.kind === 'checks' ? it.id : it.step.id)
const total = (it: Extract<Item, { kind: 'checks' }>) => it.steps.reduce((n, s) => n + s.count, 0)
const matSub = computed(() =>
  [t('process.passagesN', { n: passages.value }), t('process.docsN', { n: mats.value.length }), t('process.dedup')].join(' · '),
)
</script>

<template>
  <div class="tl">
    <div class="card mat">
      <button class="card-h" :aria-expanded="isOpen('materials', matsOpen)" @click="toggle('materials', matsOpen)">
        <svg class="lead" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12 3 9 5-9 5-9-5z" /><path d="m3 13 9 5 9-5" /></svg>
        <span class="step-t">{{ t('process.mat') }}</span>
        <span class="step-s">{{ passages ? matSub : t('process.matNone') }}</span>
        <svg class="chev" :class="{ up: isOpen('materials', matsOpen) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
      </button>
      <div v-if="passages && isOpen('materials', matsOpen)" class="mat-body">
        <div v-for="m in mats" :key="m.title" class="mg">
          <div class="mg-h">
            <span class="doc">{{ m.title }}</span>
            <span v-if="m.chunks.some(isUsed)" class="badge cited">{{ t('process.cited') }}</span>
            <span class="meta">{{ t('process.passagesN', { n: m.chunks.length }) }}</span>
          </div>
          <button v-for="(c, i) in m.chunks" :key="c.chunk_id ?? i" class="seg" :class="{ used: isUsed(c) }" @click="emit('passage', c)">
            <b>{{ sect(c) }}</b>{{ gist(c.content || c.match_snippet || '') }}
          </button>
        </div>
      </div>
    </div>

    <div class="sec">{{ t('process.timeline', { n: items.length + 1 }) }}</div>

    <div class="rows">
      <div v-for="it in items" :key="itemId(it)" class="row">
        <!-- one answer check run: the system's parallel searches after the answer is written -->
        <template v-if="it.kind === 'checks'">
          <div class="rail">
            <span class="node verify"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z" /><path d="m9 12 2 2 4-4" /></svg></span>
            <span class="line" />
          </div>
          <div class="card verify">
            <button class="card-h" :aria-expanded="isOpen(it.id)" @click="toggle(it.id)">
              <span class="step-t">{{ checkName(it.check) }}</span>
              <span class="badge auto">{{ t('process.auto') }}</span>
              <span class="step-s">{{ t('process.checkSub', { n: it.steps.length, total: total(it) }) }}</span>
              <span class="step-time"><span v-if="it.running" class="spinner" /><template v-else>{{ seconds(it.durationMs) }}</template></span>
              <svg class="chev" :class="{ up: isOpen(it.id) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            </button>
            <div v-if="isOpen(it.id)">
              <div class="meta note">{{ t('process.checkNote') }}</div>
              <div v-for="s in it.steps" :key="s.id" class="check">
                <div class="mono q">"{{ s.query }}"</div>
                <div v-if="s.error" class="err">{{ t('process.failedWith', { error: s.error }) }}</div>
                <div v-else-if="s.running" class="meta"><span class="spinner" /> {{ t('process.searching') }}</div>
                <div v-else-if="!s.results.length" class="meta">{{ t('process.noResults') }}</div>
                <button v-else class="lnk" @click="emit('passage', s.results[0]!)">
                  {{ t('process.topHit', { doc: s.results[0]!.knowledge_title ?? '', sect: sect(s.results[0]!), score: s.results[0]!.score?.toFixed(2) ?? '-' }) }}<template v-if="s.count > 1"> · {{ t('process.resultsTotal', { n: s.count }) }}</template>
                </button>
              </div>
            </div>
          </div>
        </template>

        <template v-else-if="it.step.kind === 'question'">
          <div class="rail">
            <span class="node"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="8" r="4" /><path d="M4 21c1.5-4 4.5-6 8-6s6.5 2 8 6" /></svg></span>
            <span class="line" />
          </div>
          <div class="card">
            <button class="card-h" :aria-expanded="isOpen(it.step.id)" @click="toggle(it.step.id)">
              <span class="step-t">{{ t('process.ask') }}</span>
              <span class="step-s">{{ it.step.text }}</span>
              <span class="step-time">{{ clock(process.startedAt) }}</span>
              <svg class="chev" :class="{ up: isOpen(it.step.id) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            </button>
            <div v-if="isOpen(it.step.id)" class="body">
              <div class="full-q">{{ it.step.text }}</div>
              <div class="meta">{{ t('process.askSub') }}</div>
            </div>
          </div>
        </template>

        <template v-else-if="it.step.kind === 'search'">
          <div class="rail">
            <span class="node search"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="6" /><path d="m20 20-4.5-4.5" /></svg></span>
            <span class="line" />
          </div>
          <div class="card" :class="{ verify: it.step.origin.by === 'check' }">
            <button class="card-h" :aria-expanded="isOpen(it.step.id, it.step.id === firstSearch)" @click="toggle(it.step.id, it.step.id === firstSearch)">
              <span class="step-t">{{ t('process.search') }}</span>
              <span v-if="it.step.origin.by === 'forced'" class="badge auto" :title="t('process.forcedTitle')">{{ t('process.auto') }}</span>
              <span class="step-s"><span class="mono">"{{ it.step.query }}"</span><template v-if="!it.step.running"> · {{ it.step.error ? t('process.failed') : t('process.results', { n: it.step.count }) }}</template></span>
              <span class="step-time"><span v-if="it.step.running" class="spinner" /><template v-else>{{ seconds(it.step.durationMs) }}</template></span>
              <svg class="chev" :class="{ up: isOpen(it.step.id, it.step.id === firstSearch) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            </button>
            <div v-if="isOpen(it.step.id, it.step.id === firstSearch)">
              <div v-if="it.step.error" class="empty err">{{ it.step.error }}</div>
              <div v-else-if="!it.step.running && !it.step.results.length" class="empty">
                <div class="empty-t">{{ t('process.noResults') }}</div>
                <div class="meta">{{ t('process.noResultsNote') }}</div>
              </div>
              <div v-for="(r, i) in it.step.results" :key="r.chunk_id ?? i" class="res" :class="{ cited: isUsed(r) }">
                <span class="rank">{{ i + 1 }}</span>
                <div class="res-main">
                  <div class="res-h">
                    <span class="doc">{{ r.knowledge_title }}</span>
                    <span v-if="isUsed(r)" class="badge cited">{{ t('process.cited') }}</span>
                  </div>
                  <div class="res-h">
                    <span class="bar"><i :style="{ width: barWidth(r.score) }" /></span>
                    <span class="score">{{ r.score?.toFixed(2) }}</span>
                    <span v-if="matchType(r.match_type)" class="badge">{{ matchType(r.match_type) }}</span>
                    <span class="meta">{{ sect(r) }}</span>
                  </div>
                  <p class="snip">{{ plain(r.match_snippet || r.content || '') }}</p>
                  <button class="lnk" @click="emit('passage', r)">{{ t('process.full') }}</button>
                </div>
              </div>
            </div>
          </div>
        </template>

        <template v-else-if="it.step.kind === 'thinking' || it.step.kind === 'note'">
          <div class="rail">
            <span class="node"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M7 12h.01M12 12h.01M17 12h.01" /></svg></span>
            <span class="line" />
          </div>
          <div class="card think">
            <button class="card-h" :aria-expanded="isOpen(it.step.id)" @click="toggle(it.step.id)">
              <span class="step-t">{{ isDraft(process.steps, it.index) ? t('process.draft') : it.step.kind === 'thinking' ? t('process.think') : t('process.preamble') }}</span>
              <span class="step-s mono">{{ firstLine(it.step.text) }}</span>
              <span class="step-time">
                <template v-if="it.step.kind === 'thinking'"><span v-if="it.step.running" class="spinner" /><template v-else>{{ seconds(it.step.durationMs) }}</template></template>
              </span>
              <svg class="chev" :class="{ up: isOpen(it.step.id) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            </button>
            <p v-if="isOpen(it.step.id)" class="thought">{{ it.step.text.trim() }}</p>
          </div>
        </template>

        <template v-else-if="it.step.kind === 'tool'">
          <div class="rail">
            <span class="node"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4h11a3 3 0 0 1 3 3v13H7a3 3 0 0 1-3-3z" /></svg></span>
            <span class="line" />
          </div>
          <div class="card">
            <button class="card-h" :aria-expanded="isOpen(it.step.id)" @click="toggle(it.step.id)">
              <span class="step-t">{{ toolName(it.step) }}</span>
              <span class="step-s mono">{{ it.step.error ? `${t('process.failed')} · ` : '' }}{{ toolArgs(it.step) }}</span>
              <span class="step-time"><span v-if="it.step.running" class="spinner" /><template v-else>{{ seconds(it.step.durationMs) }}</template></span>
              <svg class="chev" :class="{ up: isOpen(it.step.id) }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
            </button>
            <div v-if="isOpen(it.step.id)" class="body">
              <pre class="raw">{{ JSON.stringify(it.step.args, null, 2) }}</pre>
              <div v-if="it.step.error" class="err">{{ it.step.error }}</div>
            </div>
          </div>
        </template>
      </div>

      <div class="row">
        <div class="rail">
          <span class="node answer"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M5 6h14M5 11h14M5 16h9" /></svg></span>
        </div>
        <div class="card">
          <button class="card-h" :aria-expanded="isOpen('answer')" @click="toggle('answer')">
            <span class="step-t">{{ t('process.answer') }}</span>
            <span v-if="process.status === 'running'" class="step-s live">{{ answerBody ? t('process.answerLive') : t('process.waiting') }}</span>
            <span v-else class="step-s">{{ firstLine(plain(answerBody)).replace(/\*/g, '') }}</span>
            <span class="step-time"><span v-if="process.status === 'running'" class="spinner" /><template v-else>{{ seconds(process.answerMs) }}</template></span>
            <svg class="chev" :class="{ up: isOpen('answer') }" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
          </button>
          <div v-if="isOpen('answer')" class="body">
            <div class="meta">{{ t('process.raw') }}</div>
            <pre class="raw">{{ process.answer }}</pre>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.tl {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px 20px 24px;
}

.sec {
  font-size: 12px;
  color: var(--muted);
  letter-spacing: 0.02em;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}

.rows {
  display: flex;
  flex-direction: column;
}

.row {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  column-gap: 10px;
}

.rail {
  display: flex;
  flex-direction: column;
  align-items: center;
}

.node {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--surface);
  border: 1px solid var(--line-strong);
  color: var(--fg-3);
  margin-top: 8px;
  flex: none;
}

.node.search {
  border-color: var(--accent-line);
  color: var(--accent);
}

.node.verify {
  border-style: dashed;
  border-color: #8e9298;
}

.node.answer {
  background: var(--accent);
  border-color: var(--accent);
  color: #fff;
}

.line {
  flex: 1;
  width: 1px;
  background: #dcdcd7;
  min-height: 8px;
}

.card {
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  margin-bottom: 8px;
  overflow: hidden;
  min-width: 0;
}

.card.mat {
  margin-bottom: 6px;
  border-color: var(--line-strong);
}

.card.think {
  background: var(--surface-2);
}

.card.verify {
  border-style: dashed;
  border-color: var(--none-line);
  background: #fbfbfa;
}

.card-h {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 44px;
  padding: 0 12px;
  border: 0;
  border-radius: 0;
  background: transparent;
  text-align: left;
}

.card-h:hover:not(:disabled) {
  background: #f4f4f1;
}

.lead {
  flex: none;
  color: var(--accent);
}

.step-t {
  font-size: 13px;
  font-weight: 500;
  flex: none;
}

.step-s {
  font-size: 12.5px;
  color: var(--icon);
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.step-s .mono,
.step-s.mono {
  font-size: 12px;
}

.step-s.live {
  color: var(--accent-hover);
}

.step-time {
  font-size: 12px;
  color: var(--muted);
  flex: none;
  font-variant-numeric: tabular-nums;
}

.chev {
  flex: none;
  color: #7a7e85;
  transition: transform 0.15s;
}

.chev.up {
  transform: rotate(180deg);
}

.badge {
  display: inline-flex;
  align-items: center;
  height: 20px;
  font-size: 11.5px;
  padding: 0 6px;
  border-radius: 4px;
  border: 1px solid #dcdcd7;
  color: #45494f;
  background: var(--surface);
  white-space: nowrap;
  flex: none;
}

.badge.cited {
  border-color: var(--accent-line);
  background: var(--accent-soft);
  color: var(--accent-hover);
}

.badge.auto {
  border-style: dashed;
  border-color: #8e9298;
  color: var(--fg-3);
  background: transparent;
}

.mat-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 6px 12px 12px;
}

.mg {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mg-h,
.res-h {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.mg-h .meta {
  flex: none;
}

.doc {
  font-size: 13px;
  font-weight: 500;
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.seg {
  display: block;
  width: 100%;
  text-align: left;
  border: 0;
  border-radius: 6px;
  background: #f4f4f1;
  padding: 6px 10px;
  font-size: 12.5px;
  color: var(--fg-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.seg:hover:not(:disabled) {
  background: #ecece8;
  color: var(--fg);
}

.seg b {
  font-family: var(--mono);
  font-weight: 500;
  color: var(--muted);
  margin-right: 6px;
}

.res {
  display: grid;
  grid-template-columns: 22px minmax(0, 1fr);
  column-gap: 8px;
  padding: 10px 12px;
  border-top: 1px solid #ededea;
}

.res.cited {
  background: #f3f7fb;
}

.res-main {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.rank {
  font-family: var(--mono);
  font-size: 12px;
  color: var(--muted);
  padding-top: 1px;
}

.bar {
  display: inline-block;
  width: 56px;
  height: 4px;
  border-radius: 2px;
  background: #e3e3df;
  overflow: hidden;
  flex: none;
}

.bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  border-radius: 2px;
}

.score {
  font-family: var(--mono);
  font-size: 12px;
  color: var(--fg-2);
}

.snip {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--fg-3);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.lnk {
  border: 0;
  background: transparent;
  padding: 0;
  color: var(--accent);
  font-size: 12px;
  text-align: left;
  justify-self: start;
  align-self: flex-start;
}

.lnk:hover:not(:disabled) {
  background: transparent;
  color: var(--accent-hover);
  text-decoration: underline;
}

.empty {
  padding: 10px 12px 12px;
  border-top: 1px solid #ededea;
}

.empty-t {
  font-size: 13px;
  color: var(--fg-2);
}

.note {
  padding: 0 12px 8px;
}

.check {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-top: 1px dashed var(--line-strong);
}

.check .q {
  font-size: 12px;
  color: var(--fg-2);
}

.thought {
  margin: 0;
  padding: 2px 12px 12px;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.65;
  color: #4f535a;
  white-space: pre-wrap;
}

.body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 2px 12px 12px;
}

.full-q {
  font-size: 14px;
}

.raw {
  margin: 0;
  padding: 10px 12px;
  background: var(--bg);
  border-radius: 6px;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.6;
  color: var(--fg-2);
  white-space: pre-wrap;
  overflow-x: auto;
}

.err {
  font-size: 12px;
  color: var(--danger);
}
</style>
