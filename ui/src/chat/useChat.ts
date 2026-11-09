import { computed, reactive, ref } from 'vue'
import { createSession, loadMessages, rateAnswer, sessionFeedback, stopAnswer } from '@/api/endpoints'
import { askAgent, continueAnswer } from '@/api/stream'
import type { StreamFrame } from '@/api/types'
import { loadDownvoted } from '@/feedback/downvoted'
import { t } from '@/i18n'
import { applyFrame, fromMessage, newProcess, type Process } from '@/process/model'
import { agentId, assistants, loadAssistants, pickAgent, refreshSessions, runningSession, sessions } from './sessions'

export interface Turn {
  key: string
  process: Process
  rating?: 1 | -1
}

// fetch rejects with a TypeError worded per browser when the server cannot be reached at all
const unreachable = (e: unknown) => e instanceof TypeError && /fetch|network|load failed/i.test(e.message)
const errText = (e: unknown) => (unreachable(e) ? t('chat.unreachable') : e instanceof Error ? e.message : String(e))

export function useChat() {
  const sessionId = ref<string | null>(null)
  const turns = ref<Turn[]>([])
  const loadError = ref('')
  let controller: AbortController | null = null
  let opening = 0

  const busy = computed(() => turns.value.some((t) => t.process.status === 'running'))
  const agent = computed(() => assistants.value.find((a) => a.id === agentId.value))

  async function init() {
    try {
      await loadAssistants()
      await refreshSessions()
    } catch (e) {
      loadError.value = errText(e)
    }
  }

  // follow fills a process from a stream until it closes; a close without complete or stop counts as an interruption
  async function follow(p: Process, run: (onFrame: (f: StreamFrame) => void, signal: AbortSignal) => Promise<void>) {
    controller?.abort()
    const c = new AbortController()
    controller = c
    runningSession.value = sessionId.value
    try {
      await run((f) => applyFrame(p, f), c.signal)
      if (p.status === 'running') {
        p.status = 'error'
        p.error = t('chat.interrupted')
      }
    } catch (e) {
      if (c.signal.aborted) {
        if (p.status === 'running') p.status = 'stopped'
      } else {
        p.status = 'error'
        p.error = errText(e)
      }
    } finally {
      if (controller === c) {
        controller = null
        runningSession.value = null
      }
    }
  }

  async function open(id: string | null) {
    const ticket = ++opening
    controller?.abort()
    sessionId.value = id
    turns.value = []
    if (!id) return
    try {
      const [messages, feedback] = await Promise.all([loadMessages(id), sessionFeedback(id).catch(() => [])])
      if (ticket !== opening) return
      const ratings = new Map(feedback.map((f) => [f.message_id, f.rating as 1 | -1]))
      const out: Turn[] = []
      messages.forEach((m, i) => {
        if (m.role !== 'assistant') return
        const prev = messages[i - 1]
        const question = prev?.role === 'user' ? prev.content : ''
        out.push({ key: m.id, process: reactive(fromMessage(question, m)), rating: ratings.get(m.id) })
      })
      turns.value = out
      const lastAgent = sessions.value.find((s) => s.id === id)?.last_request_state?.agent_id
      if (lastAgent && assistants.value.some((a) => a.id === lastAgent)) pickAgent(lastAgent)
      // an answer still running elsewhere: replay it from its first event
      const last = turns.value.at(-1)
      if (last && last.process.status === 'running' && last.process.assistantMessageId) {
        const question = (last.process.steps[0] as { text: string }).text
        const live = reactive(newProcess(question))
        const messageId = last.process.assistantMessageId
        last.process = live
        void follow(live, (onFrame, signal) => continueAnswer(id, messageId, onFrame, signal))
      }
    } catch (e) {
      if (ticket === opening) loadError.value = errText(e)
    }
  }

  // send asks the current assistant; the first question of a new chat creates the session and reports it via onSession
  async function send(question: string, onSession: (id: string) => void) {
    const q = question.trim()
    if (!q || busy.value || !agentId.value) return
    let sid = sessionId.value
    const p = reactive(newProcess(q))
    turns.value.push({ key: `live-${Date.now()}`, process: p })
    if (!sid) {
      try {
        const s = await createSession()
        sid = s.id
        sessionId.value = sid
        opening++
        onSession(sid)
      } catch (e) {
        p.status = 'error'
        p.error = errText(e)
        return
      }
    }
    const target = sid
    await follow(p, (onFrame, signal) => askAgent(target, q, agentId.value, onFrame, signal))
    refreshSessions().catch(() => {})
  }

  async function stop() {
    const t = turns.value.findLast((x) => x.process.status === 'running')
    if (!t) return
    const id = t.process.assistantMessageId
    if (sessionId.value && id) await stopAnswer(sessionId.value, id).catch(() => {})
    controller?.abort()
    t.process.status = 'stopped'
  }

  async function retry(t: Turn, onSession: (id: string) => void) {
    turns.value = turns.value.filter((x) => x !== t)
    await send((t.process.steps[0] as { text: string }).text, onSession)
  }

  async function rate(t: Turn, rating: 1 | -1, comment = '') {
    const id = t.process.assistantMessageId
    if (!sessionId.value || !id) return
    await rateAnswer(sessionId.value, id, rating, comment)
    t.rating = rating
    loadDownvoted().catch(() => {})
  }

  return { agent, agentId, sessions, sessionId, turns, busy, loadError, init, open, send, stop, retry, rate }
}
