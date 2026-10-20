import { get, patch, put } from '@/utils/request'

export type FeedbackStatus = 'open' | 'fixed' | 'wont_fix'

export const FEEDBACK_ERROR_TYPES = ['no-search', 'caved', 'misread', 'invented', 'retrieval', 'other'] as const

export interface AnswerFeedback {
  id: string
  session_id: string
  message_id: string
  agent_id: string
  knowledge_base_ids: string[]
  rating: 1 | -1
  comment: string
  expected_answer: string
  question: string
  earlier_questions: string[]
  answer: string
  error_type: string
  status: FeedbackStatus
  must_contain: string[]
  must_not_contain: string[]
  regression: boolean
  created_at: string
  updated_at: string
}

export interface AnswerFeedbackInput {
  rating: 1 | -1
  comment?: string
  expected_answer?: string
}

export interface AnswerFeedbackTriage {
  error_type?: string
  status?: FeedbackStatus
  must_contain?: string[]
  must_not_contain?: string[]
  regression?: boolean
}

export interface AnswerFeedbackList {
  items: AnswerFeedback[]
  by_status: Record<string, number>
  by_error_type: Record<string, number>
}

export interface LangfuseModelCall {
  name: string
  start_time?: string
  latency_seconds: number
  input: string
  output: string
}

export interface AnswerFeedbackDetail {
  feedback: AnswerFeedback
  // the rated message with its references and agent steps; null when the chat was deleted
  message: Record<string, any> | null
  history: Array<{ role: string; content: string }>
  model_calls: LangfuseModelCall[]
  langfuse_url?: string
  langfuse_error?: string
}

export function rateAnswer(sessionId: string, messageId: string, input: AnswerFeedbackInput) {
  return put<{ data: AnswerFeedback }>(`/api/v1/messages/${sessionId}/${messageId}/feedback`, input)
}

export function listSessionFeedback(sessionId: string) {
  return get<{ data: AnswerFeedback[] }>(`/api/v1/messages/${sessionId}/feedback`)
}

export function listKnowledgeBaseFeedback(kbId: string) {
  return get<{ data: AnswerFeedbackList }>(`/api/v1/knowledge-bases/${kbId}/feedback`)
}

export function getKnowledgeBaseFeedback(kbId: string, feedbackId: string) {
  return get<{ data: AnswerFeedbackDetail }>(`/api/v1/knowledge-bases/${kbId}/feedback/${feedbackId}`)
}

export function triageFeedback(kbId: string, feedbackId: string, triage: AnswerFeedbackTriage) {
  return patch<{ data: AnswerFeedback }>(`/api/v1/knowledge-bases/${kbId}/feedback/${feedbackId}`, triage)
}
