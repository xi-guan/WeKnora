import { reactive } from 'vue'

import type { AnswerFeedback, AnswerFeedbackInput } from '@/api/answer-feedback'

type ListFn = (sessionId: string) => Promise<{ data?: AnswerFeedback[] } | undefined>
type RateFn = (sessionId: string, messageId: string, input: AnswerFeedbackInput) => Promise<{ data?: AnswerFeedback } | undefined>

// keyed by message id; every answer of a session shares one fetch, so a reload costs one request
const byMessage = reactive(new Map<string, AnswerFeedback>())
const sessionLoads = new Map<string, Promise<void>>()

export function loadSessionFeedback(sessionId: string, list: ListFn): Promise<void> {
  if (!sessionId) return Promise.resolve()
  let load = sessionLoads.get(sessionId)
  if (!load) {
    load = list(sessionId)
      .then((res) => {
        for (const f of res?.data ?? []) byMessage.set(f.message_id, f)
      })
      .catch(() => {
        // the buttons still work without the saved state; try again next time an answer mounts
        sessionLoads.delete(sessionId)
      })
    sessionLoads.set(sessionId, load)
  }
  return load
}

export function feedbackFor(messageId: string): AnswerFeedback | undefined {
  return byMessage.get(messageId)
}

export async function submitFeedback(
  sessionId: string, messageId: string, input: AnswerFeedbackInput, rate: RateFn,
): Promise<AnswerFeedback | undefined> {
  const res = await rate(sessionId, messageId, input)
  if (res?.data) byMessage.set(messageId, res.data)
  return res?.data
}
