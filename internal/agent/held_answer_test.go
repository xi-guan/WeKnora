package agent

import (
	"context"
	"strings"
	"sync"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// stepAndAnswerRecorder keeps the text sent to the answer area apart from the text sent to the steps
type stepAndAnswerRecorder struct {
	mu      sync.Mutex
	answer  strings.Builder
	step    strings.Builder
	answers int // answer events with text
}

func (r *stepAndAnswerRecorder) attach(bus *event.EventBus) {
	bus.On(event.EventAgentFinalAnswer, func(_ context.Context, evt event.Event) error {
		data := evt.Data.(event.AgentFinalAnswerData)
		r.mu.Lock()
		defer r.mu.Unlock()
		if data.Content != "" {
			r.answers++
		}
		r.answer.WriteString(data.Content)
		return nil
	})
	bus.On(event.EventAgentThought, func(_ context.Context, evt event.Event) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.step.WriteString(evt.Data.(event.AgentThoughtData).Content)
		return nil
	})
}

func newCheckedTestEngine(t *testing.T, replies ...string) (*AgentEngine, *mockChat, *stepAndAnswerRecorder) {
	t.Helper()
	model := &mockChat{}
	for _, reply := range replies {
		model.responses = append(model.responses, mockResponse{chunks: []types.StreamResponse{
			{ResponseType: types.ResponseTypeAnswer, Content: reply, Done: true, FinishReason: "stop"}}})
	}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(&searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)})
	recorder := &stepAndAnswerRecorder{}
	recorder.attach(engine.eventBus)
	return engine, model, recorder
}

// user 2026-10-14: the draft showed as the answer, shrank into the steps when the quote round searched, then the rewrite showed
func TestExecuteStreamsTheDraftAsAStepWhenTheQuoteRoundRewritesIt(t *testing.T) {
	draft := "赵玉真死前曾与姬千凡比剑, 打成平局后力竭而亡。"
	rewrite := "赵玉真死于「神游剑气反噬」。"
	engine, model, recorder := newCheckedTestEngine(t, draft, rewrite)

	state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 2, "the quote round asked for the answer again")
	require.Equal(t, rewrite, state.FinalAnswer)
	require.Equal(t, rewrite, recorder.answer.String(), "only the checked answer reaches the answer area")
	require.Contains(t, recorder.step.String(), draft, "the draft streamed as a step")
}

func TestExecuteSendsADraftTheChecksPassAsTheAnswerOnce(t *testing.T) {
	draft := "赵玉真死于「神游剑气反噬」。"
	engine, model, recorder := newCheckedTestEngine(t, draft)

	state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 1, "nothing to rewrite")
	require.Equal(t, draft, state.FinalAnswer)
	require.Equal(t, draft, recorder.answer.String())
	require.Equal(t, 1, recorder.answers, "sent whole after the checks, not streamed")
	require.Equal(t, draft, recorder.step.String(), "streamed as a step while the checks ran")
}
