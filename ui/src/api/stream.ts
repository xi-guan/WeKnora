import { ApiError, authedFetch, errorText } from './http'
import { createSSEParser } from './sse'
import type { StreamFrame } from './types'

// streamFrames reads an event-stream response and hands each frame (heartbeats dropped) to onFrame until the server closes it
export async function streamFrames(
  path: string,
  init: RequestInit & { json?: unknown },
  onFrame: (frame: StreamFrame) => void,
): Promise<void> {
  const res = await authedFetch(path, { ...init, headers: { Accept: 'text/event-stream' } })
  if (!res.ok) throw new ApiError(await errorText(res), res.status)
  if (!res.body) throw new ApiError('empty stream', res.status)
  const parser = createSSEParser((data) => {
    let frame: StreamFrame
    try {
      frame = JSON.parse(data)
    } catch {
      return
    }
    if (frame.response_type !== 'heartbeat') onFrame(frame)
  })
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    parser.push(value)
  }
  parser.end()
}

export function askAgent(sessionId: string, query: string, agentId: string, onFrame: (f: StreamFrame) => void, signal?: AbortSignal) {
  return streamFrames(
    `/agent-chat/${encodeURIComponent(sessionId)}`,
    { method: 'POST', json: { query, agent_id: agentId, agent_enabled: true, channel: 'web' }, signal },
    onFrame,
  )
}

// continueAnswer replays a running or finished answer from its first event
export function continueAnswer(sessionId: string, messageId: string, onFrame: (f: StreamFrame) => void, signal?: AbortSignal) {
  const q = new URLSearchParams({ message_id: messageId })
  return streamFrames(`/sessions/continue-stream/${encodeURIComponent(sessionId)}?${q}`, { signal }, onFrame)
}
