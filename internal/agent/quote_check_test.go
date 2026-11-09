package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/event"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

const quoteCheckSource = "卷2-05: 有暗河第一杀手执伞鬼，已经死了的前任大监浊清公公，还有那位雪落山庄的主人。"

func TestQuoteCheckNote(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answer  string
		sources string
		want    []string
		absent  []string
	}{
		{
			name:    "verbatim quote with different punctuation passes",
			answer:  "执伞鬼是暗河第一杀手: 「有暗河第一杀手执伞鬼, 已经死了的前任大监浊清公公」<kb doc=\"卷2-05\" chunk_id=\"c\" />",
			sources: quoteCheckSource,
		},
		{
			name:    "omission marks split a quote",
			answer:  "原文提到「有暗河第一杀手执伞鬼……前任大监浊清公公」。",
			sources: quoteCheckSource,
		},
		{
			name:    "invented quote",
			answer:  "原文说「伞仙姬千凡」。",
			sources: quoteCheckSource,
			want:    []string{"⚠ 原文核对", "找不到出处的引用: 「伞仙姬千凡」"},
		},
		{
			name:    "quote joined across a comma",
			answer:  "原文说「执伞鬼已经死了」。",
			sources: quoteCheckSource,
			want:    []string{"找不到出处的引用: 「执伞鬼已经死了」"},
		},
		{
			name:    "paragraph without a quote",
			answer:  "执伞鬼是暗河第一杀手「有暗河第一杀手执伞鬼」。\n\n执伞鬼的真名是姬千凡, 后来隐退江湖, 不知所终。",
			sources: quoteCheckSource,
			want:    []string{"没有附原文引用的段落 (1 段): \"执伞鬼的真名是姬千凡, 后来隐退江湖,…\""},
			absent:  []string{"找不到出处"},
		},
		{
			name:    "headings, lead-ins and short lines are not paragraphs",
			answer:  "## 反面角色\n\n以下是全书的反面角色:\n\n- **执伞鬼**\n- 暗河第一杀手「有暗河第一杀手执伞鬼」",
			sources: quoteCheckSource,
		},
		{
			// a summary restates what the answer quoted above; checking it again only costs a search
			name:    "a summary paragraph needs no quote of its own",
			answer:  "执伞鬼是暗河第一杀手「有暗河第一杀手执伞鬼」。\n\n**结论：执伞鬼是暗河最强的杀手, 无人能敌。**\n\nSammanfattningsvis är han den farligaste i Anhe.",
			sources: quoteCheckSource,
		},
		{
			name:    "paragraphs under a summary heading, until the next heading",
			answer:  "执伞鬼是暗河第一杀手「有暗河第一杀手执伞鬼」。\n\n## 小结\n\n执伞鬼是暗河最强的杀手, 后来隐退江湖。\n\n## 其他\n\n执伞鬼的真名是姬千凡, 后来隐退江湖, 不知所终。",
			sources: quoteCheckSource,
			want:    []string{"没有附原文引用的段落 (1 段): \"执伞鬼的真名是姬千凡, 后来隐退江湖,…\""},
			absent:  []string{"最强的杀手"},
		},
		{
			name:    "no quote at all",
			answer:  "执伞鬼的真名是姬千凡, 后来隐退江湖, 不知所终。",
			sources: quoteCheckSource,
			want:    []string{"本回答没有附任何原文引用, 内容无法核对。"},
			absent:  []string{"没有附原文引用的段落"},
		},
		{
			// the local model ignores the 「」 instruction and quotes with “” or ""
			name:    "curly and straight quotes count as quotes",
			answer:  "执伞鬼是暗河第一杀手: “有暗河第一杀手执伞鬼, 已经死了的前任大监浊清公公”。\n\n原文还提到他和\"那位雪落山庄的主人\"同列。",
			sources: quoteCheckSource,
		},
		{
			name:    "markdown bold inside a quote",
			answer:  "原文: “有暗河第一杀手**执伞鬼**，已经死了的前任大监浊清公公”。",
			sources: quoteCheckSource,
		},
		{
			name:    "invented straight quote",
			answer:  "原文说\"伞仙姬千凡就是执伞鬼\"。",
			sources: quoteCheckSource,
			want:    []string{"找不到出处的引用: 「伞仙姬千凡就是执伞鬼」"},
		},
		{
			name:    "a short quoted term is a name, not a quote",
			answer:  "执伞鬼又叫\"伞仙\", 后来隐退江湖, 不知所终。",
			sources: quoteCheckSource,
			want:    []string{"本回答没有附任何原文引用, 内容无法核对。"},
			absent:  []string{"找不到出处"},
		},
		{
			// b003 replay: the chunk and KB ids were listed as quotes not found
			name:    "attributes of a citation tag are not quotes",
			answer:  "<kb doc=\"卷2-05 第五章 雷门.md\" chunk_id=\"d18ea05c-3a6d-4744-86f9-86295170fb09\" kb_id=\"2aecccb5-a9e9-472a-bfeb-406ccf809ec9\" />\n\n执伞鬼是暗河第一杀手: 「有暗河第一杀手执伞鬼」",
			sources: quoteCheckSource,
		},
		{
			// the quote round searches with the answer's own lines, and results echo the query
			name:    "a search query echoed in the results is no source",
			answer:  "原文说「萧瑟由演员罗云熙饰演」。",
			sources: "<search_results count=\"1\">\n<query>萧瑟由演员罗云熙饰演</query>\n<chunk chunk_id=\"c\">\n<content>" + quoteCheckSource + "</content>\n</chunk>\n</search_results>",
			want:    []string{"找不到出处的引用: 「萧瑟由演员罗云熙饰演」"},
		},
		{
			name:   "nothing retrieved, nothing to check",
			answer: "你好, 有什么可以帮你?",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			note := quoteCheckNote(tc.answer, tc.sources)
			if len(tc.want) == 0 {
				require.Empty(t, note)
				return
			}
			for _, want := range tc.want {
				require.Contains(t, note, want)
			}
			for _, absent := range tc.absent {
				require.NotContains(t, note, absent)
			}
		})
	}
}

// bad case b002 turn 2: the model agreed with the user's doubt and added a name the book never mentions
func TestExecuteAppendsTheQuoteCheckToTheAnswer(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	answer := types.StreamResponse{
		ResponseType: types.ResponseTypeAnswer,
		Content:      "赵玉真死于「神游剑气反噬」。\n\n他死前曾与姬千凡比剑, 打成平局后力竭而亡。",
		Done:         true, FinishReason: "stop",
	}
	// the quote round asks once; a rewrite that still lacks the quote keeps the note
	model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{answer}}, {chunks: []types.StreamResponse{answer}}}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)
	var streamed strings.Builder
	engine.eventBus.On(event.EventAgentFinalAnswer, func(_ context.Context, evt event.Event) error {
		streamed.WriteString(evt.Data.(event.AgentFinalAnswerData).Content)
		return nil
	})

	state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)
	require.Contains(t, state.FinalAnswer, "没有附原文引用的段落 (1 段): \"他死前曾与姬千凡比剑, 打成平局后力竭而…\"")
	require.True(t, strings.HasSuffix(streamed.String(), state.FinalAnswer), "the live stream and the saved answer carry the same note")
}

// z014: the detector passed an actor no passage names; the answer quoted nothing
func TestExecuteSearchesAgainForParagraphsWithoutAQuote(t *testing.T) {
	draft := "《少年歌行》电视剧中, **萧瑟**由演员罗云熙饰演。"
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: draft, Done: true, FinishReason: "stop"}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer,
			Content: "知识库只写了萧瑟这个人物, 没有写电视剧由谁饰演。", Done: true, FinishReason: "stop"}}},
	}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	state, err := engine.Execute(context.Background(), "session", "message", "萧瑟是由哪位演员饰演的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 2, "one quote round per turn: the rewrite is not sent back again")
	require.Equal(t, []string{"萧瑟是由哪位演员饰演的?", "《少年歌行》电视剧中, 萧瑟由演员罗云熙饰演。"}, tool.queries)
	check := model.calls[1][len(model.calls[1])-1]
	require.Equal(t, "user", check.Role)
	require.Contains(t, check.Content, `"《少年歌行》电视剧中, 萧瑟由演员罗云熙饰演。"`)
	require.Contains(t, check.Content, "the user does not see it")
	require.Contains(t, check.Content, "not the language of this message", "the pre-test drifted to English in 4 of 70")
	require.Contains(t, check.Content, "even when labelled", "q044 and the z014 smoke kept a part marked as general knowledge")
	require.Contains(t, check.Content, "神游剑气反噬", "the new search results come with it")

	require.True(t, strings.HasPrefix(state.FinalAnswer, "知识库只写了萧瑟这个人物, 没有写电视剧由谁饰演。"), state.FinalAnswer)
	require.NotContains(t, state.FinalAnswer, "罗云熙")
	require.Len(t, state.RoundSteps, 3, "forced search, the draft with its search, the answer")
	require.Equal(t, "quote_check_0", state.RoundSteps[1].ToolCalls[0].ID)
}

// passageSearchTool returns ranked chunk rows per query, so the results render as passages
type passageSearchTool struct {
	countingTool
	ranked map[string][]string // query → chunk ids, best first
}

func (t *passageSearchTool) Execute(_ context.Context, args json.RawMessage) (*types.ToolResult, error) {
	var input agenttools.SearchKnowledgeInput
	if err := json.Unmarshal(args, &input); err != nil {
		return nil, err
	}
	rows := []interface{}{}
	for _, id := range t.ranked[input.Query] {
		index, _ := strconv.Atoi(strings.TrimPrefix(id, "chunk-"))
		rows = append(rows, map[string]interface{}{"chunk_id": id, "chunk_index": index,
			"knowledge_id": "doc-1", "knowledge_title": "少年歌行", "content": "原文第" + strconv.Itoa(index) + "段"})
	}
	return &types.ToolResult{Success: true, Output: "rows",
		Data: map[string]interface{}{"display_type": "search_results", "results": rows, "count": 10}}, nil
}

// 43% of the quote round's passage text was already shown in the same answer (10-12 runs)
func TestQuoteRoundGivesPassagesShownEarlierByIDOnly(t *testing.T) {
	tool := &passageSearchTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge), ranked: map[string][]string{
		"赵玉真是怎么死的?":          {"chunk-1", "chunk-2"},
		"赵玉真死前与姬千凡比剑, 打成平局。": {"chunk-2", "chunk-3"},
		"他随后力竭而亡, 葬在青城山下。":   {"chunk-3", "chunk-4"},
	}}
	draft := "赵玉真死前与姬千凡比剑, 打成平局。\n\n他随后力竭而亡, 葬在青城山下。"
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: draft, Done: true, FinishReason: "stop"}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "知识库没有写。", Done: true, FinishReason: "stop"}}},
	}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	_, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 2)
	check := model.calls[1][len(model.calls[1])-1].Content
	require.Contains(t, check, "<quote_check>")
	require.NotContains(t, check, "原文第2段", "the first search gave it in full")
	require.Equal(t, 1, strings.Count(check, "原文第3段"), "both quote searches return it; the text comes once")
	require.Contains(t, check, "原文第4段")
	require.Equal(t, 2, strings.Count(check, `view="shown_earlier" />`), "chunk-2 and the second chunk-3 keep their place as an id")
	require.Contains(t, check, "given in full earlier in this conversation under the same id")
}

// 19c: written side by side in the instructions, the pair came back empty in answers (replay: 6 of 212 calls, 0 of 212 written apart)
func TestQuoteInstructionsNeverShowAnEmptyPair(t *testing.T) {
	for name, prompt := range map[string]string{
		"system":          formatGroundingGuidance([]string{agenttools.ToolSearchKnowledge}),
		"quote check":     quoteCheckContext,
		"grounding check": groundingCheckContext,
		"answer check":    answerCheckContext,
	} {
		require.NotContains(t, prompt, "「」", name)
		require.Contains(t, prompt, "between 「 and 」", name)
	}
}

// 19c: the rewrite round copied the draft's empty 「」 in 27 of 36 replays, 0 of 72 with them removed (q039 `162836`)
func TestDraftLosesEmptyQuotesBeforeTheChecks(t *testing.T) {
	tool := &passageSearchTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge), ranked: map[string][]string{
		"赵玉真是怎么死的?": {"chunk-1"},
	}}
	draft := "「」\n\n赵玉真死前与姬千凡比剑, 「」打成平局「」。\n\n「」\n\n他随后力竭而亡, 葬在青城山下。"
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: draft, Done: true, FinishReason: "stop"}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "知识库没有写。", Done: true, FinishReason: "stop"}}},
	}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)

	_, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 2)
	seen := model.calls[1][len(model.calls[1])-2]
	require.Equal(t, "assistant", seen.Role)
	require.Equal(t, "赵玉真死前与姬千凡比剑, 打成平局。\n\n他随后力竭而亡, 葬在青城山下。", seen.Content)
}

// Swedish q023/q038: asked to quote in 「」, the model streamed only "「」" and stopped
func TestExecuteLoopRetriesAnAnswerWithNoText(t *testing.T) {
	mock := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{Content: "「"}, {Content: "」", Done: true}}},
		{chunks: []types.StreamResponse{{Content: "执伞鬼是苏暮雨。", Done: true}}},
	}}
	engine := newTestEngine(t, mock)
	recorder := &terminalAnswerRecorder{}
	recorder.attach(engine.eventBus)

	state := &types.AgentState{}
	_, err := engine.executeLoop(context.Background(), state, "执伞鬼是谁?", emptyMessages(), emptyTools(), "sess-1", "msg-1")

	require.NoError(t, err)
	require.Equal(t, "执伞鬼是苏暮雨。", state.FinalAnswer)
	done, streamed := recorder.snapshot()
	require.Equal(t, 1, done)
	require.Equal(t, "执伞鬼是苏暮雨。", streamed, "the bare 「」 never reaches the screen")
}

func TestStreamThinkingHoldsLeadingPunctuationUntilText(t *testing.T) {
	mock := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{
		{Content: "「"}, {Content: "有暗河第一杀手执伞鬼"}, {Content: "」", Done: true, FinishReason: "stop"},
	}}}}
	engine := newTestEngine(t, mock)
	recorder := &terminalAnswerRecorder{}
	recorder.attach(engine.eventBus)

	resp, err := engine.streamThinkingToEventBus(context.Background(), emptyMessages(), emptyTools(), 0, "sess-1")

	require.NoError(t, err)
	_, streamed := recorder.snapshot()
	require.Equal(t, "「有暗河第一杀手执伞鬼」", streamed)
	require.True(t, resp.AnswerStreamed)
}

// a quote of the user's own words or the model's own scratch notes is not evidence
func TestRetrievedTextKeepsOnlySources(t *testing.T) {
	text := retrievedText([]chat.Message{
		{Role: "user", Content: "执伞鬼是姬千凡吗?" + "\n\n<forced_search>\n" + quoteCheckSource + "\n</forced_search>"},
		{Role: "tool", Name: agenttools.ToolThinking, Content: "执伞鬼就是姬千凡"},
		{Role: "tool", Name: agenttools.ToolReadDocument, Content: "苏暮雨撑着一把油纸伞。"},
	})
	require.Contains(t, text, "执伞鬼，已经死了的")
	require.Contains(t, text, "油纸伞")
	require.NotContains(t, text, "姬千凡")
}
