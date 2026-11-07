<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef } from 'vue'
import { kbFeedback, kbFeedbackDetail, listAgents, listKnowledgeBases } from '@/api/endpoints'
import type { AnswerFeedback } from '@/api/types'
import AnswerCard from '@/components/AnswerCard.vue'
import ProcessPanel, { type Focus } from '@/components/ProcessPanel.vue'
import type { Turn } from '@/chat/useChat'
import { when } from '@/format'
import { fromMessage } from '@/process/model'

interface Row extends AnswerFeedback {
  kbId: string
}

const rows = ref<Row[]>([])
const agentNames = shallowRef(new Map<string, string>())
const error = ref('')
const loading = ref(true)

const picked = ref<Row | null>(null)
const turn = ref<Turn | null>(null)
const detailError = ref('')
const focus = ref<Focus | null>(null)

onMounted(async () => {
  try {
    const [kbs, agents] = await Promise.all([listKnowledgeBases(), listAgents()])
    agentNames.value = new Map(agents.map((a) => [a.id, a.name]))
    // a feedback row is listed under every KB the answer searched, so keep one per message
    const seen = new Set<string>()
    const lists = await Promise.all(kbs.map(async (kb) => (await kbFeedback(kb.id).catch(() => [])).map((f) => ({ ...f, kbId: kb.id }))))
    rows.value = lists
      .flat()
      .filter((f) => f.rating === -1 && !seen.has(f.message_id) && seen.add(f.message_id))
      .sort((a, b) => b.created_at.localeCompare(a.created_at))
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
})

async function open(r: Row) {
  picked.value = r
  turn.value = null
  focus.value = null
  detailError.value = ''
  try {
    const d = await kbFeedbackDetail(r.kbId, r.id)
    if (picked.value !== r) return
    if (!d.message) {
      detailError.value = '这条回答已经不在了。'
      return
    }
    turn.value = { key: d.message.id, process: reactive(fromMessage(r.question ?? '', d.message)), rating: -1 }
  } catch (e) {
    detailError.value = e instanceof Error ? e.message : String(e)
  }
}

const agentName = (id?: string) => (id ? agentNames.value.get(id) ?? '' : '')
const panelProcess = computed(() => turn.value?.process)
</script>

<template>
  <div class="page">
    <header class="top">
      <RouterLink to="/" class="back">← 问答</RouterLink>
      <h1>反馈</h1>
      <span class="muted small">{{ rows.length }} 条被踩的回答</span>
    </header>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <div class="body">
      <section class="list">
        <p v-if="loading" class="muted"><span class="spinner" /> 加载中</p>
        <p v-else-if="!rows.length" class="muted">还没有被踩的回答</p>
        <button v-for="r in rows" :key="r.id" class="row" :class="{ current: picked?.id === r.id }" @click="open(r)">
          <span class="q">{{ r.question }}</span>
          <span class="muted small">{{ when(r.created_at) }} · {{ agentName(r.agent_id) }}</span>
          <span v-if="r.comment" class="comment small">{{ r.comment }}</span>
        </button>
      </section>
      <section v-if="picked" class="detail">
        <p v-if="detailError" class="error">{{ detailError }}</p>
        <AnswerCard v-else-if="turn" :turn="turn" :active="true" @process="focus = null" @passage="(f) => (focus = f)" />
        <p v-else class="muted"><span class="spinner" /> 加载中</p>
      </section>
      <ProcessPanel v-if="panelProcess" :process="panelProcess" :focus="focus" @close="picked = null" @back="focus = null" />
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
  width: 320px;
  flex: none;
  overflow-y: auto;
  border-right: 1px solid var(--line);
  padding: 8px;
}

.row {
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  border: none;
  text-align: left;
  padding: 8px;
}

.row:hover,
.row.current {
  background: var(--bg-soft);
}

.comment {
  color: var(--warn);
}

.detail {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
  padding: 20px 24px;
}

.error {
  color: var(--danger);
  padding: 0 20px;
}
</style>
