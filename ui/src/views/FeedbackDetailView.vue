<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { kbFeedbackDetail, listAgents } from '@/api/endpoints'
import type { Turn } from '@/chat/useChat'
import AnswerCard from '@/components/AnswerCard.vue'
import ProcessPanel, { type Focus } from '@/components/ProcessPanel.vue'
import { downvoted, feedbackTime, loadDownvoted } from '@/feedback/downvoted'
import { t } from '@/i18n'
import { fromMessage } from '@/process/model'

const route = useRoute()
const router = useRouter()
const agentNames = shallowRef(new Map<string, string>())
const turn = ref<Turn | null>(null)
// a message key of ours, or the backend's text as sent
const problem = ref<{ key: 'feedback.notFound' | 'feedback.gone' } | { text: string } | null>(null)
const error = computed(() => (!problem.value ? '' : 'key' in problem.value ? t(problem.value.key) : problem.value.text))
const panelOpen = ref(true)
const focus = ref<Focus | null>(null)

const id = computed(() => String(route.params.feedbackId ?? ''))
const rows = computed(() => downvoted.value ?? [])
const index = computed(() => rows.value.findIndex((r) => r.id === id.value))
const row = computed(() => rows.value[index.value])

onMounted(async () => {
  try {
    const [agents] = await Promise.all([listAgents(), downvoted.value ? Promise.resolve() : loadDownvoted()])
    agentNames.value = new Map(agents.map((a) => [a.id, a.name]))
  } catch (e) {
    problem.value = { text: e instanceof Error ? e.message : String(e) }
  }
})

let loads = 0
watch(
  row,
  async (r) => {
    const ticket = ++loads
    turn.value = null
    focus.value = null
    problem.value = null
    if (!r) {
      if (downvoted.value) problem.value = { key: 'feedback.notFound' }
      return
    }
    try {
      const d = await kbFeedbackDetail(r.kbId, r.id)
      if (ticket !== loads) return
      if (!d.message) {
        problem.value = { key: 'feedback.gone' }
        return
      }
      turn.value = { key: d.message.id, process: reactive(fromMessage(r.question ?? '', d.message)), rating: -1 }
    } catch (e) {
      if (ticket === loads) problem.value = { text: e instanceof Error ? e.message : String(e) }
    }
  },
  { immediate: true },
)

const step = (by: number) => {
  const next = rows.value[index.value + by]
  if (next) void router.replace({ name: 'feedback-detail', params: { feedbackId: next.id } })
}

const showProcess = () => {
  focus.value = null
  panelOpen.value = true
}
const showPassage = (f: Focus) => {
  focus.value = f
  panelOpen.value = true
}
</script>

<template>
  <div class="detail-page">
    <main class="main">
      <header class="top">
        <RouterLink class="btn-sm back" :to="{ name: 'feedback' }">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m15 6-6 6 6 6" /></svg>
          {{ t('feedback.title') }}
        </RouterLink>
        <h1 v-if="row">{{ index + 1 }} / {{ rows.length }}</h1>
        <span class="grow" />
        <button class="btn-sm" :disabled="index <= 0" @click="step(-1)">{{ t('feedback.prev') }}</button>
        <button class="btn-sm" :disabled="index < 0 || index >= rows.length - 1" @click="step(1)">{{ t('feedback.next') }}</button>
      </header>
      <div class="scroll">
        <div class="inner">
          <dl v-if="row" class="kvl">
            <dt>{{ t('feedback.rating') }}</dt>
            <dd class="down">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 13V4H4v9zM7 13l4 8a2 2 0 0 0 2-2v-4h5.5a2 2 0 0 0 2-2.3l-1.2-6.5A2 2 0 0 0 17.3 4H7" /></svg>
              {{ t('feedback.down') }}
            </dd>
            <dt>{{ t('feedback.time') }}</dt>
            <dd>{{ feedbackTime(row.created_at) }}</dd>
            <dt>{{ t('feedback.workspace') }}</dt>
            <dd>{{ (row.agent_id && agentNames.get(row.agent_id)) || '' }}</dd>
            <dt>{{ t('feedback.comment') }}</dt>
            <dd :class="{ empty: !row.comment }">{{ row.comment || t('feedback.noComment') }}</dd>
          </dl>
          <p v-if="error" class="error" role="alert">{{ error }}</p>
          <AnswerCard v-else-if="turn" :turn="turn" :active="panelOpen" @process="showProcess" @passage="showPassage" />
          <p v-else class="muted"><span class="spinner" /> {{ t('feedback.loading') }}</p>
        </div>
      </div>
    </main>
    <ProcessPanel v-if="turn && panelOpen" :process="turn.process" :focus="focus" @close="panelOpen = false" @back="focus = null" />
  </div>
</template>

<style scoped>
.detail-page {
  display: flex;
  min-height: 0;
  height: 100vh;
}

.main {
  flex: 1 1 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.top {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 52px;
  padding: 0 24px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

a.btn-sm {
  border: 1px solid var(--line-strong);
  border-radius: var(--radius);
  background: var(--surface);
}

a.btn-sm:hover {
  background: var(--bg);
  color: var(--fg-2);
}

h1 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.grow {
  flex: 1;
}

.scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.inner {
  max-width: 720px;
  margin: 0 auto;
  padding: 24px 32px 32px;
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.kvl {
  display: grid;
  grid-template-columns: 72px minmax(0, 1fr);
  gap: 6px 12px;
  margin: 0;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  font-size: 13px;
}

.kvl dt {
  color: var(--muted);
}

.kvl dd {
  margin: 0;
  color: var(--fg);
  overflow-wrap: anywhere;
}

.kvl dd.down {
  display: flex;
  align-items: center;
  gap: 6px;
}

.kvl dd.empty {
  color: #8a8e94;
}

.error {
  color: var(--danger);
}
</style>
