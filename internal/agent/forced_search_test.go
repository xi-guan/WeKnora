package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// searchStubTool stands in for search_knowledge and records the query it got.
type searchStubTool struct {
	countingTool
	mu      sync.Mutex
	queries []string
	counts  map[string]int // results per query, 10 when unset
}

func (t *searchStubTool) Execute(_ context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input agenttools.SearchKnowledgeInput
	if err := json.Unmarshal(args, &input); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.queries = append(t.queries, input.Query)
	count, ok := t.counts[input.Query]
	if !ok {
		count = 10
	}
	if count == 0 {
		return &types.ToolResult{Success: true, Output: "No matching chunks.", Data: map[string]interface{}{"count": 0}}, nil
	}
	return &types.ToolResult{Success: true, Output: "卷2-13: 赵玉真强行逼出梨花针, 神游剑气反噬而死。",
		Data: map[string]interface{}{"count": count}}, nil
}

// bad case b001: the model answered a follow-up from memory without any tool call
func TestExecuteSearchesKnowledgeBeforeTheFirstRound(t *testing.T) {
	for _, tc := range []struct {
		name      string
		history   []chat.Message
		query     string
		wantQuery string
	}{
		{name: "first turn", query: "赵玉真是怎么死的?", wantQuery: "赵玉真是怎么死的?"},
		{
			name: "no search phrases (mockChat.Chat fails): follow-up carries the previous question",
			history: []chat.Message{
				{Role: "user", Content: "赵玉真是怎么死的?"},
				{Role: "assistant", Content: "比剑平局后力竭而死。"},
			},
			query:     "等等, 这个对吗?",
			wantQuery: "赵玉真是怎么死的? 等等, 这个对吗?",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
				ResponseType: types.ResponseTypeAnswer, Content: "他死于神游剑气反噬。",
				Done: true, FinishReason: "stop",
			}}}}}
			engine := newTestEngine(t, model)
			engine.toolRegistry = agenttools.NewToolRegistry()
			engine.toolRegistry.RegisterTool(tool)

			state, err := engine.Execute(context.Background(), "session", "message", tc.query, tc.history)
			require.NoError(t, err)
			require.Equal(t, []string{tc.wantQuery}, tool.queries)

			require.Len(t, state.RoundSteps, 2, "the search is recorded as its own step before the answer")
			require.Len(t, state.RoundSteps[0].ToolCalls, 1)
			require.Equal(t, agenttools.ToolSearchKnowledge, state.RoundSteps[0].ToolCalls[0].Name)

			require.Len(t, model.calls, 1, "the search costs no model call")
			sent := model.calls[0]
			require.Equal(t, "user", sent[len(sent)-1].Role, "no synthetic assistant tool call reaches the provider")
			require.Contains(t, sent[len(sent)-1].Content, "神游剑气反噬")
		})
	}
}

// phraseChat answers the non-streaming search-phrase call and records its prompt.
type phraseChat struct {
	*mockChat
	reply        string
	prompts      []string
	temperatures []float64
}

func (m *phraseChat) Chat(_ context.Context, messages []chat.Message, opts *chat.ChatOptions) (*types.ChatResponse, error) {
	m.prompts = append(m.prompts, messages[len(messages)-1].Content)
	m.temperatures = append(m.temperatures, opts.Temperature)
	return &types.ChatResponse{Content: m.reply}, nil
}

// bad cases b003 (glued previous turn crowded out the topic), b004 (the question's wording missed the 13th sword)
func TestExecuteSearchesEachPhraseTheModelWrites(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &phraseChat{
		mockChat: &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
			ResponseType: types.ResponseTypeAnswer, Content: "道剑仙赵玉真「神游剑气反噬而死」。",
			Done: true, FinishReason: "stop",
		}}}}},
		reply: "1. 道剑仙 赵玉真\n- 五大剑仙 陨落\n\n3) 四大剑仙\n4. 金榜 剑仙",
	}
	engine := newTestEngine(t, model.mockChat, func(cfg *types.AgentConfig) { cfg.EnableSearchPhrases = true })
	engine.chatModel = model
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	history := []chat.Message{
		{Role: "user", Content: "那李长生 和 莫衣呢?"},
		{Role: "assistant", Content: "莫衣冠绝榜首。"},
	}
	state, err := engine.Execute(context.Background(), "session", "message", "那这里没有了道剑仙?", history)
	require.NoError(t, err)

	require.Len(t, model.prompts, 1)
	require.Contains(t, model.prompts[0], "那李长生 和 莫衣呢?", "the phrases resolve the follow-up from the earlier question")
	require.Contains(t, model.prompts[0], "那这里没有了道剑仙?")
	require.Greater(t, model.temperatures[0], 0.0, "a 0 temperature is not sent, and the server default drifted to other novels' names")
	require.ElementsMatch(t, []string{"那李长生 和 莫衣呢? 那这里没有了道剑仙?", "道剑仙 赵玉真", "五大剑仙 陨落", "四大剑仙"}, tool.queries,
		"today's query, then each phrase alone, list markers dropped, at most 3 phrases")

	require.Len(t, state.RoundSteps, 2, "the searches are one step before the answer")
	require.Len(t, state.RoundSteps[0].ToolCalls, 4)
	sent := model.calls[0]
	require.Equal(t, 4, strings.Count(sent[len(sent)-1].Content, "神游剑气反噬"), "every search result reaches the model")
}

// the phrases brought in an out-of-context dose chunk for the Swedish KB (q025), so they are per agent and off by default
func TestExecuteWritesNoSearchPhrasesUnlessEnabled(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &phraseChat{
		mockChat: &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
			ResponseType: types.ResponseTypeAnswer, Content: "他死于神游剑气反噬。",
			Done: true, FinishReason: "stop",
		}}}}},
		reply: "赵玉真 死因",
	}
	engine := newTestEngine(t, model.mockChat)
	engine.chatModel = model
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	_, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)
	require.Empty(t, model.prompts, "no phrase call")
	require.Equal(t, []string{"赵玉真是怎么死的?"}, tool.queries)
}

// q012 found nothing and q004 one unrelated passage, and the model then answered without searching again
func TestExecuteSearchesPhrasesWhenTheMessageFindsTooLittle(t *testing.T) {
	for _, found := range []int{0, 1} {
		t.Run(strconv.Itoa(found), func(t *testing.T) {
			tool := &searchStubTool{
				countingTool: *newCountingTool(agenttools.ToolSearchKnowledge),
				counts:       map[string]int{"赵玉真是怎么死的?": found},
			}
			model := &phraseChat{
				mockChat: &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
					ResponseType: types.ResponseTypeAnswer, Content: "他死于神游剑气反噬。",
					Done: true, FinishReason: "stop",
				}}}}},
				reply: "赵玉真 死因\n赵玉真是怎么死的?\n道剑仙 陨落",
			}
			engine := newTestEngine(t, model.mockChat)
			engine.chatModel = model
			engine.toolRegistry = agenttools.NewToolRegistry()
			engine.toolRegistry.RegisterTool(tool)

			state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
			require.NoError(t, err)
			require.Len(t, model.prompts, 1, "one phrase call, with the switch off")
			require.Equal(t, "赵玉真是怎么死的?", tool.queries[0], "the message is searched first")
			require.ElementsMatch(t, []string{"赵玉真 死因", "道剑仙 陨落"}, tool.queries[1:], "then each new phrase")

			require.Len(t, state.RoundSteps, 2, "the second search is in the same step")
			require.Len(t, state.RoundSteps[0].ToolCalls, 3)
			sent := model.calls[0]
			require.Equal(t, 2+found, strings.Count(sent[len(sent)-1].Content, "神游剑气反噬"), "every search result reaches the model")
			require.Contains(t, sent[len(sent)-1].Content, `"道剑仙 陨落"`, "the phrases are listed as queries")
		})
	}
}

// 9 of z008's 30 first-search passages repeated one another of its 3 searches in full
func TestForcedSearchGivesARepeatedPassageByIDOnly(t *testing.T) {
	tool := &passageSearchTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge), ranked: map[string][]string{
		"赵玉真是怎么死的?": {"chunk-1", "chunk-2"},
		"赵玉真 死因":    {"chunk-2", "chunk-3"},
		"道剑仙 陨落":    {"chunk-3", "chunk-1"},
	}}
	model := &phraseChat{
		mockChat: &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
			ResponseType: types.ResponseTypeAnswer, Content: "赵玉真死于「原文第1段」。", Done: true, FinishReason: "stop",
		}}}}},
		reply: "赵玉真 死因\n道剑仙 陨落",
	}
	engine := newTestEngine(t, model.mockChat, func(cfg *types.AgentConfig) { cfg.EnableSearchPhrases = true })
	engine.chatModel = model
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	_, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)

	sent := model.calls[0][len(model.calls[0])-1].Content
	for _, text := range []string{"原文第1段", "原文第2段", "原文第3段"} {
		require.Equal(t, 1, strings.Count(sent, text), "%s comes once", text)
	}
	require.Equal(t, 3, strings.Count(sent, `view="shown_earlier" />`), "each repeat keeps its place as an id")
	require.Contains(t, sent, "given in full earlier in this conversation under the same id")
}

func TestExecuteSkipsTheForcedSearchWithoutAKnowledgeTool(t *testing.T) {
	tool := newCountingTool("read_contract")
	model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
		ResponseType: types.ResponseTypeAnswer, Content: "你好", Done: true, FinishReason: "stop",
	}}}}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	state, err := engine.Execute(context.Background(), "session", "message", "你好", nil)
	require.NoError(t, err)
	require.Zero(t, tool.calls)
	require.Len(t, state.RoundSteps, 1)
}
