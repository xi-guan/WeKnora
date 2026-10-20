package agent

import (
	"context"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// q033 "Basera" (cut after 2 tokens) and q040 (one passage copied): with no words of its own a reply passed every check
func TestExecuteSearchesAgainWhenTheReplyHasNoWordsOfItsOwn(t *testing.T) {
	for name, reply := range map[string]string{
		"cut":    "Basera",
		"copied": "「Vid förmaksfladder är lyckandefrekvensen hög och riskerna låga, vilket gör att ingreppet bör övervägas tidigt. ...」",
	} {
		t.Run(name, func(t *testing.T) {
			answer := "赵玉真强行逼出梨花针后, 死于「神游剑气反噬」。"
			tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
			model := &phraseChat{
				mockChat: &mockChat{responses: []mockResponse{
					{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: reply, Done: true, FinishReason: "stop"}}},
					{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: answer, Done: true, FinishReason: "stop"}}},
				}},
				reply: "赵玉真 死因\n道剑仙 陨落",
			}
			engine := newTestEngine(t, model.mockChat)
			engine.chatModel = model
			engine.toolRegistry = agenttools.NewToolRegistry()
			engine.toolRegistry.RegisterTool(tool)

			state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
			require.NoError(t, err)

			require.Equal(t, "赵玉真是怎么死的?", tool.queries[0])
			require.ElementsMatch(t, []string{"赵玉真 死因", "道剑仙 陨落"}, tool.queries[1:], "then other words for the question")
			require.Len(t, model.calls, 2)
			check := model.calls[1][len(model.calls[1])-1]
			require.Equal(t, "user", check.Role)
			require.Contains(t, check.Content, "the user does not see it")
			require.Contains(t, check.Content, "not the language of this message")
			require.Contains(t, check.Content, "神游剑气反噬", "the new search results come with it")

			require.Equal(t, answer, state.FinalAnswer)
			require.Equal(t, "answer_check_0", state.RoundSteps[1].ToolCalls[0].ID, "the search moves the reply out of the answer area")
		})
	}
}

func TestOwnWordCount(t *testing.T) {
	for text, want := range map[string]int{
		"Basera":                   1,
		"「Vid förmaksfladder ...」": 0,
		"他死于神游剑气反噬。":               9,
		"Ja, enligt 「källan」 <kb doc=\"a\" chunk_id=\"b\" />": 2,
	} {
		require.Equal(t, want, ownWordCount(text), text)
	}
}
