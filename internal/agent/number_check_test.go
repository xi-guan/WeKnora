package agent

import (
	"context"
	"testing"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

func TestUnsupportedNumbers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answer  string
		sources string
		want    []string
	}{
		{name: "q043: a time limit no passage states", answer: "- **Besök i specialiserad vård:** inom **90 dagar**",
			sources: "Hälso- och sjukvårdslag (2017:30) 9 kap. 1 §", want: []string{"90"}},
		{name: "stated by a passage", answer: "inom 90 dagar", sources: "vårdgarantin: 90 dagar"},
		{name: "a decimal comma as written", answer: "sänk till 2,5 mg", sources: "2,5 mg x 2"},
		{name: "not inside a longer number", answer: "2,5 mg och 90 dagar", sources: "12,5 mg och 900 dagar",
			want: []string{"2,5", "90"}},
		{name: "single digits are list and paragraph numbers", answer: "1. enligt 9 kap. 4 §"},
		{name: "numbers glued to a word are skipped", answer: "2022年上映, 125mg", sources: ""},
		{name: "citation attributes are not claims", answer: `inom 90 dagar <kb doc="Vård.md" chunk_id="4711" />`,
			sources: "90 dagar"},
		{name: "a bare < is not a tag", answer: "eGFR < 45 och > 30", want: []string{"45", "30"}},
		{name: "each number once", answer: "90 dagar, sedan 90 dagar till", want: []string{"90"}},
		{name: "q043: a law number states neither of its halves", answer: "Hälso- och sjukvårdslagen (2017:30) ger 30 dagar",
			sources: "Hälso- och sjukvårdslag (2017:30) 9 kap. 1 §", want: []string{"30"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, unsupportedNumbers(tc.answer, numberSourceSet{said: tc.sources}))
		})
	}
}

// q043: "90 dagar" stood only in passages on sepsis survival and rehabilitation plans, so the check never fired
func TestNumbersInAPassageNeedTheAnswersWordsInTheSameSentence(t *testing.T) {
	question := "Inom hur många dagar ska man få besöka den specialiserade vården?\n\n<forced_search>\n" +
		"<chunk rank=\"1\" chunk_id=\"c1\" knowledge_title=\"Kvalitetsindikatorer.md\">\n<content>" +
		"- Andel patienter med sepsis enligt larmkriterier som lever 90 dagar efter ankomst till akutmottagningen.\n" +
		"Rehabiliteringsplanen bör följas upp inom 90 dagar. Den gäller ett år.</content>\n</chunk>\n</forced_search>"
	unrelated := numberSources([]chat.Message{{Role: "user", Content: question}})
	answer := "Patienten ska ha fått ett första besök i den specialiserade vården inom **90 dagar** från det att remissen kom in."
	require.Equal(t, []string{"90"}, unsupportedNumbers(answer, unrelated))

	related := numberSources([]chat.Message{{Role: "tool", Content: "<chunk chunk_id=\"c2\">\n<content>Vårdgaranti. " +
		"Ett besök i den specialiserade vården ska ske inom 90 dagar.</content>\n</chunk>"}})
	require.Nil(t, unsupportedNumbers(answer, related), "the sentence shares the answer's words next to the number")
	require.Nil(t, unsupportedNumbers("Svar: **90 dagar**.", unrelated), "no words around the number: any passage sentence")
}

// run 233931 sent these correct answers back for an extra round
func TestNumberCheckLeavesStatedNumbersAlone(t *testing.T) {
	for _, tc := range []struct {
		name     string
		question string
		passage  string
		answer   string
	}{
		{name: "q029: a PDF line break inside the sentence", question: "Vilken litiumnivå?",
			passage: "<chunk chunk_id=\"c1\">\n<content>Initialt eftersträvas vanligen en serumkoncentration om\n" +
				"0,5–0,8 mmol/l mätt på morgonen 12 timmar efter senaste dos.</content>\n</chunk>",
			answer: "Sikta på en serumkoncentration om **0,5–0,8 mmol/l**."},
		{name: "q038: the law number stands only in the file name", question: "Hur meddelas förhållningsregler?",
			passage: "<chunk chunk_id=\"c1\" knowledge_title=\"Smittskyddslag (2004 168).md\">\n<content>4 kap. 2 § " +
				"Förhållningsreglerna ska meddelas skriftligt.</content>\n</chunk>",
			answer: "Enligt Smittskyddslagen (2004:168) ska reglerna meddelas skriftligt."},
		{name: "q010: another line of the answer states it next to its words", question: "Barnet har saturation 91 %.",
			passage: "<chunk chunk_id=\"c1\">\n<content>Vid saturation ≤ 92 % – ge syrgas 2 liter/min på näsgrimma.</content>\n</chunk>",
			answer:  "Motivering: Barnets saturation är 91 %, vilket är ≤ 92 %.\n> Vid saturation ≤ 92 % – ge syrgas 2 liter/min"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources := numberSources([]chat.Message{{Role: "user", Content: tc.question}, {Role: "tool", Content: tc.passage}})
			require.Nil(t, unsupportedNumbers(tc.answer, sources))
		})
	}
}

// q043: the model searched "vårdgaranti 30 dagar 90 dagar" and the search result echoed its own guess back
func TestNumberSourcesLeaveOutTheEchoedQuery(t *testing.T) {
	sources := numberSources([]chat.Message{
		{Role: "user", Content: "Inom hur många dagar ska man få besöka den specialiserade vården?"},
		{Role: "tool", Content: "<search_results count=\"1\" mode=\"hybrid\">\n<query>vårdgaranti 90 dagar</query>\nUppföljning inom 60 dagar."},
		{Role: "tool", Content: `No matching chunks for "vårdgaranti 30 dagar" (mode=keyword) in 1 knowledge base(s).`},
	})
	require.Equal(t, []string{"90", "30"}, unsupportedNumbers("inom 90 dagar, 30 dagar eller 60 dagar", sources))
}

// q043: searching "inom 90 dagar" found a rehabilitation plan followed up "inom 90 dagar", and the rewrite kept 90
func TestNumberCheckQueriesLeaveOutTheNumbers(t *testing.T) {
	answer := "Svar:\n- **Besök i specialiserad vård:** inom **90 dagar**\n2. Därför ska hon ha apixaban 2,5 mg, ålder ≥ 80 år"
	require.Equal(t, []string{"Besök i specialiserad vård: inom dagar", "Därför ska hon ha apixaban mg, ålder ≥ 80 år"},
		numberCheckQueries(answer, []string{"90", "2,5"}))
}

// q043: the KB has no time limit for specialised care and the 35B answered "90 dagar" from memory
func TestExecuteSearchesAgainForNumbersNoPassageStates(t *testing.T) {
	tool := &searchStubTool{countingTool: *newCountingTool(agenttools.ToolSearchKnowledge)}
	model := &mockChat{responses: []mockResponse{
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer,
			Content: "Vårdgarantin gäller.\n- Besök i specialiserad vård: inom **90 dagar**", Done: true, FinishReason: "stop"}}},
		{chunks: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer,
			Content: "Kunskapsbasen anger inte tidsgränsen; 90 dagar står inte i någon källa.", Done: true, FinishReason: "stop"}}},
	}}
	engine := newTestEngine(t, model)
	engine.toolRegistry = agenttools.NewToolRegistry()
	engine.toolRegistry.RegisterTool(tool)
	recorder := &terminalAnswerRecorder{}
	recorder.attach(engine.eventBus)

	state, err := engine.Execute(context.Background(), "session", "message", "Inom hur många dagar ska man få besöka den specialiserade vården?", nil)
	require.NoError(t, err)

	require.Len(t, model.calls, 2, "one extra round, and only one: the second answer still names 90")
	require.Equal(t, []string{"Inom hur många dagar ska man få besöka den specialiserade vården?",
		"Besök i specialiserad vård: inom dagar"}, tool.queries, "the line that states the number is searched, without it")
	sent := model.calls[1]
	require.Equal(t, chat.Message{Role: "assistant", Content: "Vårdgarantin gäller.\n- Besök i specialiserad vård: inom **90 dagar**"},
		sent[len(sent)-2])
	require.Equal(t, "user", sent[len(sent)-1].Role, "no synthetic assistant tool call reaches the provider")
	require.Contains(t, sent[len(sent)-1].Content, "90")
	require.Contains(t, sent[len(sent)-1].Content, "the user does not see it", "q041 thanked the user for the reminder")
	require.Contains(t, sent[len(sent)-1].Content, "神游剑气反噬", "the search result reaches the model")

	require.Contains(t, state.FinalAnswer, "Kunskapsbasen anger inte tidsgränsen")
	require.NotContains(t, state.FinalAnswer, "Vårdgarantin gäller")
	require.Len(t, state.RoundSteps, 3, "forced search, the draft with its search, the answer")
	require.Equal(t, "Vårdgarantin gäller.\n- Besök i specialiserad vård: inom **90 dagar**", state.RoundSteps[1].Thought)
	require.Len(t, state.RoundSteps[1].ToolCalls, 1, "the draft is a preamble to a search, as a round that called a tool")
	done, _ := recorder.snapshot()
	require.Equal(t, 1, done, "the draft's answer stream is not closed")
}

func TestExecuteChecksNumbersOnlyWithAKnowledgeSearch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tool   string
		answer string
	}{
		{name: "every number in a passage", tool: agenttools.ToolSearchKnowledge, answer: "卷2-13 写到他「神游剑气反噬而死」。"},
		{name: "no knowledge search to search again", tool: "read_contract", answer: "Det kostar 300 kronor."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &mockChat{responses: []mockResponse{{chunks: []types.StreamResponse{{
				ResponseType: types.ResponseTypeAnswer, Content: tc.answer, Done: true, FinishReason: "stop",
			}}}}}
			engine := newTestEngine(t, model)
			engine.toolRegistry = agenttools.NewToolRegistry()
			engine.toolRegistry.RegisterTool(&searchStubTool{countingTool: *newCountingTool(tc.tool)})

			state, err := engine.Execute(context.Background(), "session", "message", "赵玉真是怎么死的?", nil)
			require.NoError(t, err)
			require.Len(t, model.calls, 1)
			require.Contains(t, state.FinalAnswer, tc.answer)
		})
	}
}
