package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// the fork's per-turn engine state lives here, embedded in AgentEngine, so upstream's struct gains one line only
type forkTurn struct {
	groundingModel chat.Chat // span detector for the answer check; nil = number check
	// ranCalls holds the round of each knowledge-base call that succeeded this turn, keyed by tool and arguments
	ranCalls   map[string]int
	ranCallsMu sync.Mutex
	// toolChoice is "none" once the last rounds of the budget may no longer call tools
	toolChoice string
	// holdAnswer is set for a round whose answer a check may still replace: its text streams as a step
	holdAnswer bool
}

// one check of each kind per turn; embedded in loopGuards
type forkGuards struct {
	// numbersChecked records that this turn already had its one number or grounding check.
	numbersChecked bool
	// quotesChecked records that this turn already had its one quote round.
	quotesChecked bool
	// answerChecked records that this turn already asked again for a reply with no words of its own.
	answerChecked bool
	// toolsEnded records that the last rounds of the budget already got toolsEndedMessage.
	toolsEnded bool
}

// toolsEndedMessage asks for the answer once no tool can run any more.
const toolsEndedMessage = "Tool execution has ended for this run. Respond to the current task, including " +
	"the latest user corrections and source restrictions in the conversation. Base claims on " +
	"the evidence actually obtained; distinguish completed work from remaining work and explain " +
	"any missing evidence. Use the user's requested language and format. Do not claim that an " +
	"unperformed action succeeded."

// endToolsNearBudget: q044, past the limit handleMaxIterations answers unchecked, so the last two rounds answer and check without tools
func (e *AgentEngine) endToolsNearBudget(state *types.AgentState, guards *loopGuards, messagesPtr *[]chat.Message) {
	// a budget under 3 has no tool round before the last two, so it keeps upstream's tools-then-synthesis path
	if e.config != nil && e.config.MaxIterations > 0 && e.config.MaxIterations < 3 {
		return
	}
	if e.withinIterationBudget(state.CurrentRound + 2) {
		return
	}
	// the tools stay listed so the prompt keeps the prefix the cache holds; tool_choice "none" forbids calls
	e.toolChoice = "none"
	if !guards.toolsEnded {
		guards.toolsEnded = true
		*messagesPtr = append(*messagesPtr, chat.Message{Role: "user", Content: toolsEndedMessage})
	}
}

// dropCallsPastBudget: a provider that ignores tool_choice "none" must not run tools past the budget either
func (e *AgentEngine) dropCallsPastBudget(ctx context.Context, round int, response *types.ChatResponse) {
	if e.toolChoice == "none" && len(response.ToolCalls) > 0 {
		logger.Warnf(ctx, "[Agent][Round-%d] Dropping %d tool calls sent despite tool_choice none",
			round, len(response.ToolCalls))
		response.ToolCalls = nil
	}
}

// runAnswerChecks runs this turn's checks on a final answer; true means a check continued the turn
func (e *AgentEngine) runAnswerChecks(
	ctx context.Context, state *types.AgentState, messagesPtr *[]chat.Message, verdict *responseVerdict,
	guards *loopGuards, query string, nextRound int, sessionID, assistantMessageID string,
) bool {
	// re-read before each check: a check that lets the answer through may still have changed the verdict
	open := func() bool { return !verdict.truncated && e.withinIterationBudget(nextRound) }
	// a retry, not a rewrite: the reply had nothing to drift from, so both checks still follow
	if !guards.answerChecked && open() {
		guards.answerChecked = true
		if e.checkAnswered(ctx, state, messagesPtr, verdict, query, sessionID, assistantMessageID) {
			return true
		}
	}
	// q043: the 35B answered "90 dagar" from memory; prompt rules did not stop it
	if !guards.numbersChecked && open() {
		guards.numbersChecked = true
		// the detector also catches made-up names and flagged none of the number check's 7 false stops
		if e.groundingModel != nil {
			if e.checkGrounding(ctx, state, messagesPtr, verdict, query, sessionID, assistantMessageID) {
				guards.quotesChecked = true // one rewrite per turn: each can drift (15-2: 4 of 70 into English)
				return true
			}
		} else if e.checkNumbers(ctx, state, messagesPtr, verdict, sessionID, assistantMessageID) {
			guards.quotesChecked = true
			return true
		}
	}
	// z014: the detector passed an actor no passage names; asked again with the quote rule, the model declined
	if !guards.quotesChecked && open() {
		guards.quotesChecked = true
		if e.checkQuotes(ctx, state, messagesPtr, verdict, sessionID, assistantMessageID) {
			return true
		}
	}
	return false
}

// releaseCheckedAnswer sends a held answer and appends the quote-check footer once no check continues the turn
func (e *AgentEngine) releaseCheckedAnswer(ctx context.Context, sessionID string, verdict *responseVerdict, messages []chat.Message) {
	e.sendHeldAnswer(ctx, sessionID, verdict)
	if note := quoteCheckNote(verdict.finalAnswer, retrievedText(messages)); note != "" {
		_ = e.eventBus.Emit(ctx, event.Event{
			ID:        verdict.answerID,
			Type:      event.EventAgentFinalAnswer,
			SessionID: sessionID,
			Data:      event.AgentFinalAnswerData{Content: note},
		})
		verdict.finalAnswer += note
	}
}

// repeatedCallError answers a knowledge-base call that already succeeded this turn with the same arguments.
const repeatedCallError = "Not run: this exact call already ran in round %d of this turn and would return the same result. " +
	"Do not repeat it. Search with other words, or answer with what you found and say what the knowledge base does not state."

// repeatedCall: q046, one search sent 18 times in a row; the same knowledge-base call returns the same within a turn.
// It returns the call's key ("" for other tools) and, for a repeat, the failed call to return instead of running it.
func (e *AgentEngine) repeatedCall(ctx context.Context, toolTag string, tc types.LLMToolCall, args map[string]any) (string, *types.ToolCall) {
	if !kbToolNames[tc.Function.Name] {
		return "", nil
	}
	key := callKey(tc.Function.Name, args)
	e.ranCallsMu.Lock()
	ranIn, ok := e.ranCalls[key]
	e.ranCallsMu.Unlock()
	if !ok {
		return key, nil
	}
	logger.Infof(ctx, "%s Same call already ran in round %d; not running it again", toolTag, ranIn)
	return key, &types.ToolCall{
		ID:               tc.ID,
		Name:             tc.Function.Name,
		Args:             args,
		ProviderMetadata: tc.ProviderMetadata,
		Result:           &types.ToolResult{Success: false, Error: fmt.Sprintf(repeatedCallError, ranIn)},
	}
}

// recordKBCall remembers a successful knowledge-base call; a failed call may succeed when retried
func (e *AgentEngine) recordKBCall(key string, round int, success bool) {
	if key == "" || !success {
		return
	}
	e.ranCallsMu.Lock()
	defer e.ranCallsMu.Unlock()
	if e.ranCalls == nil {
		e.ranCalls = make(map[string]int)
	}
	if _, ok := e.ranCalls[key]; !ok {
		e.ranCalls[key] = round
	}
}

// callKey names a call by tool and arguments; json.Marshal sorts the keys, so their order does not matter.
func callKey(name string, args map[string]any) string {
	b, _ := json.Marshal(args)
	return name + string(b)
}
