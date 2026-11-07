# Upstream v0.9.0 review (2026-11-07)

Base: `p9/rebuild` = upstream `9114e4e4` + 14 fork commits; v0.9.0 (2026-10-29) adds 534 non-merge commits. The three read-only reviews below were copied from `/tmp/weknora-v090-*.md`.

Checked by hand afterwards:
- `recordCall` clash: v0.9.0 `internal/agent/suspend.go:187` vs fork `internal/agent/fork_hooks.go:148`, both methods on `AgentEngine`
- v0.9.0 prompts use `chunk://N` / `doc://N` handles; `ask_user` is on 3 built-in agents in `config/builtin_agents.yaml`; Quick Answer adds `<subset shown=… candidates=…>`
- ParadeDB image `v0.22.6-pg17` → `v0.25.11-pg17` in both compose files
- dry-run cherry-picks onto HEAD (`git merge-tree --merge-base`): `735eeb1f2` (PDF numeric rows) and `0bd6cde12` (dedup keeps distinct numbers) apply clean; `97d7f0ad7` (vector hits kept when keyword search fails) conflicts in 3 files

# WeKnora v0.9.0 vs fork (p9/rebuild + uncommitted KeywordReserve): overlap, coverage, collisions

Date: 2026-11-07. Base `9114e4e4`, upstream tag `v0.9.0` (534 non-merge commits), fork = `p9/rebuild` HEAD.
Method: read code on both sides (`git show v0.9.0:<path>`, `git diff 9114e4e4..v0.9.0`, `git diff 9114e4e4 HEAD`),
dry-run merge `git merge-tree --write-tree --name-only v0.9.0 HEAD` (tree `f3d27b784`, conflict hunks read from that tree),
and a dry-run `git apply --cached --check` of the uncommitted patch against v0.9.0 in a throwaway index (`GIT_INDEX_FILE=/tmp/weknora-v090.idx`).
Nothing in the repo was modified.

Verdict scale: **drop** (upstream covers it) / **partly covered** / **still needed** / **collides** (textual or semantic merge work).

## Summary table

| # | Fork piece | Upstream | Verdict | Conf. |
|---|---|---|---|---|
| 1a | repeated-call guard `fork_hooks.go:121-166`, hooks `act.go` | 4aefbe64c #4334; 383d26535 #4250 (`suspend.go:187 recordCall`) | still needed + **collides (compile error, not flagged by git)** | high |
| 1b | near-budget tool stop / `toolsEndedMessage` `fork_hooks.go:40-66` | 8277a259b, f319acf78 #4629 | still needed | high |
| 1c | held answer `held_answer.go`, `observe.go:469/491`, `engine.go:797/1025` | 966d841d1 #4438 `holdCollaborationAnswer` | partly overlapping pattern, still needed; collides in engine.go/observe.go | high |
| 1d | answer checks (quote/grounding/number/answered) `fork_hooks.go:69` | none | still needed | high |
| 1e | forced search `forced_search.go:50`, `engine.go:402` | none; but 383d26535 Resume rebuilds messages | still needed; new semantic risk via ask_user/suspend | medium |
| 2 | KeywordReserve (uncommitted) | a77d83fe0 #4300, 97d7f0ad7 #4459, 9110cb2da #4502, de616ed4b | still needed; 1 file needs manual re-apply (comment drift) | high |
| 3 | CLI `chat --agent`, `session ask --kb` | none (CLI files untouched) | still needed, merges clean | high |
| 4 | answer feedback | none (no rating feature); d2bc0df6a #3916 zh-TW | still needed; zh-TW locale parity test breaks | high |
| 5 | builtin_agents.yaml | dacb9c264 #4822; #4302/#4250 `ask_user` | still needed (partly covered for wiki fixer / skill installer); collides 1 hunk | high |
| 6 | hidden integrations/vendors | Seafile #3616, Cohere/Pinecone/TEI rerank | still needed; merges clean; 1 new unfiltered route | high |
| 7a | Input-field.vue agent = model + KBs | a131efa5e #4314, d2dbf7209 #4154 | still needed; collides (3 hunks) + embedded-mode semantic fix | high |
| 7b | finalAnswer.ts prefix rule | d7c836e65 #4267 | still needed; collides (re-add 1 line) | high |

---

## 1. Agent engine fork code

### 1a. Repeated-call guard (`internal/agent/fork_hooks.go:121-166`, hooks in `act.go`)
- Upstream 4aefbe64c (#4334 "stop repeated failed tool calls") counts identical calls **that failed**; a success resets the counter; after 3 failures it injects a "switch strategy" message. It never blocks a call. The fork guard blocks an identical call that **already succeeded** in this turn (the q046 case: 18 identical successful searches). Not covered by upstream; the two are complementary (a blocked call returns as a failure, so upstream's notice fires after the 3rd blocked repeat; harmless).
- **Compile collision, invisible to git:** 383d26535 (#4250 HITL broker) adds `func (e *AgentEngine) recordCall(i int, call types.ToolCall)` at `v0.9.0:internal/agent/suspend.go:187`. The fork has `func (e *AgentEngine) recordCall(key string, round int, success bool)` at `fork_hooks.go:148`. act.go auto-merges; the merged act.go calls both `e.recordCall(i, ...)` (lines 322/339/346/437) and `e.recordCall(key, round, toolSuccess)` (line 671) → "method redeclared". Fix: rename the fork method (e.g. `rememberKBCall`) at its definition and its 1 call site. Verified in merge tree `f3d27b784`.
- Verdict: still needed; collides (rename required). Confidence high.

### 1b. Near-budget tool stop, `toolsEndedMessage`, `dropCallsPastBudget` (`fork_hooks.go:40-66`; `engine.go:783/830`; `think.go:275` ToolChoice)
- Upstream still has no tool_choice "none" before the limit. A run that hits max iterations still goes `handleMaxIterations` → `streamFinalAnswerToEventBus` (finalize.go); none of the fork checks run there.
- 8277a259b only sets `Thinking: new(false)` in that final-synthesis call; f319acf78 (#4629) adds context compaction/retry there and returns an error on overflow. Neither replaces the fork's "stop tools two rounds early so the agent loop (and its checks) produces the answer".
- `toolsEndedMessage` is still word-for-word upstream's final-synthesis notice.
- Minor: upstream's new empty-reply retry notice says "Tools and waiting remain available", which contradicts tool_choice none in the last 2 rounds. Harmless.
- Verdict: still needed. Confidence high.

### 1c. Held answer vs `holdCollaborationAnswer` (966d841d1 #4438)
- Same pattern (hold the streamed answer, emit once), different trigger: upstream holds only when `collaboration.PendingAnswer` is true. A collaboration link is attached only when there is an operation identity (the WeKnora assistant) or the run is a delegated child (`agent_collaboration.go attach`); builtin-smart-reasoning never sets it.
- Upstream's emitAnswer returns early on `holdCollaborationAnswer`, before the fork's draft/heldLead logic; auto-merged order is correct.
- 3d76b486e (#4780 discard failed stream drafts) sends `Replace` only when `answerStreamed`; a held draft goes out as a thought so `answerStreamed` stays false. A failed held attempt leaves a stale thought block and the retry opens a new thinkingID; the final answer is not duplicated (sendHeldAnswer sends the full `verdict.finalAnswer`). Cosmetic. Confidence medium.
- Verdict: partly overlapping, still needed; collides textually (see conflict resolution). Confidence high.

### 1d. Answer checks (`runAnswerChecks` fork_hooks.go:69; answer_check.go:27; grounding_check.go:95; number_check.go:46; quote_check.go:100, footer quote_check.go:182)
- No upstream answer-grounding feature in the range.
- The hook point survives: inside the loop-end `canContinue` block, after `drainSteerMessages` + new `injectBackground`, before upstream's new collaboration `BeforeFinish` block.
- The search-result format parsed by `fullChunkRE` / `passageBlockRE` is unchanged (v0.9.0 `modelcontext/model_output.go:641`).
- Signatures the fork calls (Execute, ModelToolResultForTool, SearchKnowledgeInput, kbToolNames) still exist; `executeToolCallsParallel` now also returns `*PromptSuspension`, the fork ignores it, which compiles.
- The final-synthesis path (max iterations) still bypasses the checks, same as before; 1b keeps runs out of it.
- Verdict: still needed. Confidence high.

### 1e. Forced search (`forced_search.go:50`, `engine.go:402`), letterCount/dropEmptyQuotes (`observe.go:429/444/519`, finishStalledTurn)
- Nothing upstream pre-searches. b3fa2d9c4 (#4589) and 7298da67a (#4681) only add `model_context_window_exceeded` to the length finish reasons (no effect with oMLX). 2e8b3aa72 (#4472 page buttons) runs after `dropCallsPastBudget`, so page-button calls are also dropped in the last rounds; only relevant to the assistant's page tools.
- **New risk (ba253bcba #4490 / 383d26535 #4250):** `prompt_suspend_enabled` defaults to on (`v0.9.0:internal/config/config.go:56,72-73`; env `WEKNORA_AGENT_PROMPT_SUSPEND`) and `ask_user` is added to builtin-smart-reasoning's `allowed_tools` (687b17870 #4302 / 383d26535). When a run suspends, Resume (`resume.go:78-138`) rebuilds messages from a snapshot: the `<forced_search>` block appended to the user message is lost, the forced-search step is replayed as a fake assistant tool call (the thing the fork avoided because it breaks signed reasoning), and `forkTurn`/`forkGuards` reset (repeat memory gone, checks can run again). Decide whether smart-reasoning keeps `ask_user` (ties to the item 5 yaml conflict) or set `WEKNORA_AGENT_PROMPT_SUSPEND=false`.
- Verdict: still needed; semantic risk if ask_user stays. Confidence medium.

### Other upstream agent commits checked
Compaction, steering, stall timeout, protocol guard, DSML tool-call parsing: none touch fork hook sites.

### Conflict resolution for engine.go / observe.go
- **engine.go hunk 1** (merge tree ~931, round start, after `drainSteerMessages`): upstream added collaboration `Poll` + `PendingAnswer` → `holdCollaborationAnswer`, `guards.childAnswerRevised` → `tools = nil`, and `injectBackground` (e28c68cf5 #4579). Keep all of it, then put `e.endToolsNearBudget(state, guards, messagesPtr)` after `injectBackground` so the tools-ended message is the last before the call.
- **engine.go hunk 2** (~1278-1344, finish path): upstream added the collaboration checkpoint / `BeforeFinish` block and `if e.holdCollaborationAnswer … Emit(verdict.finalAnswer)`. Keep it; call `e.releaseCheckedAnswer(...)` right before `state.FinalAnswer = verdict.finalAnswer`, i.e. after BeforeFinish (that block can still turn the round into an intermediate answer; releasing earlier would send a held answer as final). Upstream's `buttonsRan` thought clearing and `closeAnswerStream` follow unchanged.
- **observe.go** (1 hunk, ~476): `if response.Content != "" && !e.holdCollaborationAnswer && !e.holdAnswer {`. Also make the holds exclusive (`held: e.holdAnswer && !e.holdCollaborationAnswer`, or at engine.go:797 `e.holdAnswer = !e.holdCollaborationAnswer && e.answerMayBeChecked(...)`) so upstream and sendHeldAnswer cannot both emit.
- Plus the `recordCall` rename (1a). think.go, act.go (apart from the rename), agent_history.go (`IsCheckCall`, `QuoteCheckHeading` cut), session_agent_qa.go (`EnableSearchPhrases`) auto-merge with hooks in the right place.

---

## 2. Uncommitted KeywordReserve

Fork: `internal/types/search_keyword_reserve.go` (KeywordReserveFor, const 10), `internal/application/service/knowledgebase_search_keyword_reserve.go` (`keywordTopIDs` before fusion, `keepKeywordTop` after FAQ post-processing), 1-2 line hooks in `knowledgebase_search.go` (HybridSearch cut skipped when reserve > 0; hybridSearchCandidates wraps `applyFAQPostProcessing`), `types/search.go` (field, `json:"-"`), `agent/tools/search_knowledge.go` ×2, `chat_pipeline/search.go` ×2.

Upstream:
- **a77d83fe0 (#4300)** is frontend only: tabs in RetrievalSettings.vue plus `rrf_k`, `rrf_vector_weight`, `rrf_keyword_weight` in `api/retrieval.ts`. The backend fields and `GetEffectiveRRFK` (60) / `GetEffectiveRRFWeights` (0.7/0.3) already existed at `9114e4e4` (`types/retrieval_config.go:28-37,93-114`) and are unchanged. So #4300 adds a UI for knobs we already had via the KV API.
- **Can RRF settings replace the reserve? No, not equivalently.** fuseWithRRF normalises by `(vw+kw)/(k+1)`, so a keyword-only rank-1 hit always scores `kw/(vw+kw)` (0.3 with defaults) whatever k is; a vector-only rank-r hit scores `vw(k+1)/((vw+kw)(k+r))` (0.474 at r=30, k=60). To lift keyword-only rank 1 above vector rank 30 you need k ≤ ~20 (default weights) or kw ≥ ~0.41; even then keyword ranks 2-10 mostly stay below the cut (k=20: keyword rank 10 = 0.21 vs vector rank 30 = 0.29), and every search in the tenant (both KBs, no-rerank paths, the search API, MMR inputs) is reordered. The reserve only appends ≤10 keyword hits for the rerank and leaves the fused top-MatchCount order intact, and only when a rerank model is set. The settings are an alternative experiment, not a replacement.
- **97d7f0ad7 (#4459)**: CompositeRetrieveEngine/fan-out now keep vector hits when the keyword leg fails. Then `keywordLists` is empty → vector-only path; `keywordTopIDs` returns nil; `keepKeywordTop` just cuts at MatchCount. Compatible.
- **9110cb2da (#4502)**: probes `paradedb.score` vs `pgsearch.score` once per repo; paradedb is preferred, so ParadeDB BM25 scores (and keyword ranks from `bestRanks`) are unchanged for us.
- **de616ed4b**: tests only (RRF ranks ignore list arrival order); `bestRanks` is what `keywordTopIDs` uses, so it backs our assumption.
- `knowledgebase_search_fusion.go` and `knowledgebase_search_faq.go` have **no** diff in `9114e4e4..v0.9.0`; `fuseOrDeduplicate`, `fuseWithRRF`, `bestRanks`, `applyFAQPostProcessing` signatures unchanged. hybridSearchCandidates only gains `s.applyImageRecall(...)` before retrieval; HybridSearch gains a diagnostic `recordImageRecallDecision(... summarizeImageCandidateCut(chunks, params.MatchCount))` just before the cut (with the reserve it labels kept-past-cut image hits as "match_count_cut"; diagnostic only, we do not use image recall). Rerank `MaxCandidates` is 200 on both sides, so the extra ≤10 rows are not trimmed.
- **Dry-run apply on v0.9.0:** `types/search.go`, `knowledgebase_search.go` (3 hunks), `chat_pipeline/search.go` (2 hunks) apply with offsets. `agent/tools/search_knowledge.go` fails both hunks only because upstream changed the neighbouring comment (`read_document(cN, context=k)` → `read_document(chunk://N, context=k)`) and the per-target call now uses `stVectorThreshold, stKeywordThreshold := st.RecallThresholds(...)`; re-add `KeywordReserve: types.KeywordReserveFor(t.rerankModel != nil),` by hand at v0.9.0 lines ~762 and ~800. The test helpers the new tests use (`NewSearchKnowledgeTool` same signature, `stubKnowledgeBaseService`, `stubReranker`, `recordingSearchKnowledgeBaseService`) exist in v0.9.0.
- Verdict: **still needed**; patch survives the merge with a 2-line manual re-apply in search_knowledge.go. Confidence high (static check; tests not run on a v0.9.0 checkout).

---

## 3. CLI fork flags

- Fork: `cli/cmd/chat/chat.go` `--agent` (Options.AgentID → `KnowledgeQARequest.AgentID` in the 3 run paths); `cli/cmd/session/ask.go` `--kb` (→ `AgentQARequest.KnowledgeBaseIDs`); `client/agent_manage.go` `EnableSearchPhrases`.
- Upstream: no commit in the range touches `cli/cmd/chat/` or `cli/cmd/session/ask.go` (26 CLI/client commits: auth, download, jq, list limits, tool_approval retry argv, assistant). `KnowledgeQARequest.AgentID` and `AgentQARequest.KnowledgeBaseIDs` are unchanged in v0.9.0 `client/session.go:243`, `client/agent.go:27` (upstream only adds `PageContext`). `client/agent_manage.go` gains `ReasoningEffort` and `PatchAgentRequest`/`PatchAgent`; our 1 line auto-merges.
- Server side still honours both: `session_qa_helpers.go resolveKnowledgeBases` keeps explicit request KBs first (new: `AuthorizeTenantAPIKeyKnowledgeTargets` / `FilterKnowledgeBasesForTenantAPIKeyScope`, which only bite with a KB-scoped tenant API key).
- Verdict: **still needed**, merges clean. Confidence high.

---

## 4. Answer feedback (thumbs + KB owner review)

- Upstream: no rating/feedback/vote feature in the range (no commit, and `git grep v0.9.0` finds no answer_feedback/thumbs/upvote/message_rating). Upstream says explicit thumbs do not exist: `internal/handler/session/qa.go:2230-2236`, `memory/service.go:1053-1058` ("a weaker signal than an explicit thumbs-up"; already in the base).
- Migrations: no collision. Upstream versioned 000115→000134, sqlite 000034→000051, none named answer_feedbacks; the fork runs its own sequence in `fork_schema_migrations` (`internal/database/fork_migration.go:14`); upstream did not touch `migration.go`; v0.9.0 `docker/Dockerfile.app` still copies `/app/migrations` (so `migrations/fork` ships). Fork table has no FKs.
- Router/container auto-merge: `/messages` routes unchanged upstream (only `/sessions/:id/background-work` added); every rbac helper used in `routes_feedback.go:21-30` and the `/knowledge-bases/:id/activity` gate it copies still exist; the new `assertOperationRoutesExist` only checks x-agent ops (fork routes have none). Service calls keep their signatures (`sessionRepo.Get(ctx, tenantID, userID, id)`, `messageRepo.GetMessage`, `ListMessagesBySessionUpTo`, `sessionUserIDForLookup`).
- Frontend auto-merges (`AgentStreamDisplay.vue:524`, `botmsg.vue:89` still find `persistedAssistantId`/`embeddedMode`; `KnowledgeBase.vue` still has `canManage`/`canEdit`/`shownKbTab`). Cosmetic: upstream moved action-bar buttons to `<ChatActionIcon>`, `AnswerFeedback.vue:5,9` still uses `<t-icon>`.
- **Breaks after merge (not a git conflict):** new `zh-TW.ts` (d2bc0df6a #3916). `localeKeyAudit.test.ts` "locale bundles expose the same translation keys" and "referenced i18n keys used in app code exist in every locale" now include zh-TW, and the fork's ~66 keys (feedback, search phrases) exist only in en/zh-CN/ja/ko/ru → add them to zh-TW. Also the fork's language-picker trim (`Login.vue`, `GeneralSettings.vue` drop ru/ko/ja) does not cover zh-TW: merged tree shows `zh-TW` in `Login.vue:435` and `GeneralSettings.vue:23` → drop those too if only zh-CN/en-US should show.
- Verdict: **still needed**, no collision. Confidence high.

## 5. config/builtin_agents.yaml vs dacb9c264 (#4822 workspace defaults)

- Conflict: 1 hunk (merge tree 87-92, smart-reasoning `allowed_tools`): upstream adds `- "ask_user"` (687b17870 #4302 / 383d26535 #4250) right above `web_search_enabled: true`, which the fork sets to `false`. Mechanical fix = keep both, but see 1e: `ask_user` + default-on prompt suspension can pause scripted eval/API runs and the Resume path drops the forced-search context. Decide whether to keep `ask_user` on smart-reasoning.
- Clean upstream edits: data-analyst gains `ask_user`; new `builtin-weknora-assistant` (#4302/#4429/#4438) with no `model_id`, `web_search_enabled: true`, `max_iterations: -1`.
- #4822 does not touch the yaml. It adds `tenants.default_settings` (chat, utility, embedding, rerank, VLM, ASR model IDs); `ApplyModelDefaults` marks them in `ListModels`; `PickDefaultModel`/`PickChatModel` are used only by background fallbacks (titles, MCP usage instructions, memory extraction, rerank auto-detect, evaluation, skill installer, `selectChatModelID`). Web search default is still the provider's `is_default`; nothing switches search on/off.
- Runtime with empty model_id in v0.9.0:
  - chat model (both paths): `session_qa_helpers.go:139 resolveChatModelID` errors "chat model is not configured: please set model_id on agent X" unless `types.UsesWorkspaceModelFallback` (`custom_agent.go:57`: wiki fixer and WeKnora assistant only). Base had the same check (wiki fixer only) → **the old finding stands: `builtin-quick-answer` with empty model_id still fails**.
  - rerank, smart-reasoning: `session_agent_qa.go:185-200` errors "rerank model is not configured" when empty (same two exceptions).
  - rerank, quick-answer: `ChatManage.RerankModelID` only from the agent (`session_qa_helpers.go:275`); empty → `chat_pipeline/rerank.go:67` skips rerank. Workspace rerank default unused.
  - web search: `customAgent.Config.WebSearchEnabled && req.WebSearchEnabled` (`session_knowledge_qa.go:1366`, `session_agent_qa.go:530`); not covered by defaults.
  - frontend `applyDefaultModelsIfEmpty` fills defaults only in `mode === 'create'`, never when editing a built-in.
- Verdict: **still needed** for quick-answer, smart-reasoning, data-analyst, wiki-researcher `model_id`, both `rerank_model_id`, `web_search_enabled: false`, retrieval/temperature tuning. **Partly covered**: `model_id` on the wiki fixer (workspace fallback) and skill installer (`resolveInstallerModel` → `PickChatModel`; fork `builtin_models.yaml` already marks `builtin-omlx-chat` `is_default`) could be dropped. Confidence high.
- **New gap:** `builtin-weknora-assistant` ships `web_search_enabled: true`, which also enables `web_fetch` without a provider (`agent_service.go:1318-1325`) → against the fork's "no live search" policy; add `web_search_enabled: false` for it. Confidence medium.

## 6. Hidden integrations / vendors

All fork filters are denylists, so anything new upstream is shown unless listed.

| Area | Fork list | Upstream since 9114e4e4 | Result |
|---|---|---|---|
| Model vendors (`internal/handler/hidden_vendors.go:9-22`) | 12 China clouds | new rerank-only Cohere (e5f9f9dea), Pinecone (5a25e2614 #3957), HF TEI (99b4c3a9b #3956) | shown; none China-only, fits intent; all 12 hidden IDs still exist |
| Web search types (`hidden_integrations.go:6`) | baidu, zhipu | type list identical (only swagger/x-agent tags) | nothing new |
| Vector store types (`hidden_integrations.go:8`) | doris, tencent_vectordb | list unchanged (env-store defaults, a PostgreSQL label) | nothing new |
| IM (`frontend/src/utils/hiddenIntegrations.ts:2`) | wecom, feishu, dingtalk, wechat, qqbot, yunzhijia | `IMChannelPanel.vue` only gains a zh-TW reply-language option | nothing new; fork's local QR rendering still merges |
| Data sources (`hiddenIntegrations.ts:3`) | feishu, feishu_drive, yuque, dingtalk, ima | Seafile (19542f2a1 #3616) in backend registry + `connectorDefs` | Seafile shown (self-hosted, fine); merged `DataSourceEditorDialog.vue:1610` still filters with `visibleConnector` |

- No function the fork's 1-line edits call was renamed/moved (`types.GetWebSearchProviderTypes`, `types.GetVectorStoreTypes`, `modelruntime.List`/`ListByType`); in merged `model_catalog.go` `vendors = visibleVendors(vendors)` still follows the List/ListByType branch.
- **New unfiltered route:** `GET /models/providers/:provider` (`model_catalog.go:263 GetModelProvider`, x-agent op `model.get_provider`) calls `modelruntime.Get(id)` directly, so a hidden vendor (e.g. `aliyun`) is returned by ID. Low impact (list and picker still hide it); fix = 404 when `hiddenVendors[id]`.
- WeKnora assistant ops `model.list_providers`, `web_search_provider.list_types` go through the gin engine (`operations/dispatch.go:55 Bind(router)`), so fork filters apply; no x-agent create ops exist for IM channels/data sources.
- Already visible at the base (not v0.9.0's doing): metaso, bocha search; lkeap, weknoracloud vendors; lark, lark_drive connectors.
- Verdict: **still needed**, merges clean, nothing covered by v0.9.0. Confidence high.

---

## 7. Frontend Input-field.vue and finalAnswer.ts

### 7a. Input-field.vue (agent = model + KBs)
- Fork: `isModelLockedByAgent = hasAgentConfig && !!agentModelId`; `chatModelId` (agent model when locked) used by `selectedModel` and the non-embedded `send-msg`; `visibleSelectedItems` hides the agent's own KB chips; model picker hidden when locked.
- Upstream (8 commits; relevant: a131efa5e #4314 embedded assistant panel, d2dbf7209 #4154 style, 966d841d1, 450b6ed1b): adds `embeddedMode` with `composerModel`/`composerModelId`/`followsDefaultModel`, a `chips` slot, `modelTriggerTooltip`; removes the `kb-count` badge. `isModelLockedByAgent` is still `return false` upstream; nothing upstream implements "agent fixes the model" or hides agent KB chips.
- Conflicts (3 hunks in `f3d27b784`):
  1. `selected-tags-inline` (~2829): upstream `v-if="$slots.chips || (!embeddedMode && allSelectedItems.length > 0)"`, `<slot name="chips" />`, `v-for="item in (embeddedMode ? [] : allSelectedItems)"` → resolve with `visibleSelectedItems` in place of `allSelectedItems`, keep the slot.
  2. `kb-count` (~3003): upstream deleted the badge (#4154) → take upstream (drop our line).
  3. model display (~3016): upstream `<t-tooltip :content="modelTriggerTooltip" :disabled="!modelTriggerTooltip"><div class="model-display" :class="{'agent-controlled': isModelLockedByAgent}">` → `<t-tooltip v-if="!isModelLockedByAgent" :content="modelTriggerTooltip" :disabled="!modelTriggerTooltip"><div class="model-display">`.
- **Semantic fix needed:** in embedded mode (assistant side panel) `selectedAgentId` still reads the main chat's `settingsStore.selectedAgentId`, so the fork lock would hide the assistant panel's model picker whenever the main-chat agent has a model_id (all fork builtins do), while embedded sends use `composerModelId` (not `chatModelId`). Make it `!props.embeddedMode && hasAgentConfig.value && !!agentModelId.value`. Non-embedded `composerModelId` returns `selectedModelId`, but its only callers (`chat/index.vue:1852,1947` via `getComposerModelId`) are embedded-only, so the normal chat still sends `chatModelId`.
- Verdict: **still needed; collides**. Confidence high.

### 7b. finalAnswer.ts
- Upstream d7c836e65 (#4267) reduced `thinkingEqualsAnswer` to exact match after normalisation (removed the 80-char floor and the ≤2% head/tail tolerance) and created `finalAnswer.test.ts`.
- The fork's added line (`if (a.length >= 80 && b.startsWith(a)) return true;`, hides a held draft when the answer is draft + check footer) sat after the removed `maxLen < 80` line → conflict. Resolve: keep upstream body and add the fork line before `return a === b`. Upstream's tests still pass with it (their distinct cases differ mid-text, never a strict prefix).
- `finalAnswer.test.ts` add/add: keep both test sets; use upstream's import style (`import test from 'node:test'`, `'./finalAnswer.ts'`), runner is `tsx --test` on both sides.
- Verdict: **still needed; collides** (1 line). Confidence high.

---

## Dry-run merge (`git merge-tree --write-tree --name-only v0.9.0 HEAD`): 6 conflicting files

| File | Hunks | What upstream changed there |
|---|---|---|
| `config/builtin_agents.yaml` | 1 (~87) | smart-reasoning `allowed_tools` gains `ask_user` (687b17870 #4302 / 383d26535 #4250) right above our `web_search_enabled: false` (upstream keeps `true`) |
| `frontend/src/components/Input-field.vue` | 3 | embedded assistant mode: chips slot + `embeddedMode` filter, `modelTriggerTooltip` (a131efa5e #4314); `kb-count` badge removed (d2dbf7209 #4154) |
| `frontend/src/utils/finalAnswer.ts` | 1 | `thinkingEqualsAnswer` cut to exact match (d7c836e65 #4267) |
| `frontend/src/utils/finalAnswer.test.ts` | add/add | both sides created the file (d7c836e65 #4267) |
| `internal/agent/engine.go` | 2 | collaboration poll/`holdCollaborationAnswer` + `injectBackground` at round start; collaboration `BeforeFinish` + held-answer emit at finish (966d841d1 #4438, e28c68cf5 #4579) |
| `internal/agent/observe.go` | 1 | `!e.holdCollaborationAnswer` in the answer-stream condition (966d841d1 #4438) |

Not flagged by git but must be fixed in the merge:
- build: `recordCall` redeclared (fork `fork_hooks.go:148` vs upstream `suspend.go:187`, 383d26535 #4250) → rename the fork method.
- frontend test: new `zh-TW.ts` lacks the fork's ~66 i18n keys → `localeKeyAudit.test.ts` fails; also zh-TW now appears in the trimmed language pickers.
- KeywordReserve (uncommitted): `search_knowledge.go` hunks need re-adding by hand (comment drift).
- semantic: observe/engine hold flags made exclusive; Input-field `isModelLockedByAgent` excludes embeddedMode; decide on `ask_user` for smart-reasoning; add `web_search_enabled: false` to `builtin-weknora-assistant`.
Auto-merged files touched by both sides (no markers): client/agent_manage.go, docker-compose.dev.yml, frontend api/agent, IMChannelPanel.vue, 5 locales, AgentEditorModal.vue, Login.vue, AgentStreamDisplay.vue, botmsg.vue, KnowledgeBase.vue, DataSourceEditorDialog.vue, GeneralSettings.vue, vite.config.ts, act.go, think.go, agent_history.go, session_agent_qa.go, container.go, model_catalog.go, vectorstore.go, web_search_provider.go, modelcontext/model_output.go, omitted_results_test.go, router.go, types/agent.go, types/custom_agent.go.
# WeKnora v0.9.0 vs our known issues (p9/rebuild = 9114e4e4 + 14 fork commits)

Date: 2026-11-07. Read-only check of `git show v0.9.0:…`, `git diff 9114e4e4..v0.9.0`, single commits, plus the oMLX source in `/Users/xig/coaster/oss/omlx` (read only).
None of the commits below is in HEAD (`git merge-base --is-ancestor` exit 1 for a15dfdd94 and e29301115; HEAD has none of the routes or functions they add).

## Question A: known issues

### A1. UI "rebuild index" button → ae6e35678 (#4621): FIXED
- HEAD: `frontend/src/api/knowledge-base/index.ts:364` posts `/api/v1/knowledge-bases/:id/rebuild-index`, called from `KnowledgeBaseEditorModal.vue:1729`; no such route in `internal/router` at HEAD (404).
- v0.9.0: `routes_knowledge.go` registers `POST /knowledge-bases/:id/rebuild-index` → `KnowledgeHandler.RebuildKnowledgeBaseIndex` (`handler/knowledge.go`). It lists every document of the KB and enqueues reparse tasks in batches of 200 via `enqueueKnowledgeListReparse(..., nil)`: the same as `/knowledge/batch-reparse` without `process_config`.
- Caution: clicking it reparses the whole KB (re-chunk, re-embed, summary, graph extraction per chunk). For the Swedish KB that is 952 docs of local-LLM work, and the novel KB redoes ~2,469 extraction calls. A document in the middle of a move fails the whole request with 409.
- Reparse/reindex: none needed for the fix itself. Confidence: high.

### A2. CLI model id lookup (`kb create --embedding-model builtin-omlx-embedding`, `agent update --model/--rerank-model`): NOT FIXED
- `cli/internal/cmdutil/model.go` `ResolveModelRef` passes a ref through only when `IsKBID(ref)` (a UUID regex, `cli/internal/cmdutil/kb.go:19`). Otherwise it matches `m.Name == ref`. Builtin ids like `builtin-omlx-embedding` are not UUIDs and are not names, so the lookup fails with "no Embedding model named".
- `model.go` is byte-identical at v0.9.0. No upstream commit touches `model.go`, `kb/create.go`, `agent/create.go` or `agent/edit.go` (`git log 9114e4e4..v0.9.0 -- …` is empty). Callers at v0.9.0: `agent/create.go:173,176`, `agent/edit.go:340,345`, `kb/config_set.go:81,84`, `kb/create.go:91,97`.
- A minimal fork fix would also accept an exact `m.ID == ref` match from the same list. Confidence: high.

### A3. Graph extraction drops `{"entity","entity2","relation"}` relations: NOT FIXED
- `Formater.ParseGraph` at v0.9.0 still runs `switch { case group[f.nodePrefix] != nil: …node…; case group["entity1"] != nil && group["entity2"] != nil: …relation… }`. The node key `entity` is checked first, so such an item still becomes a node named after `entity` and the relation is lost.
- What changed in `extract_entity.go` (b5c8d90cc #3606 and others): a prose reply with no `{`/`[` becomes `ErrModelDeclined`. The async chunk task now skips it instead of retrying (`extract.go`), and a declined reply cut by the budget stays retriable. The scope comes from `SearchTargets`. Our 42 parse errors were malformed JSON that succeeded on retry, so this changes little for us.
- Re-extraction would be needed to recover the lost ~9% of relations even after a fork fix.

### A3b. e29301115 (#3950) relationship direction + document provenance: FIXED at retrieval; no re-extraction
- Storage was already directed: `apoc.merge.relationship(source, type, …, target)` with source = `Node1` (`neo4j/repository.go:99-101`).
- HEAD retrieval: `MATCH (n)-[r]-(m)` is undirected, and the decoder always wrote `Node1 = n` (the seed) and `Node2 = m`. A relation whose seed was the stored target came back reversed. Nodes were also deduped by name (`nodeSeen[nameStr]`).
- v0.9.0 `decodeGraphSearchResult` restores the direction from `r.StartElementId/EndElementId` and keys nodes by `ElementId`. Same-name nodes from different chapters now each contribute their chunks. The query orders seeds deterministically (`…, n.kg, elementId(n)`) and expands each edge only from its earliest seed.
- Effect for us:
  - The chat pipeline (Quick Answer) uses only node chunks (`filterSeenChunk`), never the relation triples. There, the gain is that a name found in many chapters brings chunks from more than one chapter (Finding 2026-10-03 "a name in many chapters contributes one chapter's node only": partly fixed).
  - The direction fix shows only in the agent tool `query_knowledge_graph` output, which the agent never called in 17 runs (TASKS Part 8).
  - Relations still never cross chapters (nodes merge on name + kg). Graph chunks still carry score 0.
- Confidence: high.

### A4. `PUT /api/v1/initialization/config/:kbId` resets settings; `weknora kb config set` turns extraction off: NOT FIXED (new PATCH workaround)
- `InitializationHandler.UpdateKBConfig` is unchanged apart from comments and swagger. It still does:
  - `kb.VLMConfig = types.VLMConfig{}` and `kb.ASRConfig = types.ASRConfig{}`
  - `ExtractConfig.Enabled = false` unless `nodeExtract.enabled`
  - `QuestionGenerationConfig = {Enabled:false}` unless sent
  - `ParserEngineRules` and `EnableParentChild` overwritten from the request
  - `if req.DocumentSplitting.ChunkOverlap >= 0` → **an omitted overlap sets chunk_overlap to 0** (our 150). This is an extra reset not recorded in TASKS.
- CLI `kb config set` (`cli/cmd/kb/config_set.go`) still sends only `{llmModelId, embeddingModelId}` through `SetKBModelConfig` → that PUT, so it switches graph extraction off and resets overlap, VLM, ASR, question generation, parser rules and parent-child. No `cli/cmd/kb` change in v0.9.0.
- New in v0.9.0 (2fbfb4471 #4353, 0d7516ea0 #4427, built for the assistant): `PATCH /api/v1/knowledge-bases/:id` → `PatchKnowledgeBase` (`handler/knowledgebase.go:1229`). It merges each JSON section it gets over the current KB (`chunking_config`, `indexing_strategy`, `vlm_config`, `asr_config`, `extract_config`, `question_generation_config`, `summary_model_id`, …) and keeps omitted fields. SDK: `client.PatchKnowledgeBase`. That is a safe way to change one setting after the upgrade. The CLI does not use it.
- Confidence: high.

### A5. BM25 / pg_search: stemming NOT FIXED; the 500 after VACUUM becomes vector-only results (mostly fixed)
- Tokenizer and index: unchanged. `000002_embeddings.up.sql:42-48` and `migrations/paradedb/00-init-db.sql:209-215` keep `chinese_lindera` at v0.9.0. No `stemmer` or Swedish option anywhere at v0.9.0. None of the new migrations 000115–000134 touches `embeddings` or `embeddings_search_idx`, and the old REINDEX in 000002 does not run again. The upgrade neither rebuilds nor alters the index.
- 3c36cb19a (#4120): image `paradedb/paradedb:v0.22.6-pg17` → `v0.25.11-pg17` in `docker-compose.dev.yml` (lines 5, 388) and `docker-compose.yml` (536, 814). Migration `000115_pg_search_02511.up.sql` runs `ALTER EXTENSION pg_search UPDATE TO '0.25.11'` and `vector UPDATE TO '0.8.4'`, but only if the server already offers 0.25.11.
  - Gotcha: if the backend migrates while the old container still runs (air reload right after the merge), 000115 is recorded as applied but does nothing. After the image swap you then have to run `ALTER EXTENSION pg_search UPDATE; ALTER EXTENSION vector UPDATE;` by hand (`website-docs/01-getting-started/06-paradedb-upgrade.md`).
  - Pull the image with `--platform linux/arm64`: the dev compose sets no platform, and `DOCKER_DEFAULT_PLATFORM=amd64` would pull amd64.
  - Not checked: whether pg_search 0.25.11 fixes the VACUUM/ctid bug itself (see ParadeDB's changelog).
- 9110cb2da (#4502): only picks the score function on the first keyword query by probing the catalog (`paradedb.score` vs PolarDB `pgsearch.score`). On ParadeDB it still uses `paradedb.score(id)` and `content ||| ?`, so the same rows match with the same scores. No tokenizer or index change.
- 97d7f0ad7 (#4459): `retriever/composite.go` now returns the results of the legs that succeeded along with the error. `knowledgebase_search_fanout.go` → `retrieveGroup`/`retainPartialResults` logs it and returns a nil error, and HybridSearch fuses the vector-only list. This covers all our paths: chat pipeline `search.go`, query expansion, agent `search_knowledge`, and the hybrid-search API/CLI.
  - Logging: ERROR `[Postgres] Keywords retrieval failed: <err>` plus WARN `retrieve returned partial results: <err>` (tenant_id, kb_count, store_kind).
  - Not shown to the user. In Langfuse the `retrieve` span ends with err=nil and `keyword_hits: 0` (`retrieval_obs.go:25`), so it looks like a keyword miss.
  - This holds only if pg_search raises a normal SQL error. A backend crash would also kill the vector leg.
  - With the keyword leg down, our KeywordReserve reserves nothing.
  - No conflict with the uncommitted KeywordReserve diff: #4459 touches `knowledgebase_search_fanout.go` and `composite.go`, not our hunks.
- Reindex: upstream requires none. Suggested anyway: one `REINDEX INDEX embeddings_search_idx` after the image and extension upgrade, then one test search (cheap; guards against the known VACUUM state).
- Confidence: high on the WeKnora side, unknown on the pg_search bug itself.

### A6. Summaries / generated questions with a thinking model
- 24e409bea (#4691) strips inline `<think>` in `validateSummaryOutput` and `parseGeneratedQuestions` (via `tools.StripThinkBlocks`). **Not relevant to our stack.**
  - oMLX already moves reasoning out of `content`. `server.py:5404-5490` runs `extract_thinking(..., start_in_thinking=…, truncated=…)` and returns it as `reasoning_content`; `api/thinking.py:156` also handles a missing opening tag.
  - WeKnora's OpenAI client at HEAD already removes a leading `<think>…</think>` from `content` (`openaicompletions/client.go:287 splitThinkTags`, used in `parseResponse`).
  - `builtin-omlx-chat` uses `provider: openai`, so it goes through that client.
- Did our summaries contain think blocks? **Very unlikely (high confidence).**
  - All Swedish summaries were made on 2026-10-03 and the novel KB's at its 10-03 reparse, both by `Qwen3.6-35B-A3B-oQ4e-mtp`. That model did not think when no flag was sent (`zh-novel/eval/omlx-thinking-probe.py`: "nothing sent" = 5 tokens; TASKS Finding 10-04).
  - Even with thinking on, oMLX plus `splitThinkTags` keep the reasoning out of `Content`.
  - Cheap DB check if wanted: `description LIKE '%</think>%'` or descriptions starting with `{`.
- The real risk since 447925679 (2026-10-22, default chat = oQ6e, which thinks by default) is the budget, not leaked text.
  - With `extra_config: {thinking_control: none}`, `ThinkingFormatNone` sends no thinking field (`openaicompletions/request.go` switch; v0.9.0 `legacy.go` still maps `none` → None for the `openai` provider).
  - So every background call that asks for `Thinking=false` thinks anyway: document summary (`max_completion_tokens: 1024` in config.yaml), KB description (800), question generation (512), graph extraction (8192), query rewrite.
  - When reasoning uses up the budget, oMLX returns empty `content` (`truncated` keeps it in reasoning). WeKnora then errors (`errEmptySummaryOutput`), retries, and finally stores the first chunk (500 runes) with `summary_status=failed`. Applies to documents uploaded or reparsed since 10-22, and to the A1 rebuild.
- 4f6e6af18 (#4690): question budget 512 → 2048, env `GENERATE_QUESTIONS_MAX_TOKENS`, plus a warning on empty completions. Question generation is off in both our KBs (the qgen copy was deleted 10-07): **not relevant now**.
- 7972cdd25 (#4230): KB description budget 800 → 2048, env `KNOWLEDGE_BASE_PROFILE_MAX_TOKENS`. **Partly relevant**: it helps when the KB description is regenerated with oQ6e. It does not touch the per-document summary budget (configurable already: `conversation.summary.max_completion_tokens`).
- Also relevant, a15dfdd94 (#3769):
  - At HEAD a summary reply that is truncated or malformed JSON is stored as the summary text (`parseDocumentSummaryOutput` falls back to raw content).
  - v0.9.0 `validateStructuredSummaryDocument` sends JSON-shaped replies with `finish_reason=length` down the failure path.
  - Matters only if summaries got cut, which is likelier with thinking on.
- Fork-side option, the user's call: `thinking_control: chat_template_kwargs` makes `Thinking=false` send `enable_thinking:false`. But TASKS 10-04 notes that then every other effort level thinks.
- Reparse: not needed for #4691. Docs summarised after 10-22 could be checked for `summary_status=failed`.

### A7. Other Findings / ⚠ notes

| Finding / ⚠ | v0.9.0 | Verdict |
|---|---|---|
| Graph: same name in many chapters → one chapter's node | e29301115 keys nodes by ElementId | partly fixed (relations still per chapter) |
| Rerank never runs in chat when the agent's `rerank_model_id` is empty | `chat_pipeline/rerank.go:70` still skips `empty_model_id`. dacb9c264 (#4822 workspace defaults) adds auto rerank only to the retrieval API (`resolveRerankModelID`), not chat | not fixed |
| `builtin-quick-answer` ships with empty `model_id` → chat fails | v0.9.0 `builtin_agents.yaml` still has no model ids. `resolveChatModelID` errors unless `UsesWorkspaceModelFallback` (wiki fixer and assistant only). The #4822 workspace default does not apply to it | not fixed (our YAML defaults stay needed; that file is a merge conflict) |
| Fallback prompt answers from general knowledge (⚠ q012) | `config/prompt_templates/fallback.yaml` unchanged | not fixed (ours is in the agent prompt) |
| No answer feedback | no upstream feedback feature | not fixed (fork has 8bd4b20ab) |
| Evaluation API only on the fixed mmarco dataset | only model-default changes (e6ecb9adc, 0ec945fe5, dacb9c264) plus metric fixes (NDCG/MAP/BLEU) | not fixed |
| Reasoning-effort dropdown does nothing for Qwen | `thinking_control: none` semantics unchanged for provider `openai`. 8277a259b (agent final answer with thinking off) is a no-op under `none` | not relevant |
| CLI has no surgical `fallback_prompt` flag | `cli/cmd/agent` only gains a test | not fixed |
| Weighted RRF 0.7/0.3 (TASKS line 781) | a77d83fe0 (#4300) adds UI controls for `rrf_k`/weights that already existed in the tenant `RetrievalConfig` (`types/retrieval_config.go:28-37`) | already known: same math |
| Neo4j deadlock / JSON parse errors during extraction (Part 3) | only #3606's declined-prose skip | not relevant (ours succeeded on retry) |
| Quick Answer partial-overlap dedup (not in TASKS, possibly relevant to SmPC dose chunks) | 0bd6cde12 (#4719): `removePartialOverlaps` keeps the lower-scored chunk unless its tokens are almost a subset of the longer one; before, 0.85 token overlap dropped it even when it had its own number. Quick Answer merge path only (`merge.go:93`); also near our `chat_pipeline/search.go` hunk | new benefit, no reparse |
| Graph extraction relation key (A3) | – | not fixed |

Other notes:
- The v0.9.0 changelog says older documents need a reparse before citations open the right place in the original file (#3700/#3794/#4139). This is optional and UI only.
- 640fcb618 (#4595) is titled "lite", but `PurgeSupersededChunksByKnowledgeID` lives in the shared SQL chunk repository. So on Postgres too, a successful reparse permanently deletes the old soft-deleted chunk rows and their revisions.

## Question B: parser and chunker

### How our uploads are parsed (the same at HEAD and v0.9.0)
- **.md** goes to the Go `SimpleFormatReader`; the Python docreader is never involved.
  - The KB has no `parser_engine_rules`, so `ResolveParserEngine` returns "".
  - `DefaultParserEngine` (`internal/types/knowledgebase.go:304-334`) maps only ppt/pptx.
  - The anydoc preference skips simple formats and pdf (`internal/infrastructure/docparser/engines.go:56-58`).
  - With an empty engine, `NewReader` picks `SimpleFormatReader` (`engine_registry.go:75-76`), which passes the bytes through unchanged (`builtin_converter.go:58-59`).
  - Chunking is the Go chunker with `kb-config.json` strategy auto, 1200/150, separators `\n\n`, `\n`, `. `. Parent-child is not set (default off; the live KB was not read).
- **.pdf** goes to the docreader's builtin `PDFParser` (pypdfium2 text plus layout reconstruction, `docreader/parser/registry.py`). Not MinerU, markitdown or anydoc.
- v0.9.0 changes no routing: `engine_registry.go`, `engines.go` and `registry.py` have no diff, and `knowledgebase.go` only gains struct tags.
- **PDF fixes need a rebuilt docreader image.** The running `WeKnora-docreader-dev` uses the local image `wechatopenai/weknora-docreader:latest` (built 2026-10-13) with HEAD's `pdf_parser.py`. Rebuild from `docker/Dockerfile.docreader` with `--platform linux/arm64`. Go chunker fixes arrive with the backend build.
- Corpus facts:
  - All 800 .md files are UTF-8 without a BOM and contain no images.
  - 37 have pipe tables; 1 has an escaped `\|` (`folkhalsomyndigheten/nationella-vaccinationsregistret-e6159f.md:116`).
  - 3 riksdagen-sfs files have plain balanced fences at column 0.

### 735eeb1f2 (#3228) measured on our 152 SmPC PDFs (2,140 pages)
- Method: HEAD's parser and v0.9.0's `pdf_parser.py` were run inside the running docreader container. The v0.9.0 source was piped in and loaded in memory; no files were written.
- **HEAD drops 1,246 numbers that are in the PDF text layer.**
  - 997 are the page's own page number.
  - 249 are other values in 31 PDFs: rivaroxaban 88, empagliflozin 25, duloxetin 24, dapagliflozin, solifenacin and klopidogrel 16 each.
  - By SmPC section: 5.1 (177), 4.8 (61), 4.2 dosing only 3 (dalteparin "1/2/3", probably list markers).
  - Examples: rivaroxaban p21 "84 305 254 183", klopidogrel p21 "458 328 330 217"; some are chart axis ticks (dapagliflozin p23 "0 6 12 18 24").
  - Cause: HEAD removes every line matching `^\d{1,3}$` (`_strip_arxiv_and_page_num_lines`) and every run of 3+ numeric lines (`_strip_chart_text_debris`).
- **v0.9.0 keeps all 249.**
  - It removes such lines only with page-label or "Figure N" context.
  - It fixes digit kerning (`1 24` → `124`) in the layout path.
  - It prefers plain text when that holds label + value rows.
- Side effect: bare page numbers now stay in the text (only 5 dropped in total), which adds a little noise.
- The text changes on 1,015 pages in 84 PDFs.
- Reparse: yes, at least the 31 PDFs, or all 152 since 84 change anyway; rebuild the docreader first.
- Dose sections (4.2) barely change, so dose-table answers should not move much. Tables of study numbers in 5.1 and adverse-event counts in 4.8 gain.

### Per commit
| Commit | Our path? | Reparse | Conf. | Evidence |
|---|---|---|---|---|
| 735eeb1f2 #3228 | yes, .pdf | yes (31 to 152 PDFs) | high (measured) | see above |
| 52e4cf8f8 #4716 | no | no | high | only `anydoc_reader.go`; no anydoc build tag, and pdf is excluded from anydoc |
| 9688748b7 #4664 | no | no | high | PDF image streaming memory only |
| 14ca4824d #4715 | no | no | high | embedded image selection memory only |
| b581f9521 #4562 | no | no | high | frees page image bytes after encoding |
| 2a02807a6 | no in practice | no | high | differs only for `~~~`, 4+ backtick, indented or info-string fences; our 3 fenced files are plain |
| e915adb14 #3969 | no | no | medium | parent-child splitting only; off per kb-config.json (live KB not read) |
| 98feef38d #3979 | yes, .md, 1 doc | optional, that doc | high | `header_tracker.go` no longer counts `\|` as a column, so later chunks of that table keep the header |
| b040b97d4 #4633 | no (speed) | no | high | same span order, faster sort |
| 1bc28444f #4276 | no | no | high | only explicit `chunk_overlap: 0`; ours is 150 |
| ef23a1641 #4494 | no | no | high | Python `markdown_parser.py`; our .md is read by Go and PDFParser does not use it |
| 578ca1b51 #4433 | no | no | high | HTML/MHTML plus Python `MarkdownTableUtil` |
| 12ffe1afe #4446 | path yes, effect no | no | high | GBK/UTF-16 decoding; UTF-8 passes through unchanged |
| 90db95d81, fd7a2586f, f40d96979, 314a6fafd, 0419d0f92, 44d90beea, 538437e42 | no | no | high | Python reader/splitter, memory, HTML switch (default off), or image-only |

Coverage: the whole v0.9.0 diff of `internal/infrastructure/chunker/` and `docreader/parser/pdf_parser.py` is accounted for by the commits above.

# WeKnora v0.9.0 (9114e4e4..v0.9.0): what changes behavior on our setup

Read-only review, 2026-11-07. Base `9114e4e4`, our branch `p9/rebuild` (14 fork commits + uncommitted keyword-reserve work), target tag `v0.9.0`.
Setup assumed: Postgres + ParadeDB v0.22.6, hybrid vector+BM25 weighted RRF, bge reranker via oMLX `/rerank` (`provider: generic`), Qwen3.6 35B-A3B on oMLX (`provider: openai`, `thinking_control: none`, `max_concurrency: 3`), quick answer = chat_pipeline, smart reasoning = agent engine with the fork's forced first search + quote/number check.
Facts checked against the live dev DB (read-only): both KBs hold only `text` and `summary` chunks (952 Swedish / 97 Chinese summary chunks), no image chunks, no generated-question rows, graph off, tenant `retrieval_config` empty (code defaults apply).
Eval path: `sweden-health/eval.py` → `cli/bin/weknora` logged in with the `dev-cli` tenant API key (justfile `dev-seed`, `auth login --with-token`) → requests carry `X-API-Key` → server treats runs as **unattended** (`handler/session/qa.go:buildQARequest`, `calledWithAPIKey`).

---

## A. Breaks the merge, the eval, or the stack (read first)

| # | Change | What happens on our setup | Verdict | Conf. | Evidence |
|---|---|---|---|---|---|
| A1 | 383d26535 (#4250) adds `func (e *AgentEngine) recordCall(i int, call types.ToolCall)` | Our `fork_hooks.go:148` already has `recordCall(key string, round int, success bool)`. Go has no overloading → **build fails** after merge until ours is renamed (and its call in `act.go`). Only top-level name clash across the 7 fork agent files. | blocks (merge) | high | `v0.9.0:internal/agent/suspend.go:187` vs `p9/rebuild:internal/agent/fork_hooks.go:148` |
| A2 | 3c36cb19a (#4120) ParadeDB image v0.22.6 → v0.25.11-pg17 + migration 000115 (`ALTER EXTENSION pg_search UPDATE TO '0.25.11'`, `vector` → 0.8.4) | Our `docker-compose.dev.yml` still has v0.22.6 and the fork did not touch that line, so the merge takes the bump. `just dev` brings infra up first, then the app runs 000115, so the order works. **One-way**: pg_search ≥0.24 writes WAL records the old image can't replay; rollback = restore a backup. If 000115 runs while the old image is still up, it no-ops and is marked done → manual `ALTER EXTENSION ... UPDATE` needed later, else catalog/binary mismatch can segfault the server. BM25 tokenizer is `chinese_lindera` for both KBs; upstream says keyword/vector results were byte-identical in their test, but scoring/tokenizing across 0.22→0.25 is unverified for Swedish/Chinese. Our memory note (VACUUM → REINDEX `embeddings_search_idx`) applies after the swap too. | needs backup + eval rerun | medium | `migrations/versioned/000115_pg_search_02511.up.sql`; `website-docs/01-getting-started/06-paradedb-upgrade.md` |
| A3 | 97d7f0ad7 (#4459) keep vector hits when keyword retrieval fails | A broken BM25 index used to fail every search (500). Now search silently returns vector-only results with a WARN log. Better for users, but **an eval run would quietly measure vector-only retrieval** (e.g. right after the image swap or a VACUUM). Check backend logs for keyword-retrieval WARNs after any DB change. | better for users / hides eval failures | high | `retriever/composite.go`, `knowledgebase_search_fanout.go:retainPartialResults` |
| A4 | 383d26535 (#4250) + yaml: `ask_user` added to `builtin-smart-reasoning.allowed_tools` | Merge conflict next to the fork's `web_search_enabled` line. If kept: ~600 tokens of tool schema on every round (slower prefill); eval (API key, unattended) gets an instant "ask the user directly in your reply, then end your turn" → an ambiguous question can end in a counter-question instead of an answer. Web UI (attended) waits 120 s then suspends the run. **Recommend dropping `ask_user` from our yaml when resolving.** DB-stored custom agents keep their stored list. | likely worse (eval) / blocks 120 s (UI) | high | `config/builtin_agents.yaml`, `tools/ask_user.go:Execute`, `config.go:DefaultPromptHotWait` |
| A5 | 966d841d1 (#4438) multi-agent collaboration | For web logins (not API keys) every smart-reasoning run gets an `<agent_coordination>` block ("Proactively delegate useful parallel work by default… spawn_agent") plus 6 tools (spawn_agent, list_agents, send_message, followup_task, interrupt_agent, wait_agent). No switch to turn it off. Each child runs its own full loop incl. our forced search + quote check on the same oMLX (cap 3) → much slower UI answers if the model delegates. **The eval does not see this** (API-key callers skip it). | likely worse (UI only), eval blind spot | medium-high | `agent_service.go:359` → `AgentCollaboration.attach` (checks `OperationIdentityFromContext`), `collaboration.go:collaborationGuidance` |

## B. Changes the prompt or answer text: needs an eval rerun

| # | Change | What happens on our setup | Verdict | Conf. | Evidence |
|---|---|---|---|---|---|
| B1 | eaa8eda5f (#4534) source handles | Both paths: `cN/dN/bN/wN` → `chunk://N`, `doc://N`, `kb://N`, `url://N`; citation `<ref id="chunk://N"/>`. Protocol prompt (appended to the system prompt on both paths) changes from "Never reveal raw chunk IDs…" to "Copy handles exactly… wherever you refer to the source: tool arguments, … Markdown links, and your answer." Answer text is now rewritten (`ExpandHandleText`): bare `chunk://N` → `<kb/>` citation, bare `doc://N`/`kb://N` → `weknora://doc/<uuid>` / `weknora://kb/<uuid>`, unknown handles dropped. `read_document`/`search_knowledge` descriptions now teach `id=chunk://N`. Legacy `c1` still accepted as a whole ID value. Fork quote/number checks render via the shared registry, so they follow; **risk:** the fork's number check may read UUID digit groups in a `weknora://doc/…` link as unstated numbers → extra check round (slower, rewritten answer). `eval.py:206` strips only `<kb …/>`, so `weknora://` links would land in scored text. | needs eval rerun | high (prompt changes), medium (effect) | `chat_pipeline/references.go:27`, `agent/engine.go:205`, `modelcontext` `Registry.DecodeOutputText` |
| B2 | cbfc0fed4 (#3758) FILTER_TOP_K subset note | Quick answer only. Rerank now records a cut whenever it keeps fewer passages than it got; with `embedding_top_k 30` / `rerank_top_k 10` that is ~every turn. Each prompt gets an English `<subset shown="10" candidates="N">If the question asks for a count or an exhaustive list, state that the provided context contains only the top 10 of N candidate passages…</subset>`. Hits the Chinese count/list questions (无双剑匣几柄剑, 五大剑仙, 七柄剑, 暗河三姓, 天启四守护, 五大监): expect disclaimers/hedged totals. Agent path never sets the cut → smart reasoning unaffected. The fork's keyword reserve raises N. | likely slightly worse on list/count questions (quick answer) | high | `v0.9.0:internal/modelcontext/model_output.go:428`, `chat_pipeline/rerank.go` `RecordRetrievalCut` |
| B3 | 966d841d1 (#4438) empty-reply retry wording | Before: persistent user message "Please provide your complete answer now as plain text." Now: one-off `<runtime_event>` system notice "Continue the existing task… Tools and waiting remain available". This is the path the fork's checks hit for bare 「」 replies and the q025 " ..." case; the model may search again instead of answering, using rounds of our 9-round budget. | needs eval rerun, possibly worse | medium | `agent/const.go:emptyResponseRetryNotice`, `engine.go:1192` |
| B4 | 966d841d1 / f319acf78 (#4629) runtime notice as trailing `role: system` | Final-answer synthesis, empty-reply retry and invalid-protocol retry now send a trailing system message (`openaicompletions/request.go:buildBody`). Qwen3.6 template raises "System message must be at the beginning". Works today only because oMLX `preserve_mid_system_cache: true` rewrites it to a trailing "[System note]" user turn. Edge cases (after an assistant/tool-call turn, image user message) or that oMLX setting off → strict path merges it into the leading system prompt → full re-prefill (7+ s on 10k tokens). f319acf78 also adds compaction+retry on context overflow, and a failed synthesis now ends the turn with an error instead of a "Sorry…" text. | neutral, can be slower; test once against live oMLX | medium | `finalize.go:42/80`, `think.go:644`, oMLX `api/utils.py:_downgrade_mid_system_to_user_notes` |
| B5 | 82aeba357 (#4748), dea0a30c5 (#4733) citation expansion | A `<ref>` whose id is not a handle (e.g. `<ref id="1"/>`) used to be deleted; now kept as literal text → would show in scored answer. JSON-string citations: not used by us. | low risk; grep answers for `<ref` | medium | `modelcontext/citations.go:keepLiteralRef` |
| B6 | 2fac6381f (#4402) chunk types in tool results | Agent view now marks each chunk `type="text"` / `type="summary"`; we have many summary chunks, so the model sees which are summaries. | neutral, possibly slightly better | high | `modelcontext/model_output.go:642` |
| B7 | 0bd6cde12 (#4719) partial-overlap dedup | Quick answer CHUNK_MERGE: drop a chunk only if ≤2% of its tokens are missing from the longer one → fewer near-duplicates dropped, no backfill; slightly more prompt tokens. | neutral to slightly better | medium | `chat_pipeline/merge.go:93 removePartialOverlaps` |
| B8 | 4aefbe64c (#4334) repeated failed tool calls | After 3 identical failed calls, appends a user nudge to switch strategy. Our `repeatedCall` answers repeats with `Success:false`, so the nudge can fire on the 3rd repeat. | neutral to slightly better | medium | `agent` loop guards `recordFailedToolCall` |
| B9 | 3d76b486e (#4780) failed drafts discarded before retry | Failed attempt's streamed answer is replaced before retry; fork's held answers stream as thinking steps, so they stay visible as steps. | likely better | medium | |

## C. Asked about specifically, neutral on our setup

| Change | Finding | Verdict | Conf. |
|---|---|---|---|
| 8277a259b thinking off in final synthesis | Only on out-of-loop synthesis (max iterations, model failure with tool results, cancel). Sets `Thinking: false`, `ToolChoice: "none"`. Our row resolves to ThinkingFormatNone, so `applyThinking` (`openaicompletions/request.go:345`) returns early: **no** `chat_template_kwargs`, `reasoning_effort` or `/no_think` is sent. Qwen still thinks; answer unchanged. `applyLegacyThinkingControl` (188d9026d) ignores "none" only for OpenRouter-format rows. | neutral | high |
| 0d39af121 skip KB retrieval for summarize | Quick answer only (agent path never calls `NeedsRetrieval`). Classifier = `rewrite.yaml` (unchanged), chat model, thinking off, temp 0.3. Prompt: summarize only for "the conversation itself"; "if the user mentions 知识库, documents… NOT summarize"; "when unsure, kb_search". Misclassified → no retrieval + summarize system prompt. Eval: no question is phrased as a summary, fresh sessions → no exposure. Users: "Sammanfatta reglerna för…" safe; "总结一下第三章" plausible misfire. | neutral (eval), slightly worse (users) | medium |
| ba253bcba (#4490), 383d26535 (#4250) approvals | Approvals cover MCP tools and the WeKnora assistant's write/operation tools. search_knowledge / read_document / list_documents never wrapped; read/probe risks always pass. Unattended (API-key) runs refuse prompts at once. Eval cannot hang. | neutral, does not block | high |
| 809bda7b2 (#4211) tool selection | Smart reasoning still gets search_knowledge, read_document, list_documents, query_knowledge_graph from yaml (`EffectiveAllowedTools`). Empty list now = no tools; migration 000116 fills empty lists for smart-reasoning agents in the DB. | neutral | high |
| a77d83fe0 (#4300) RRF settings | Frontend only; `retrieval_config.go` / `knowledgebase_search_fusion.go` unchanged. Defaults k=60, vector 0.7, keyword 0.3; popover saves only changed fields. | neutral | high |
| 98e9dc078 MMR | Speed-up only (sparse postings, same Jaccard). MMR already on inside rerank, λ=0.7, k=RerankTopK, unchanged. | neutral | high |
| 36c40453f (#4309) | Regexps hoisted, identical patterns. | neutral | high |
| 65f88f412 (#4013) image hits in rerank | Gated on `image_vector` hits / image-capable reranker; we have no image chunks and generic has no `ImageField`. | neutral | high |
| 8c188986a (#4659) | Embedding group key `name|baseURL|dim`; both KBs share `builtin-omlx-embedding`. | neutral | high |
| 8317220bc (#4530), 8125ed250 (#4087), 1b2413256 (#4315) | Graph off; reference metadata only; assistant-only rerank fallback. | neutral | high |
| 9110cb2da (#4502) pg_search score function | Probes once; on our v0.22.6 it returns `paradedb.score` → same SQL. | neutral | high |
| 6e91b671e (#4096) generated questions | Both KBs count as "off" → extra `NOT (...)` predicate in vector+BM25 SQL and one extra KB lookup per rerank; 0 such rows → identical results. | neutral | high |
| dacb9c264 (#4822) workspace defaults | Only when an agent has no `model_id`; ours set one. Rerank auto-detect still finds our only rerank model. | neutral | high |
| Rerank 81f0dc2d3 (#4518), 1bcc004a5 (#4521), cfb2dda03 (#4701), e5f9f9dea | generic → Cohere client, default `score_scale` = probability = raw score passed through, unchanged. Threshold still our 0.02 vs raw `/rerank` score; `DefaultThreshold`/`FallbackMinScore` unchanged. #4518 adds bare-array tolerance; #4521 keeps fenced code verbatim (our texts have ~no fences); #4701 labels/docs only; e5f9f9dea new vendor. | neutral | high |
| 0466c294e idle timeout covers stream setup | Watchdog 120 s (`defaultLLMStallTimeout`, `const.go:38`; override `WEKNORA_AGENT_LLM_TIMEOUT` or agent `llm_call_timeout`), reset per received chunk incl. thinking; compaction same 120 s; transport ceiling `WEKNORA_LLM_STREAM_TIMEOUT_SECONDS` 600 s. A 7–10 s (or 30 s at 30k tokens) prefill is far below; trips only if someone sets the env to ≤10 s. (`.env` not read, per rules.) | neutral | high |
| aa58192f8 (#4755) concurrency leases | Bug fix: heartbeat uses `ZAddXX`, so a released lease can't be revived (could hold a phantom slot up to 30 s, cap 3 acting like 2). No new defaults; cap still our `max_concurrency: 3` per model id. | slightly better | high |
| cf079b8dc Retry-After | Wait `max(attempt×1 s, Retry-After)`, Retry-After capped 30 s, 2 retries on 408/429/5xx. oMLX sends `Retry-After: 1` only on 503 queue-full → waits stay 1–2 s. | neutral | high |
| 09b9c98d5 (#4491) session identity | Headers only (`User-Agent`, `X-Conversation-ID`, `session_id`, `x-session-affinity`); body unchanged (`prompt_cache_key` already sent). oMLX ignores them. | neutral | high |
| ea7cf8d5d (#3605) empty content on tool-call turns | Now `"content": ""` instead of omitted. Qwen3.6 template renders both the same → same tokens, prompt cache intact. `reasoning_content` not echoed (unchanged, off). | neutral | high |
| c8c840607 + bb73a1524 DSML | Triggers only on `<｜DSML｜`/`<|DSML|`; Qwen never emits it. A trailing partial marker is held one chunk, released at finish; no text lost. | neutral | high |
| 93ec8dad0 (#4593), 38621dba8 (#4255), cdd70b35d (#4253), 1451b5df4 | oMLX always sends tool-call index; SSE one line per event; JSON field extractor only for live tool view; Ollama only. | neutral | high |
| b3fa2d9c4 (#4589), 7298da67a (#4681), 1d328a960 (#4672), 194bffbb0 (#4203), 1fc00cdc0 (#4432) | z.ai stop reason; overflow recovery; attachments only when present (+1 DB lookup/run); web_fetch budget (web search off). | neutral | high |

## D. Prompts (item 5)

- Quick answer uses `default_kb` + `default_context`; `rewrite.yaml`, `intent_prompts.yaml`, `fallback.yaml`, `keywords_extraction.yaml`, `generate_summary.yaml`: **all unchanged** in the range. Go-side `query_expansion.go` / `query_understand.go` changes carry no prompt text.
- Smart reasoning (`system_prompt: ""`, rag-qa) uses `progressive_rag_agent` in `agent_system_prompt.yaml`. Its only change is the handle syntax line (`read_document(id=chunk://N, context=k)`, `read_document(id=doc://N)`), from eaa8eda5f (B1). The other hunks are a new `weknora_assistant` template and wiki_fixer/wiki_researcher wording; we don't use them.
- `generate_session_title.yaml` (1a510d096, #4465): shorter titles; no effect on answers.
- `internal/agent/prompts.go`: sandbox/page-context text only.
- Code-side prompt text that does change: the protocol prompt + tool descriptions (B1), the subset note (B2), the empty-reply/runtime notices (B3/B4), the collaboration block (A5, UI only), and `ask_user` (A4).
- The fork changed no files under `config/prompt_templates`; `grounding_prompt.go` is untouched upstream.

## E. Merge conflicts to expect (agent + config)

- `engine.go` `loopGuards`: upstream adds `pendingRuntimeNotice`, `childAnswerRevised` next to our embedded `forkGuards`.
- `engine.go` `runReActIteration`: upstream collaboration poll where our `endToolsNearBudget` sits; runtime-notice lines next to `e.holdAnswer = …`.
- `observe.go` `analyzeResponse`: same line, ours `&& !e.holdAnswer`, upstream `&& !e.holdCollaborationAnswer` → keep both.
- `think.go`: our `ToolChoice` next to upstream `RuntimeNotice`; upstream early return for `holdCollaborationAnswer` at the top of `emitAnswer` (where our held-answer logic lives).
- `act.go` `runToolCall`: wrapped by new `runToolCallAnswered`.
- `config/builtin_agents.yaml`: `ask_user` next to `web_search_enabled` (A4).
- Uncommitted keyword reserve: `agent/tools/search_knowledge.go` comment lines changed upstream (`cN` → `chunk://N`), small textual conflict; `knowledgebase_search.go`, `chat_pipeline/search.go`, `types/search.go` apply cleanly. With keyword retrieval failing (A3) the reserve does nothing.
- `modelcontext/model_output.go` `matchAddsToContent` fork patch: context unchanged upstream, applies cleanly.

## F. Eval harness follow-ups (fork side, after the merge)

1. Strip `weknora://…` links and literal `<ref …/>` from the scored answer in `eval.py:206` (B1, B5), or count them as a regression signal on purpose.
2. Grep backend logs for keyword-retrieval WARNs before trusting a run (A3).
3. The eval is blind to web-only behavior: collaboration (A5) and attended `ask_user` (A4). Do one manual UI check with a web login.
4. Rerun both KBs on both agents: B1 and B2 change the prompt; B3/B4 change the retry/synthesis paths that the fork's checks exercise.
