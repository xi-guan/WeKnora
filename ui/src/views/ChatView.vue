<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AnswerCard from '@/components/AnswerCard.vue'
import Composer from '@/components/Composer.vue'
import ProcessPanel, { type Focus } from '@/components/ProcessPanel.vue'
import SessionSidebar from '@/components/SessionSidebar.vue'
import { useChat, type Turn } from '@/chat/useChat'
import { suggestedQuestions } from '@/api/endpoints'

const route = useRoute()
const router = useRouter()
const chat = useChat()
const composer = ref<InstanceType<typeof Composer>>()
const scroller = ref<HTMLElement>()

const panelKey = ref<string | null>(null)
const focus = ref<Focus | null>(null)
const panelTurn = computed(() => chat.turns.value.find((t) => t.key === panelKey.value))

// the session this view was opened with; set before a route change that only reflects a session created here
let ownSession: string | null = null

const routeSession = () => (typeof route.params.sessionId === 'string' ? route.params.sessionId : null)

onMounted(async () => {
  await chat.init()
  await chat.open(routeSession())
  scrollDown()
})

watch(routeSession, async (id) => {
  if (id === ownSession) return
  ownSession = null
  panelKey.value = null
  focus.value = null
  await chat.open(id)
  scrollDown()
})

const onSession = (id: string) => {
  ownSession = id
  void router.replace({ name: 'session', params: { sessionId: id } })
}

function scrollDown() {
  void nextTick(() => scroller.value?.scrollTo({ top: scroller.value.scrollHeight }))
}

// a streaming answer keeps the view at the bottom unless the reader scrolled up
watch(
  () => {
    const p = chat.turns.value.at(-1)?.process
    return p ? `${p.answer.length}:${p.steps.length}:${p.status}` : ''
  },
  () => {
    const el = scroller.value
    if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 120) scrollDown()
  },
)

async function send(text: string) {
  const sending = chat.send(text, onSession)
  scrollDown()
  await sending
}

function showProcess(t: Turn) {
  focus.value = null
  panelKey.value = panelKey.value === t.key && !focus.value ? null : t.key
}

function showPassage(t: Turn, f: Focus) {
  panelKey.value = t.key
  focus.value = f
}

// the agent's suggested questions, set in its config; none configured means none shown
const examples = ref<string[]>([])
watch(
  () => chat.agentId.value,
  async (id) => {
    examples.value = []
    if (!id) return
    examples.value = await suggestedQuestions(id, 4).catch(() => [])
  },
  { immediate: true },
)
</script>

<template>
  <div class="chat">
    <SessionSidebar
      :sessions="chat.sessions.value"
      :current-id="chat.sessionId.value"
      @new="router.push({ name: 'chat' })"
      @open="(id) => router.push({ name: 'session', params: { sessionId: id } })"
    />
    <main>
      <p v-if="chat.loadError.value" class="load-error" role="alert">{{ chat.loadError.value }}</p>
      <div ref="scroller" class="scroller">
        <div class="column">
          <div v-if="!chat.turns.value.length" class="empty">
            <h2>{{ chat.agent.value?.name }}</h2>
            <div v-if="examples.length" class="examples">
              <button v-for="q in examples" :key="q" @click="composer?.fill(q)">{{ q }}</button>
            </div>
          </div>
          <AnswerCard
            v-for="t in chat.turns.value"
            :key="t.key"
            :turn="t"
            :active="t.key === panelKey"
            @process="showProcess(t)"
            @passage="(f) => showPassage(t, f)"
            @rate="(r, c) => chat.rate(t, r, c)"
            @retry="chat.retry(t, onSession)"
          />
        </div>
      </div>
      <div class="column composer-wrap">
        <Composer
          ref="composer"
          :assistants="chat.assistants.value"
          :agent-id="chat.agentId.value"
          :busy="chat.busy.value"
          @pick="chat.pickAgent"
          @send="send"
          @stop="chat.stop"
        />
      </div>
    </main>
    <ProcessPanel
      v-if="panelTurn"
      :process="panelTurn.process"
      :focus="focus"
      @close="panelKey = null"
      @back="focus = null"
    />
  </div>
</template>

<style scoped>
.chat {
  display: flex;
  height: 100vh;
  overflow: hidden;
}

main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.scroller {
  flex: 1;
  overflow-y: auto;
  padding-top: 28px;
}

.column {
  width: 100%;
  max-width: 780px;
  margin: 0 auto;
  padding: 0 24px;
}

.composer-wrap {
  padding-bottom: 18px;
}

.empty {
  text-align: center;
  margin-top: 18vh;
}

.empty h2 {
  font-size: 22px;
  font-weight: 600;
  margin: 0 0 22px;
}

.examples {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.examples button {
  text-align: left;
  padding: 10px 12px;
  color: var(--muted);
}

.load-error {
  margin: 0;
  padding: 8px 16px;
  color: var(--danger);
  background: #fdecea;
}
</style>
