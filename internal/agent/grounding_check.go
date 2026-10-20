package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// groundingCheckModelEnv names the span detector served at OMLX_BASE_URL; unset keeps the number check.
const groundingCheckModelEnv = "GROUNDING_CHECK_MODEL"

const groundingCheckTimeout = 60 * time.Second // the pre-test took 9.5 s at most

// verbatim from the LettuceDetect v2 model card: the detector expects the prompt it was trained on
const groundingCheckSystemPrompt = `You are an expert annotator who identifies hallucinated spans in a generated answer with respect to a given context (the only trusted evidence). A hallucinated span is a substring of the answer that is not supported by the context. Spans consistent with the context are not hallucinations.

Quote each hallucinated span verbatim from the answer and classify it into exactly one category and one subcategory.

Categories (the kinds of unsupported span):
- contradiction: conflicts with the context (a wrong value, number, date, name, or relationship)
- fabricated_reference: an entity, name, identifier, or section that is absent from the context
- unsupported_addition: a claim, detail, or behavior the context never states

Subcategories:
- entity: a wrong or invented name, entity, or object
- temporal: an incorrect date, time, duration, or ordering
- numerical: an incorrect number, quantity, or amount
- value: a wrong value, setting, or attribute value
- relational: an incorrect relationship or association between things
- identifier: an invented identifier or name not found in the context
- section: a reference to a section, part, or location that does not exist
- attribute: an invented or incorrect attribute or property
- claim: an added factual claim the context does not support
- behavior: an added or changed action or behavior the context never states
- elaboration: extra detail or elaboration beyond what the context supports
- subjective: an unsupported subjective or evaluative statement
- unspecified: unsupported, with no more specific subtype

Reply with ONLY a JSON object (no markdown, no code fences): {"hallucinated_spans": [{"text": "...", "category": "...", "subcategory": "..."}]}. If nothing is unsupported, reply {"hallucinated_spans": []}.`

const groundingCheckContext = "<grounding_check>\nThis is an automatic check by the system; the user does not see it. " +
	"No passage retrieved in this turn supports these parts of your answer: %s. " +
	"Keep a part only when a passage states it, also in other words, or when you computed it from what a passage " +
	"or the question states and you show how; back each kept part with the supporting words copied verbatim between 「 and 」. " +
	"Remove every other one and say the knowledge base does not state it. " +
	"Then write your complete answer to the user's question again, in the language of your answer, " +
	"without mentioning this check. " +
	"Add nothing from memory, general knowledge or public sources, even when labelled as such or offered as extra " +
	"help: when the passages do not answer the question, say so and stop.\n</grounding_check>" +
	"\n\n<forced_search>\nThe system searched the bound knowledge bases again for the lines that state them " +
	"(queries: %s). Results:\n%s\n</forced_search>"

var (
	// a read_document chunk has no title of its own; the <document> tag before it has
	passageBlockRE = regexp.MustCompile(`(?s)<document\b[^>]*>|<chunk\b.*?</chunk>`)
	titleAttrRE    = regexp.MustCompile(`\b(?:knowledge_title|title)="([^"]*)"`)
	chunkIDAttrRE  = regexp.MustCompile(`\bchunk_id="([^"]*)"`)
	chunkContentRE = regexp.MustCompile(`(?s)<content>(.*?)</content>`)
)

var groundingModelFromEnv = sync.OnceValue(func() chat.Chat {
	name := strings.TrimSpace(os.Getenv(groundingCheckModelEnv))
	if name == "" {
		return nil
	}
	model, err := chat.NewChat(&chat.ChatConfig{
		Source:    types.ModelSourceRemote,
		BaseURL:   os.Getenv("OMLX_BASE_URL"),
		APIKey:    os.Getenv("OMLX_API_KEY"),
		ModelName: name,
		ModelID:   "grounding-check",
		Provider:  "openai",
	}, nil)
	if err != nil {
		logger.Warnf(context.Background(), "[Agent][GroundingCheck] %s=%s not usable, number check instead: %v", groundingCheckModelEnv, name, err)
		return nil
	}
	return model
})

// checkGrounding searches again for the answer lines the detector finds unsupported and asks for the answer once more.
func (e *AgentEngine) checkGrounding(
	ctx context.Context, state *types.AgentState, messagesPtr *[]chat.Message,
	verdict *responseVerdict, query, sessionID, messageID string,
) bool {
	if e.toolRegistry == nil {
		return false
	}
	if _, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge); err != nil {
		return false
	}
	answer := strings.TrimSpace(htmlTagRE.ReplaceAllString(verdict.finalAnswer, ""))
	spans := e.unsupportedSpans(ctx, query, groundingPassages(retrievedText(*messagesPtr)), answer)
	if len(spans) == 0 {
		return false
	}
	calls, quoted := forcedSearchCalls(groundingCheckQueries(answer, spans), 0)
	if len(calls) == 0 {
		return false
	}
	for i := range calls {
		calls[i].ID = fmt.Sprintf("grounding_check_%d", i) // forced_search_N are this turn's forced search
	}
	for i := range spans {
		spans[i] = strconv.Quote(spans[i])
	}
	logger.Infof(ctx, "[Agent][Round-%d] Parts no passage supports: %s; searching again", state.CurrentRound+1, strings.Join(spans, ", "))

	e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: calls}, &verdict.step, state.CurrentRound, sessionID, messageID)
	results := make([]string, 0, len(verdict.step.ToolCalls))
	for _, call := range verdict.step.ToolCalls {
		results = append(results, e.modelContext.ModelToolResultForTool(agenttools.ToolSearchKnowledge, call.Result))
	}
	*messagesPtr = append(*messagesPtr, chat.Message{Role: "user", Content: fmt.Sprintf(groundingCheckContext,
		strings.Join(spans, ", "), strings.Join(quoted, ", "), strings.Join(results, "\n\n"))})
	state.RoundSteps = append(state.RoundSteps, verdict.step)
	return true
}

// unsupportedSpans is empty when the detector fails: an unchecked answer beats a turn that hangs on oMLX
func (e *AgentEngine) unsupportedSpans(ctx context.Context, question, passages, answer string) []string {
	ctx, cancel := context.WithTimeout(ctx, groundingCheckTimeout)
	defer cancel()
	start := time.Now()
	thinking := false
	// 0 is not sent (`openaicompletions/request.go:268`)
	resp, err := e.groundingModel.Chat(types.WithLLMCallMetadata(ctx, "grounding_check", ""), []chat.Message{
		{Role: "system", Content: groundingCheckSystemPrompt},
		{Role: "user", Content: fmt.Sprintf("User request: %s\n\n%s\n\nAnswer to verify:\n%s", question, passages, answer)},
	}, &chat.ChatOptions{Temperature: 0.01, MaxCompletionTokens: 1024, Thinking: &thinking})
	if err != nil || resp == nil {
		logger.Warnf(ctx, "[Agent][GroundingCheck] detector failed, answer not checked: %v", err)
		return nil
	}
	spans, err := parseGroundingSpans(resp.Content)
	if err != nil {
		logger.Warnf(ctx, "[Agent][GroundingCheck] detector reply not parsed, answer not checked: %v", err)
		return nil
	}
	logger.Infof(ctx, "[Agent][GroundingCheck] %d unsupported spans in %.1fs", len(spans), time.Since(start).Seconds())
	return spans
}

func parseGroundingSpans(reply string) ([]string, error) {
	start := strings.Index(reply, "{")
	if start < 0 {
		return nil, fmt.Errorf("no JSON object in %q", firstRunes(reply, 80))
	}
	var out struct {
		Spans *[]struct {
			Text string `json:"text"`
		} `json:"hallucinated_spans"`
	}
	// Decode stops after the first object, so a closing code fence does not matter
	if err := json.NewDecoder(strings.NewReader(reply[start:])).Decode(&out); err != nil {
		return nil, err
	}
	if out.Spans == nil {
		return nil, fmt.Errorf("no hallucinated_spans in %q", firstRunes(reply, 80))
	}
	var spans []string
	for _, s := range *out.Spans {
		if text := strings.TrimSpace(s.Text); text != "" && !slices.Contains(spans, text) {
			spans = append(spans, text)
		}
	}
	return spans, nil
}

// groundingPassages is each retrieved chunk once, as "[title]\ncontent"; text without chunks counts as is
func groundingPassages(sources string) string {
	var passages []string
	seen := map[string]bool{}
	docTitle := ""
	for _, block := range passageBlockRE.FindAllString(sources, -1) {
		openTag, _, _ := strings.Cut(block, ">")
		title := ""
		if m := titleAttrRE.FindStringSubmatch(openTag); m != nil {
			title = html.UnescapeString(m[1])
		}
		if strings.HasPrefix(block, "<document") {
			docTitle = title
			continue
		}
		if title == "" {
			title = docTitle
		}
		if m := chunkIDAttrRE.FindStringSubmatch(openTag); m != nil {
			if seen[m[1]] {
				continue
			}
			seen[m[1]] = true
		}
		content := block
		if m := chunkContentRE.FindStringSubmatch(block); m != nil {
			content = m[1]
		}
		passages = append(passages, "["+title+"]\n"+strings.TrimSpace(content))
	}
	if len(passages) == 0 {
		return strings.TrimSpace(htmlTagRE.ReplaceAllString(queryEchoRE.ReplaceAllString(sources, ""), ""))
	}
	return strings.Join(passages, "\n\n")
}

// groundingCheckQueries are the answer lines that hold the spans, without them: "inom 90 dagar" found another 90 dagar (q043)
func groundingCheckQueries(answer string, spans []string) []string {
	var queries []string
	for _, span := range spans {
		span = strings.TrimSpace(strings.ReplaceAll(span, "*", ""))
		query := span
		for _, line := range strings.Split(answer, "\n") {
			line = strings.TrimSpace(strings.ReplaceAll(line, "*", ""))
			line = strings.TrimSpace(listMarkerRE.ReplaceAllString(line, ""))
			if !strings.Contains(line, span) {
				continue
			}
			query = line
			// a name or number alone is all the line had: then the line with it says more than nothing
			if rest := strings.Join(strings.Fields(strings.ReplaceAll(line, span, " ")), " "); letterCount(rest) >= minParagraphRunes {
				query = rest
			}
			break
		}
		if query = firstRunes(query, forcedSearchQueryRunes); query != "" && !slices.Contains(queries, query) {
			queries = append(queries, query)
		}
		if len(queries) == forcedSearchMaxPhrases {
			break
		}
	}
	return queries
}
