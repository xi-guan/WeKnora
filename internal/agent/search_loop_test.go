package agent

import (
	"context"
	"strings"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func searchCall(id, args string) mockResponse {
	return mockResponse{chunks: []types.StreamResponse{{
		ResponseType: types.ResponseTypeAnswer,
		ToolCalls: []types.LLMToolCall{{ID: id, Type: "function",
			Function: types.FunctionCall{Name: agenttools.ToolSearchKnowledge, Arguments: args}}},
		Done: true, FinishReason: "tool_calls",
	}}}
}

func answer(text string) mockResponse {
	return mockResponse{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: text, Done: true, FinishReason: "stop"}}}
}

// q046 `093154`: the model sent the same search 18 times in a row and ended on half a sentence at round 34
func TestExecuteDoesNotRunTheSameSearchAgain(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		searchCall("call_1", `{"query":"dupilumab dupixent","limit":30}`),
		searchCall("call_2", `{"limit":30,"query":"dupilumab dupixent"}`),
		answer("知识库只写到「神游剑气反噬而死」, 没有写 dupilumab 的剂量。"),
	}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	state, err := engine.Execute(context.Background(), "session", "message", "dupilumab 的剂量是多少?", nil)
	require.NoError(t, err)

	require.Equal(t, []string{"dupilumab 的剂量是多少?", "dupilumab dupixent"}, tool.queries, "the repeat is not run")
	last := model.calls[2][len(model.calls[2])-1]
	require.Equal(t, "tool", last.Role)
	require.Contains(t, last.Content, "already ran in round 2", "the forced search is round 1")
	require.Contains(t, last.Content, "say what the knowledge base does not state")
	require.False(t, state.RoundSteps[2].ToolCalls[0].Result.Success)
}

// q044: 47 list_documents ended at the 50-step limit in handleMaxIterations, whose answer no check saw
func TestExecuteAnswersWithoutToolsBeforeTheLimitAndStillChecks(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		searchCall("call_1", `{"query":"萧瑟 电视剧 演员"}`),
		answer("萧瑟由演员罗云熙饰演, 这是公开资料。"),
		answer("知识库没有写电视剧由谁饰演。"),
	}}
	engine := newTestEngine(t, model)
	engine.config.MaxIterations = 4 // forced search, one search of its own, the answer, the check
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	state, err := engine.Execute(context.Background(), "session", "message", "萧瑟是由哪位演员饰演的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 3, "no synthesis after the loop: the answer round already answered")
	require.NotEmpty(t, model.opts[0].Tools)
	require.Empty(t, model.opts[0].ToolChoice)
	require.Equal(t, model.opts[0].Tools, model.opts[1].Tools, "the same tools keep the prompt prefix the cache holds")
	require.Equal(t, "none", model.opts[1].ToolChoice, "one round to answer and one for the check stay within the 4")
	require.Equal(t, "none", model.opts[2].ToolChoice)
	ended := model.calls[1][len(model.calls[1])-1]
	require.Equal(t, "user", ended.Role)
	require.Contains(t, ended.Content, "Tool execution has ended")
	require.Contains(t, tool.queries, "萧瑟由演员罗云熙饰演, 这是公开资料。", "the quote round still searched")
	require.True(t, strings.HasPrefix(state.FinalAnswer, "知识库没有写电视剧由谁饰演。"), state.FinalAnswer)
}

// tool_choice "none" is a request some providers drop, so a call in the last rounds must not run
func TestExecuteRunsNoToolCallAfterToolsEnded(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		searchCall("call_1", `{"query":"萧瑟 电视剧 演员"}`),
		searchCall("call_2", `{"query":"萧瑟 演员表"}`),
		answer("知识库没有写电视剧由谁饰演。"),
		answer("知识库没有写电视剧由谁饰演。"),
	}}
	engine := newTestEngine(t, model)
	engine.config.MaxIterations = 4
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	state, err := engine.Execute(context.Background(), "session", "message", "萧瑟是由哪位演员饰演的?", nil)
	require.NoError(t, err)

	require.NotContains(t, tool.queries, "萧瑟 演员表")
	require.True(t, strings.HasPrefix(state.FinalAnswer, "知识库没有写电视剧由谁饰演。"), state.FinalAnswer)
}
