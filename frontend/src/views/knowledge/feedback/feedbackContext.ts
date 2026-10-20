// Turns a rated message and the Langfuse model calls into what the feedback detail shows.

export interface Passage {
  title: string
  content: string
  score?: number
}

export interface ToolCallView {
  name: string
  // the search WeKnora runs before the model's first turn (agent tool call id `forced_search`)
  forced: boolean
  query: string
  args: string
  output: string
  passages: Passage[]
}

export interface PromptMessage {
  role: string
  content: string
  toolCalls?: string
}

const toPassage = (r: any): Passage => ({
  title: String(r?.knowledge_title ?? r?.title ?? ''),
  content: String(r?.content ?? ''),
  score: typeof r?.score === 'number' ? r.score : undefined,
})

export function toolCallsOf(message: Record<string, any> | null | undefined): ToolCallView[] {
  if (!message) return []
  const calls: ToolCallView[] = []
  const refs = message.knowledge_references
  if (Array.isArray(refs) && refs.length > 0) {
    calls.push({ name: 'knowledge_references', forced: false, query: '', args: '', output: '', passages: refs.map(toPassage) })
  }
  for (const step of message.agent_steps ?? []) {
    for (const call of step?.tool_calls ?? []) {
      const results = call?.result?.data?.results
      calls.push({
        name: String(call?.name ?? ''),
        forced: call?.id === 'forced_search',
        query: typeof call?.args?.query === 'string' ? call.args.query : '',
        args: call?.args ? JSON.stringify(call.args) : '',
        output: String(call?.result?.output ?? call?.result?.error ?? ''),
        passages: Array.isArray(results) ? results.map(toPassage) : [],
      })
    }
  }
  return calls
}

const contentText = (content: unknown): string => {
  if (typeof content === 'string') return content
  if (Array.isArray(content)) {
    return content.map((part: any) => (typeof part?.text === 'string' ? part.text : `[${part?.type ?? 'part'}]`)).join('\n')
  }
  return content == null ? '' : JSON.stringify(content)
}

const toolCallsText = (toolCalls: unknown): string | undefined => {
  if (!Array.isArray(toolCalls) || toolCalls.length === 0) return undefined
  return toolCalls.map((c: any) => `${c?.function?.name ?? '?'}(${c?.function?.arguments ?? ''})`).join('\n')
}

// parseModelInput returns null when the input is not a message list, so the caller shows it raw.
export function parseModelInput(input: string): PromptMessage[] | null {
  let parsed: unknown
  try {
    parsed = JSON.parse(input)
  } catch {
    return null
  }
  if (!Array.isArray(parsed)) return null
  return parsed.map((m: any) => ({
    role: String(m?.role ?? ''),
    content: contentText(m?.content),
    toolCalls: toolCallsText(m?.tool_calls),
  }))
}

export function parseModelOutput(output: string): string {
  let parsed: any
  try {
    parsed = JSON.parse(output)
  } catch {
    return output
  }
  if (parsed == null || typeof parsed !== 'object' || Array.isArray(parsed)) return output
  const calls = toolCallsText(parsed.tool_calls)
  return [contentText(parsed.content), calls].filter(Boolean).join('\n\n')
}
