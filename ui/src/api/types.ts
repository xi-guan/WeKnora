// Shapes of the backend JSON this UI reads; see API.md. Fields the UI does not use are left out.

export interface Agent {
  id: string
  name: string
  description?: string
  is_builtin?: boolean
  config?: {
    agent_mode?: string
    model_id?: string
    kb_selection_mode?: string
    knowledge_bases?: string[]
  }
}

export interface Session {
  id: string
  title: string
  created_at: string
  updated_at: string
  last_request_state?: { agent_id?: string }
}

export interface TokenUsage {
  prompt_tokens?: number
  completion_tokens?: number
  total_tokens?: number
}

export interface SearchRow {
  result_index?: number
  chunk_id?: string
  chunk_index?: number
  knowledge_id?: string
  knowledge_base_id?: string
  knowledge_title?: string
  score?: number
  match_type?: number
  match_snippet?: string
  content?: string
}

export interface ToolResultData {
  tool_call_id?: string
  tool_name?: string
  success?: boolean
  error?: string
  duration_ms?: number
  display_type?: string
  query?: string
  count?: number
  results?: SearchRow[]
  [key: string]: unknown
}

export interface StreamFrame {
  id?: string
  response_type: string
  content?: string
  done?: boolean
  data?: Record<string, unknown>
}

export interface StoredToolCall {
  id: string
  name: string
  args?: Record<string, unknown>
  result?: { success?: boolean; output?: string; data?: ToolResultData; error?: string }
  duration?: number
}

export interface AgentStep {
  iteration?: number
  thought?: string
  reasoning_content?: string
  tool_calls?: StoredToolCall[]
  timestamp?: string
}

export interface Message {
  id: string
  session_id: string
  request_id?: string
  role: 'user' | 'assistant'
  content: string
  agent_steps?: AgentStep[]
  agent_duration_ms?: number
  usage?: TokenUsage
  is_completed?: boolean
  agent_id?: string
  created_at: string
}

export interface KnowledgeBase {
  id: string
  name: string
  type?: string
  knowledge_count?: number
  chunk_count?: number
}

export interface Knowledge {
  id: string
  knowledge_base_id?: string
  title?: string
  file_name?: string
  source?: string
  // set by the import scripts: the site a document came from and its page there
  metadata?: { source?: string; source_url?: string } | null
  created_at: string
}

export interface Chunk {
  id: string
  chunk_index: number
  content: string
}

export interface AnswerFeedback {
  id: string
  session_id: string
  message_id: string
  agent_id?: string
  rating: number
  comment?: string
  question?: string
  answer?: string
  created_at: string
}
