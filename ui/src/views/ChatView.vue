<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AnswerCard from '@/components/AnswerCard.vue'
import Composer from '@/components/Composer.vue'
import ProcessPanel, { type Focus } from '@/components/ProcessPanel.vue'
import { useChat, type Turn } from '@/chat/useChat'
import { suggestedQuestions } from '@/api/endpoints'
import { t } from '@/i18n'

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
  if (id && id === ownSession) return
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

const title = computed(() => {
  const s = chat.sessions.value.find((x) => x.id === chat.sessionId.value)
  const first = chat.turns.value[0]?.process
  return s?.title || first?.title || (first?.steps[0]?.kind === 'question' ? first.steps[0].text : '') || t('common.newChat')
})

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
    <main>
      <p v-if="chat.loadError.value" class="load-error" role="alert">{{ chat.loadError.value }}</p>
      <div v-if="!chat.turns.value.length" class="empty">
        <div class="empty-col">
          <div class="hello">
            <h1>{{ chat.agent.value?.name }}</h1>
            <p v-if="chat.agent.value?.description">{{ chat.agent.value.description }}</p>
          </div>
          <Composer
            ref="composer"
            :agent-id="chat.agentId.value"
            :busy="chat.busy.value"
            :placeholder="t('chat.askPh')"
            :rows="3"
            @send="send"
          />
          <div v-if="examples.length" class="examples">
            <div class="examples-label">{{ t('chat.examples') }}</div>
            <div class="examples-grid">
              <button v-for="q in examples" :key="q" class="ex" @click="composer?.fill(q)">
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6" /></svg>
                {{ q }}
              </button>
            </div>
          </div>
        </div>
      </div>
      <template v-else>
        <header class="head">
          <h1>{{ title }}</h1>
          <span class="meta">{{ chat.agent.value?.name }}</span>
        </header>
        <div ref="scroller" class="scroller">
          <div class="column turns">
            <AnswerCard
              v-for="t in chat.turns.value"
              :key="t.key"
              :turn="t"
              :active="t.key === panelKey"
              @process="showProcess(t)"
              @passage="(f) => showPassage(t, f)"
              @rate="(r, c) => chat.rate(t, r, c)"
              @retry="chat.retry(t, onSession)"
              @stop="chat.stop"
            />
          </div>
        </div>
        <div class="composer-wrap">
          <div class="column">
            <Composer
              ref="composer"
              :agent-id="chat.agentId.value"
              :busy="chat.busy.value"
              :placeholder="t('chat.followPh')"
              @send="send"
            />
          </div>
        </div>
      </template>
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
  min-height: 0;
}

.head {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 52px;
  padding: 0 24px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

.head h1 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.meta {
  font-size: 12.5px;
  color: var(--muted);
  white-space: nowrap;
}

.scroller {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.column {
  width: 100%;
  max-width: 720px;
  margin: 0 auto;
}

.turns {
  padding: 32px 32px 24px;
  display: flex;
  flex-direction: column;
  gap: 28px;
}

.composer-wrap {
  flex: none;
  padding: 12px 32px 24px;
}

.empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px 32px;
  overflow: auto;
}

.empty-col {
  width: 100%;
  max-width: 720px;
  display: flex;
  flex-direction: column;
  gap: 28px;
}

.hello {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  text-align: center;
}

.hello h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.01em;
}

.hello p {
  margin: 0;
  font-size: 13.5px;
  color: var(--muted);
}

.examples {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.examples-label {
  font-size: 12px;
  color: var(--muted);
}

.examples-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.ex {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
  color: var(--fg-2);
  font-size: 14px;
  line-height: 1.5;
  min-height: 44px;
  text-align: left;
}

.ex:hover:not(:disabled) {
  border-color: var(--accent-line);
  background: #fafcfe;
  color: var(--fg);
}

.ex svg {
  flex: none;
  margin-top: 3px;
  color: #7a7e85;
}

.load-error {
  margin: 0;
  padding: 8px 16px;
  color: var(--danger);
  background: var(--danger-bg);
}
</style>
