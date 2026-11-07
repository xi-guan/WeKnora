# Backend API the UI uses

Checked against `p10/v0.9.0` on 2026-11-07. Paths are under `/api/v1`. Every call sends `Authorization: Bearer <token>`; errors are `{success:false, error:{code, message}}` or `{error:"..."}`.

## Auth
- `POST /auth/login {email, password}` → `{success, token (24 h), refresh_token (7 d), user, active_tenant}`; email only
- `POST /auth/refresh {refreshToken}` → `{access_token, refresh_token}`; the refresh token rotates, so two refreshes at once break one of them

## Agents and sessions
- `GET /agents` → `{data: CustomAgent[]}` with built-ins; `config.agent_mode` (`quick-answer` | `smart-reasoning`), `config.model_id`, `config.knowledge_bases`, `config.kb_selection_mode`
- `POST /sessions {}` → `{data: Session}`; sessions hold no agent, the agent comes with each question
- `GET /sessions?page&page_size` → `{data: [{id, title, updated_at, last_request_state?: {agent_id}}], total}`
- `DELETE /sessions/:id`

## Asking
- `POST /agent-chat/:session_id {query, agent_id, agent_enabled: true, channel: "web"}` → SSE, frames `data: StreamResponse`
- `POST /sessions/:sid/stop {message_id}`; `GET /sessions/continue-stream/:sid?message_id=` replays from the start

StreamResponse: `{id (request id, same on every frame), response_type, content, done, data}`
- `heartbeat` every 10 s, nothing else in it
- `agent_query`: `data.assistant_message_id`
- `thinking`, `answer`: deltas, append `content` per `data.event_id`; the closing frame has `done`, `data.duration_ms`; `answer` `data.replace` replaces that segment
- `tool_call`: `data.{tool_call_id, tool_name, arguments}`, up to 3 frames per call, dedupe by `tool_call_id`
- `tool_result`: `data.{tool_call_id, tool_name, success, error, duration_ms, display_type}`; search_knowledge adds `query`, `count`, `results[]` of `{result_index, chunk_id, chunk_index, knowledge_id, knowledge_title, score, match_type (0 vector, 1 keyword, 2 nearby, 4 parent), match_snippet, content}`
- `complete`: `data.{total_duration_ms, total_steps, final_content, usage: {prompt_tokens, completion_tokens, total_tokens}}`
- `error` (fatal when no `data.tool_name`), `stop`, `session_title {title}`
- the fork's own searches: `tool_call_id` `forced_search_N` (first search), `quote_check_N`, `grounding_check_N`, `number_check_N`, `answer_check_N`
- while a check may still replace the answer, the draft streams as `thinking`; the checked answer then comes as one `answer` chunk

## Answer text
- citations `<kb doc="…" chunk_id="…" kb_id="…" />` (HTML-escaped), `<web url="…" title="…" />`; 「」 are plain text
- the quote check appends `\n\n> ⚠ 原文核对\n> - …` (same in `complete.final_content` and the stored message); cut there and show it as the warning

## History
- `GET /messages/:sid/load?limit=20[&before_time=]` → oldest first; assistant: `content`, `agent_steps[]`, `agent_duration_ms`, `usage`, `is_completed`
- `agent_steps[]`: `{reasoning_content, thought, tool_calls: [{id, name, args, result: {success, data}, duration}]}`; no thinking duration is stored

## Feedback
- `PUT /messages/:sid/:msgId/feedback {rating: 1 | -1, comment?}`; `GET /messages/:sid/feedback` → mine for a session
- `GET /knowledge-bases/:id/feedback` → `{data: {items}}`, both ratings, filter `rating === -1` here; `GET …/feedback/:fid` → `{feedback, message}`

## Knowledge
- `GET /knowledge-bases` → `{data: [{id, name, knowledge_count, chunk_count}]}`
- `GET /knowledge-bases/:id/knowledge?page&page_size&keyword` → `{data: [{id, title, file_name, source, created_at}], total}`
- `GET /chunks/:knowledge_id?page&page_size` (max 100) → `{data: [{id, chunk_index, content}], total}`; `GET /chunks/by-id/:id`
