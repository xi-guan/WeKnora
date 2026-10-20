package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// detectorStub stands in for the span detector on oMLX and records what it was sent.
type detectorStub struct {
	reply string
	err   error
	calls [][]chat.Message
}

func (d *detectorStub) Chat(_ context.Context, messages []chat.Message, _ *chat.ChatOptions) (*types.ChatResponse, error) {
	d.calls = append(d.calls, messages)
	if d.err != nil {
		return nil, d.err
	}
	return &types.ChatResponse{Content: d.reply}, nil
}

func (d *detectorStub) ChatStream(context.Context, []chat.Message, *chat.ChatOptions) (<-chan types.StreamResponse, error) {
	return nil, fmt.Errorf("not used")
}

func (d *detectorStub) GetModelName() string { return "detector" }
func (d *detectorStub) GetModelID() string   { return "detector" }

// the pre-test sent each retrieved chunk once as "[title]\ncontent"; the detector should see the same here
func TestGroundingPassages(t *testing.T) {
	sources := retrievedText([]chat.Message{
		{Role: "user", Content: "Vad kostar ett besök?\n\n<forced_search>\n<search_results count=\"1\" mode=\"hybrid\">\n" +
			"<query>besök avgift</query>\n<chunk rank=\"1\" chunk_id=\"c1\" chunk_index=\"0\" knowledge_title=\"Avgifter &amp; frikort.md\" score=\"0.9\">\n" +
			"<match_snippet>besök 200 kr</match_snippet>\n<content>Ett besök kostar 200 kr.</content>\n</chunk>\n</search_results>\n</forced_search>"},
		{Role: "tool", Name: agenttools.ToolSearchKnowledge, Content: "<search_results count=\"2\" mode=\"hybrid\">\n<query>avgift 300 kr</query>\n" +
			"<chunk rank=\"1\" chunk_id=\"c1\" knowledge_title=\"Avgifter &amp; frikort.md\">\n<content>Ett besök kostar 200 kr.</content>\n</chunk>\n" +
			"<chunk rank=\"2\" chunk_id=\"c2\" knowledge_title=\"Frikort.md\">\n<content>Frikort efter 1 400 kr.</content>\n</chunk>\n</search_results>"},
		{Role: "tool", Name: agenttools.ToolReadDocument, Content: "<document knowledge_id=\"k3\" title=\"Patientlag (2014 821).md\" total_chunks=\"9\" fetched=\"1\">\n" +
			"<chunk chunk_id=\"c3\" chunk_index=\"4\" type=\"text\" role=\"focus\">\n<content>8 kap. 1 § ny medicinsk bedömning</content>\n</chunk>\n</document>"},
	})
	require.Equal(t, "[Avgifter & frikort.md]\nEtt besök kostar 200 kr.\n\n[Frikort.md]\nFrikort efter 1 400 kr.\n\n"+
		"[Patientlag (2014 821).md]\n8 kap. 1 § ny medicinsk bedömning", groundingPassages(sources))

	plain := groundingPassages("<search_results>\n<query>vårdgaranti 90 dagar</query>\nUppföljning inom 60 dagar.\n</search_results>\n" +
		`No matching chunks for "vårdgaranti 30 dagar" (mode=keyword) in 1 knowledge base(s).`)
	require.Contains(t, plain, "Uppföljning inom 60 dagar.", "no chunk blocks: the text itself")
	require.NotContains(t, plain, "90 dagar", "the model's own query is no source")
	require.NotContains(t, plain, "30 dagar")
	require.NotContains(t, plain, "<")
}

func TestParseGroundingSpans(t *testing.T) {
	for _, tc := range []struct {
		name  string
		reply string
		want  []string
		err   bool
	}{
		{name: "the model card's example", reply: `{"hallucinated_spans": [{"text": "2 million", "category": "contradiction", "subcategory": "numerical"}]}`,
			want: []string{"2 million"}},
		{name: "nothing unsupported", reply: `{"hallucinated_spans": []}`},
		{name: "a fence around the object, a span twice, a blank span",
			reply: "```json\n{\"hallucinated_spans\": [{\"text\": \"90 dagar\"}, {\"text\": \" 90 dagar\"}, {\"text\": \" \"}]}\n```",
			want:  []string{"90 dagar"}},
		{name: "no object", reply: "I cannot help with that.", err: true},
		{name: "an object without the spans", reply: `{"spans": []}`, err: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spans, err := parseGroundingSpans(tc.reply)
			if tc.err {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, spans)
		})
	}
}

// a span alone is the guess itself; its line without it says what the guess is about
func TestGroundingCheckQueries(t *testing.T) {
	answer := "Svar:\n- **Besök i specialiserad vård:** inom **90 dagar**\n" +
		"2. Kontakta 1177 Vårdguiden (telefon 08-123 45 678) för information om avgifter.\n唐门有唐玄、唐煌"
	require.Equal(t, []string{"Besök i specialiserad vård: inom", "Kontakta 1177 Vårdguiden (telefon ) för information om avgifter.",
		"唐门有唐玄、唐煌"}, groundingCheckQueries(answer, []string{"**90 dagar**", "08-123 45 678", "唐玄", "唐煌"}),
		"a short rest searches the whole line; at most 3 queries")
	require.Equal(t, []string{"20–30 % mer"}, groundingCheckQueries(answer, []string{"20–30 % mer"}), "not in the answer: the span")
}

// q045: the 35B gave Region Väst a phone number no passage states
func TestExecuteSearchesAgainForPartsTheDetectorFlags(t *testing.T) {
	draft := "Avgiften står inte i källorna.\n- Kontakta 1177 Vårdguiden (telefon 08-123 45 678) för information om aktuella avgifter."
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: draft, Done: true, FinishReason: "stop"}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer,
			Content: "Kunskapsbasen anger inte avgiften eller något telefonnummer.", Done: true, FinishReason: "stop"}}},
	}}
	detector := &detectorStub{reply: `{"hallucinated_spans": [{"text": "08-123 45 678", "category": "fabricated_reference", "subcategory": "identifier"}]}`}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)
	engine.groundingModel = detector

	state, err := engine.Execute(context.Background(), "session", "message", "Vad kostar ett läkarbesök i Region Väst?", nil)
	require.NoError(t, err)

	require.Len(t, detector.calls, 1, "one check per turn: the rewrite is not checked again")
	sent := detector.calls[0]
	require.Equal(t, groundingCheckSystemPrompt, sent[0].Content)
	require.True(t, strings.HasPrefix(sent[1].Content, "User request: Vad kostar ett läkarbesök i Region Väst?\n\n"), sent[1].Content)
	require.Contains(t, sent[1].Content, "神游剑气反噬", "the forced search result is the context")
	require.True(t, strings.HasSuffix(sent[1].Content, "\n\nAnswer to verify:\n"+draft), sent[1].Content)

	require.Len(t, model.calls, 2)
	require.Equal(t, []string{"Vad kostar ett läkarbesök i Region Väst?",
		"Kontakta 1177 Vårdguiden (telefon ) för information om aktuella avgifter."}, tool.queries)
	check := model.calls[1][len(model.calls[1])-1]
	require.Equal(t, "user", check.Role)
	require.Contains(t, check.Content, `"08-123 45 678"`)
	require.Contains(t, check.Content, "the user does not see it")
	require.Contains(t, check.Content, "also in other words", "the detector flags synonyms (q004 otiter)")
	require.Contains(t, check.Content, "even when labelled", "q044 kept the flagged dose table as general guidelines")
	require.Contains(t, check.Content, "verbatim between 「 and 」", "the rewrite ends the checks, so an unquoted one is flagged as unverifiable (5tPcwLPEkK9L)")

	require.True(t, strings.HasPrefix(state.FinalAnswer, "Kunskapsbasen anger inte avgiften eller något telefonnummer."), state.FinalAnswer)
	require.NotContains(t, state.FinalAnswer, "08-123")
	require.Len(t, state.RoundSteps, 3, "forced search, the draft with its search, the answer")
	require.Equal(t, "grounding_check_0", state.RoundSteps[1].ToolCalls[0].ID)
}

func TestExecuteKeepsTheAnswerWhenTheDetectorFindsNothingOrFails(t *testing.T) {
	for _, tc := range []struct {
		name     string
		detector *detectorStub
	}{
		{name: "nothing unsupported, and the number check does not run instead", detector: &detectorStub{reply: `{"hallucinated_spans": []}`}},
		{name: "oMLX down", detector: &detectorStub{err: errors.New("connection refused")}},
		{name: "a reply that is no JSON", detector: &detectorStub{reply: "The answer is supported."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := "Ett besök i den specialiserade vården ska ske 「inom 90 dagar」."
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
				ResponseType: types.ResponseTypeAnswer, Content: answer, Done: true, FinishReason: "stop",
			}}}}}
			engine := newTestEngine(t, model)
			engine.toolRegistry = agenttools.NewToolRegistry()
			engine.toolRegistry.RegisterTool(&searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)})
			engine.groundingModel = tc.detector

			state, err := engine.Execute(context.Background(), "session", "message", "Inom hur många dagar?", nil)
			require.NoError(t, err)
			require.Len(t, tc.detector.calls, 1)
			require.Len(t, model.calls, 1)
			require.Contains(t, state.FinalAnswer, answer)
		})
	}
}
