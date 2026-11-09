import { t } from '@/i18n'
import { api, ApiError, errorText, saveTokens } from './http'
import type { Agent, AnswerFeedback, Chunk, Knowledge, KnowledgeBase, Message, Session } from './types'

interface Data<T> {
  data: T
}
interface Page<T> {
  data: T[]
  total: number
}

export async function login(email: string, password: string): Promise<void> {
  const res = await fetch('/api/v1/auth/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
  if (!res.ok) throw new ApiError(await errorText(res), res.status)
  const body = await res.json()
  if (!body.success || !body.token) throw new ApiError(body.message || t('common.signInFailed'), res.status)
  saveTokens(body.token, body.refresh_token)
}

export const listAgents = async () => (await api<Data<Agent[]>>('/agents')).data

export const suggestedQuestions = async (agentId: string, limit: number) =>
  (
    await api<Data<{ questions: { question: string }[] | null }>>(
      `/agents/${encodeURIComponent(agentId)}/suggested-questions?limit=${limit}`,
    )
  ).data.questions?.map((q) => q.question) ?? []

export const listSessions =(page = 1, pageSize = 50) =>
  api<Page<Session>>(`/sessions?page=${page}&page_size=${pageSize}`)

export const createSession = async () => (await api<Data<Session>>('/sessions', { method: 'POST', json: {} })).data

export const deleteSession = (id: string) => api(`/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' })

export const loadMessages = async (sessionId: string, limit = 50) =>
  (await api<Data<Message[]>>(`/messages/${encodeURIComponent(sessionId)}/load?limit=${limit}`)).data

export const stopAnswer = (sessionId: string, messageId: string) =>
  api(`/sessions/${encodeURIComponent(sessionId)}/stop`, { method: 'POST', json: { message_id: messageId } })

export const rateAnswer = (sessionId: string, messageId: string, rating: 1 | -1, comment = '') =>
  api(`/messages/${encodeURIComponent(sessionId)}/${encodeURIComponent(messageId)}/feedback`, {
    method: 'PUT',
    json: { rating, comment },
  })

export const sessionFeedback = async (sessionId: string) =>
  (await api<Data<AnswerFeedback[]>>(`/messages/${encodeURIComponent(sessionId)}/feedback`)).data

export const listKnowledgeBases = async () => (await api<Data<KnowledgeBase[]>>('/knowledge-bases')).data

export const listKnowledge = (kbId: string, page: number, pageSize: number, keyword = '') => {
  const q = new URLSearchParams({ page: String(page), page_size: String(pageSize) })
  if (keyword) q.set('keyword', keyword)
  return api<Page<Knowledge>>(`/knowledge-bases/${encodeURIComponent(kbId)}/knowledge?${q}`)
}

export const getKnowledge = async (id: string) => (await api<Data<Knowledge>>(`/knowledge/${encodeURIComponent(id)}`)).data

export const listChunks =(knowledgeId: string, page: number, pageSize = 100) =>
  api<Page<Chunk>>(`/chunks/${encodeURIComponent(knowledgeId)}?page=${page}&page_size=${pageSize}`)

export const chunkById = async (id: string) => (await api<Data<Chunk & { knowledge_id: string }>>(`/chunks/by-id/${encodeURIComponent(id)}`)).data

export const kbFeedback = async (kbId: string) =>
  (await api<Data<{ items: AnswerFeedback[] }>>(`/knowledge-bases/${encodeURIComponent(kbId)}/feedback`)).data.items

export const kbFeedbackDetail = async (kbId: string, feedbackId: string) =>
  (
    await api<Data<{ feedback: AnswerFeedback; message: Message | null }>>(
      `/knowledge-bases/${encodeURIComponent(kbId)}/feedback/${encodeURIComponent(feedbackId)}`,
    )
  ).data
