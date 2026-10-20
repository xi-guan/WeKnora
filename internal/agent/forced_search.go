package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

const forcedSearchQueryRunes = 200 // attachments and long pastes would drown the question

const forcedSearchMaxPhrases = 3

const forcedSearchEarlierMessages = 3 // enough to resolve "this" in a follow-up without a long history in every call

const forcedSearchRetryBelow = 2 // q012 got no passage and q004 one unrelated one; the model then answered without searching again

const forcedSearchPhrasesPrompt = `Write search queries for a knowledge base search engine, to find the passages that answer the user's latest message.

Rules:
- 2 to 3 queries, one per line, nothing else.
- Write them in the language of the user's message.
- Each query must stand alone: replace words like "this", "he" or "that" with the names they refer to in the earlier messages.
- Use the words the source text itself would likely contain, not the wording of the question.
- If the message asks about several things or a list, give one query per thing or part.

Earlier messages from the user:
%s

Latest message:
%s`

var phraseListMarker = regexp.MustCompile(`^\s*(?:[-*•]|\d+[.)、])\s*`)

const forcedSearchContext = "\n\n<forced_search>\nThe system searched the bound knowledge bases " +
	"for this message before your first step (queries: %s).%s Results:\n%s\n" +
	"Answer knowledge-base questions from these results or further tool calls, not from memory. " +
	"Search again or read documents when these results do not cover the question.\n</forced_search>"

// the grounding prompt alone did not stop models answering from memory; a synthetic assistant tool call would break signed reasoning (Claude)
func (e *AgentEngine) runForcedSearch(
	ctx context.Context, state *types.AgentState, messages []chat.Message,
	query string, history []chat.Message, sessionID, messageID string,
) []chat.Message {
	if e.toolRegistry == nil || len(messages) == 0 || messages[len(messages)-1].Role != "user" {
		return messages
	}
	if _, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge); err != nil {
		return messages
	}
	// the message's own query stays: phrases alone lost facts the whole question found (z010, q025)
	var searchQueries []string
	if searchQuery := forcedSearchQuery(query, history); searchQuery != "" {
		searchQueries = append(searchQueries, searchQuery)
	}
	if e.config.EnableSearchPhrases {
		searchQueries = appendNewQueries(searchQueries, e.forcedSearchPhrases(ctx, query, history))
	}
	if len(searchQueries) == 0 {
		return messages
	}

	calls, quoted := forcedSearchCalls(searchQueries, 0)
	if len(calls) == 0 {
		return messages
	}

	step := types.AgentStep{
		Iteration: state.CurrentRound,
		ToolCalls: make([]types.ToolCall, 0, len(calls)),
		Timestamp: time.Now(),
	}
	e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: calls}, &step, state.CurrentRound, sessionID, messageID)
	if !e.config.EnableSearchPhrases && forcedSearchHits(step.ToolCalls) < forcedSearchRetryBelow {
		searched := len(searchQueries)
		searchQueries = appendNewQueries(searchQueries, e.forcedSearchPhrases(ctx, query, history))
		if retryCalls, retryQuoted := forcedSearchCalls(searchQueries[searched:], searched); len(retryCalls) > 0 {
			e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: retryCalls}, &step, state.CurrentRound, sessionID, messageID)
			quoted = append(quoted, retryQuoted...)
		}
	}
	state.RoundSteps = append(state.RoundSteps, step)
	state.CurrentRound++

	results := make([]string, 0, len(step.ToolCalls))
	for _, call := range step.ToolCalls {
		results = append(results, e.modelContext.ModelToolResultForTool(agenttools.ToolSearchKnowledge, call.Result))
	}
	note := ""
	if pointToShownPassages(results, "") > 0 {
		note = shownEarlierNote
	}
	messages[len(messages)-1].Content += fmt.Sprintf(forcedSearchContext, strings.Join(quoted, ", "), note, strings.Join(results, "\n\n"))
	return messages
}

func forcedSearchCalls(searchQueries []string, firstID int) ([]types.LLMToolCall, []string) {
	calls := make([]types.LLMToolCall, 0, len(searchQueries))
	quoted := make([]string, 0, len(searchQueries))
	for i, searchQuery := range searchQueries {
		args, err := json.Marshal(agenttools.SearchKnowledgeInput{Query: searchQuery})
		if err != nil {
			continue
		}
		calls = append(calls, types.LLMToolCall{
			ID:   fmt.Sprintf("forced_search_%d", firstID+i),
			Type: "function",
			Function: types.FunctionCall{
				Name:      agenttools.ToolSearchKnowledge,
				Arguments: string(args),
			},
		})
		quoted = append(quoted, strconv.Quote(searchQuery))
	}
	return calls, quoted
}

func forcedSearchHits(calls []types.ToolCall) int {
	hits := 0
	for _, call := range calls {
		if call.Result == nil {
			continue
		}
		if count, ok := call.Result.Data["count"].(int); ok {
			hits += count
		}
	}
	return hits
}

func appendNewQueries(searchQueries, phrases []string) []string {
	for _, phrase := range phrases {
		if !slices.Contains(searchQueries, phrase) {
			searchQueries = append(searchQueries, phrase)
		}
	}
	return searchQueries
}

// the question's own wording missed list items (b004) and a glued previous turn crowded out the topic (b003)
func (e *AgentEngine) forcedSearchPhrases(ctx context.Context, query string, history []chat.Message) []string {
	var earlier []string
	for _, msg := range history {
		if text := firstRunes(strings.TrimSpace(msg.Content), forcedSearchQueryRunes); msg.Role == "user" && text != "" {
			earlier = append(earlier, text)
		}
	}
	if len(earlier) > forcedSearchEarlierMessages {
		earlier = earlier[len(earlier)-forcedSearchEarlierMessages:]
	}
	if len(earlier) == 0 {
		earlier = []string{"(none)"}
	}
	prompt := fmt.Sprintf(forcedSearchPhrasesPrompt, strings.Join(earlier, "\n"), firstRunes(strings.TrimSpace(query), forcedSearchQueryRunes))

	thinking := false
	// 0 is not sent (`openaicompletions/request.go:268`); the server default wrote names from other novels
	resp, err := e.chatModel.Chat(types.WithLLMCallMetadata(ctx, "forced_search_phrases", ""),
		[]chat.Message{{Role: "user", Content: prompt}},
		&chat.ChatOptions{Temperature: 0.01, MaxCompletionTokens: 512, Thinking: &thinking})
	if err != nil || resp == nil {
		logger.Warnf(ctx, "[Agent][ForcedSearch] no search phrases, searching with the message: %v", err)
		return nil
	}
	var phrases []string
	for _, line := range strings.Split(resp.Content, "\n") {
		phrase := strings.Trim(strings.TrimSpace(phraseListMarker.ReplaceAllString(line, "")), `"`)
		if phrase != "" && len(phrases) < forcedSearchMaxPhrases {
			phrases = append(phrases, firstRunes(phrase, forcedSearchQueryRunes))
		}
	}
	return phrases
}

// the agent path has no query rewrite, and a follow-up like "is that right?" alone retrieves nothing
func forcedSearchQuery(query string, history []chat.Message) string {
	searchQuery := firstRunes(strings.TrimSpace(query), forcedSearchQueryRunes)
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "user" {
			continue
		}
		if previous := firstRunes(strings.TrimSpace(history[i].Content), forcedSearchQueryRunes); previous != "" {
			searchQuery = strings.TrimSpace(previous + " " + searchQuery)
		}
		break
	}
	return searchQuery
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
