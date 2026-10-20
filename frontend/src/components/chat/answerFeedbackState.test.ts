import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

import { feedbackFor, loadSessionFeedback, submitFeedback } from './answerFeedbackState.ts'

const saved = (messageId: string, rating: 1 | -1) => ({ message_id: messageId, rating }) as any

test('answers of one session share one fetch and show the saved rating after a reload', async () => {
  let calls = 0
  const list = async () => {
    calls++
    return { data: [saved('m-2', -1)] }
  }
  await Promise.all([loadSessionFeedback('s-load', list), loadSessionFeedback('s-load', list)])
  assert.equal(calls, 1)
  assert.equal(feedbackFor('m-2')?.rating, -1)
  assert.equal(feedbackFor('m-unrated'), undefined)
})

test('a failed load is tried again by the next answer', async () => {
  let calls = 0
  const failing = async () => {
    calls++
    throw new Error('offline')
  }
  await loadSessionFeedback('s-retry', failing)
  await loadSessionFeedback('s-retry', failing)
  assert.equal(calls, 2)
})

test('rating an answer updates what every toolbar shows', async () => {
  await submitFeedback('s-rate', 'm-4', { rating: 1 }, async (_s, m, input) => ({ data: saved(m, input.rating) }))
  assert.equal(feedbackFor('m-4')?.rating, 1)
  await submitFeedback('s-rate', 'm-4', { rating: -1, comment: '编的' }, async (_s, m, input) => ({ data: saved(m, input.rating) }))
  assert.equal(feedbackFor('m-4')?.rating, -1)
})

test('both answer toolbars carry the buttons, never in the embedded widget', () => {
  const botmsg = readFileSync(new URL('../../views/chat/components/botmsg.vue', import.meta.url), 'utf8')
  const agent = readFileSync(new URL('../../views/chat/components/AgentStreamDisplay.vue', import.meta.url), 'utf8')
  assert.match(botmsg, /<AnswerFeedback v-if="!embeddedMode"/)
  // the agent toolbar is already hidden in embedded mode
  assert.match(agent, /<AnswerFeedback /)
})

test('the dialog mounts on body, so the answer list does not clip it', () => {
  const dialog = readFileSync(new URL('./AnswerFeedback.vue', import.meta.url), 'utf8')
  assert.match(dialog, /<t-dialog [^>]*attach="body"/)
})
