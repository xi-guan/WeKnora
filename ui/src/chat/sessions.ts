import { ref, shallowRef } from 'vue'
import { listAgents, listSessions } from '@/api/endpoints'
import type { Agent, Session } from '@/api/types'

// shared by the nav and the chat page
export const sessions = ref<Session[]>([])

// the session whose answer is streaming in this tab
export const runningSession = ref<string | null>(null)

export const AGENT_KEY = 'ui_agent'

// the chosen workspace (an agent); the nav lists only its sessions
export const agentId = ref(localStorage.getItem(AGENT_KEY) || '')

export const assistants = shallowRef<Agent[]>([])

// an assistant is an agent with its own knowledge bases; the built-in ones search every KB
export function assistantsOf(agents: Agent[]): Agent[] {
  const own = agents.filter((a) => !a.is_builtin && a.config?.kb_selection_mode === 'selected' && a.config.knowledge_bases?.length)
  return own.length ? own : agents.filter((a) => a.id === 'builtin-smart-reasoning')
}

export function pickAgent(id: string) {
  agentId.value = id
  localStorage.setItem(AGENT_KEY, id)
}

let loading: Promise<void> | undefined

// loadAssistants fetches the workspaces once per page load and keeps the chosen one valid
export function loadAssistants(): Promise<void> {
  loading ??= listAgents().then(
    (list) => {
      assistants.value = assistantsOf(list)
      if (!assistants.value.some((a) => a.id === agentId.value) && assistants.value[0]) pickAgent(assistants.value[0].id)
    },
    (e) => {
      loading = undefined
      throw e
    },
  )
  return loading
}

export async function refreshSessions() {
  sessions.value = (await listSessions()).data
}
