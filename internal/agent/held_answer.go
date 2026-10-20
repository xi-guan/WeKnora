package agent

import (
	"context"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
)

// answerMayBeChecked mirrors the conditions under which the loop runs a check round after this round's answer.
func (e *AgentEngine) answerMayBeChecked(state *types.AgentState, guards *loopGuards) bool {
	// every check searches again, and each turn has one rewrite at most (quotesChecked is set by all of them)
	if guards.quotesChecked || e.toolRegistry == nil || !e.withinIterationBudget(state.CurrentRound+1) {
		return false
	}
	_, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge)
	return err == nil
}

// sendHeldAnswer sends an answer that streamed as a step once the checks let it through.
func (e *AgentEngine) sendHeldAnswer(ctx context.Context, sessionID string, verdict *responseVerdict) {
	if !verdict.held || verdict.finalAnswer == "" || e.eventBus == nil {
		return
	}
	_ = e.eventBus.Emit(ctx, event.Event{
		ID:        verdict.answerID,
		Type:      event.EventAgentFinalAnswer,
		SessionID: sessionID,
		Data:      event.AgentFinalAnswerData{Content: verdict.finalAnswer},
	})
}
