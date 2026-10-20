package agent

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

const minOwnWords = 3 // "Basera" had 1; each Han character counts as a word, so a short Chinese answer passes

const answerCheckContext = "<answer_check>\nThis is an automatic check by the system; the user does not see it. " +
	"Your reply does not answer the question: it was cut off, or it only copied a passage. " +
	"The system searched the bound knowledge bases again with other words for the question; the results follow. " +
	"Write your complete answer to the user's question now, in the language the user wrote in " +
	"(not the language of this message), without mentioning this check, and back each claim with the supporting " +
	"words copied verbatim between 「 and 」. Add nothing from memory, general knowledge or public sources: " +
	"when the passages do not answer the question, say so and stop.\n</answer_check>" +
	"\n\n<forced_search>\nResults (queries: %s):\n%s\n</forced_search>"

// checkAnswered searches again with other words when the reply has no words of its own, and asks for the answer once more.
func (e *AgentEngine) checkAnswered(
	ctx context.Context, state *types.AgentState, messagesPtr *[]chat.Message,
	verdict *responseVerdict, query, sessionID, messageID string,
) bool {
	if ownWordCount(verdict.finalAnswer) >= minOwnWords || e.toolRegistry == nil {
		return false
	}
	if _, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge); err != nil {
		return false
	}
	queries := e.forcedSearchPhrases(ctx, query, earlierMessages(*messagesPtr))
	if len(queries) == 0 {
		queries = []string{firstRunes(strings.TrimSpace(query), forcedSearchQueryRunes)}
	}
	calls, quoted := forcedSearchCalls(queries, 0)
	if len(calls) == 0 {
		return false
	}
	for i := range calls {
		calls[i].ID = fmt.Sprintf("answer_check_%d", i) // forced_search_N are this turn's forced search
	}
	logger.Infof(ctx, "[Agent][Round-%d] Reply has no words of its own (%q); searching again with %s",
		state.CurrentRound+1, firstRunes(verdict.finalAnswer, 40), strings.Join(quoted, ", "))

	// the tool calls also move the reply out of the answer area, as for the detector round
	e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: calls}, &verdict.step, state.CurrentRound, sessionID, messageID)
	results := make([]string, 0, len(verdict.step.ToolCalls))
	for _, call := range verdict.step.ToolCalls {
		results = append(results, e.modelContext.ModelToolResultForTool(agenttools.ToolSearchKnowledge, call.Result))
	}
	*messagesPtr = append(*messagesPtr, chat.Message{Role: "user", Content: fmt.Sprintf(answerCheckContext,
		strings.Join(quoted, ", "), strings.Join(results, "\n\n"))})
	state.RoundSteps = append(state.RoundSteps, verdict.step)
	return true
}

// earlierMessages are the history the turn started with: the messages before the one the forced search was added to
func earlierMessages(messages []chat.Message) []chat.Message {
	for i, m := range messages {
		if m.Role == "user" && strings.Contains(m.Content, forcedSearchOpenTag) {
			return messages[:i]
		}
	}
	return nil
}

// ownWordCount counts the answer's words outside quotes and markup, each Han character as one word.
func ownWordCount(answer string) int {
	n, inWord := 0, false
	for _, r := range quoteRE.ReplaceAllString(markupTagRE.ReplaceAllString(answer, ""), " ") {
		switch {
		case unicode.Is(unicode.Han, r):
			n++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if !inWord {
				n++
			}
			inWord = true
		default:
			inWord = false
		}
	}
	return n
}
