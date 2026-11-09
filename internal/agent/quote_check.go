package agent

import (
	"context"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

// QuoteCheckHeading starts the footer appended to an answer; history replay cuts it off.
const QuoteCheckHeading = "> ⚠ 原文核对"

// checkCallID names the searches a check runs for a draft (quote_check_0, grounding_check_1, ...); forced_search_N is the turn's own search
var checkCallID = regexp.MustCompile(`^[a-z]+_check_\d+$`)

// IsCheckCall reports whether the system made this call to check a draft; the model never made it.
func IsCheckCall(id string) bool {
	return checkCallID.MatchString(id)
}

const (
	forcedSearchOpenTag  = "<forced_search>"
	minParagraphRunes    = 10 // letters and digits; shorter lines are labels, not claims
	paragraphPreviewRune = 20
	maxListedParagraphs  = 3
	minLooseQuoteRunes   = 5 // letters and digits; a shorter “” or "" span is a name or term, not a passage
)

var (
	quoteRE      = regexp.MustCompile(`「([^「」]+)」|“([^“”]+)”|"([^"\n]+)"`)
	omissionRE   = regexp.MustCompile(`…+|\.{3,}`)
	markupTagRE  = regexp.MustCompile(`<[^>]*>`)
	listMarkerRE = regexp.MustCompile(`^(?:[-*+]|\d+[.)、])\s+`)
	emptyQuoteRE = regexp.MustCompile(`「\s*」`)
	blankRunRE   = regexp.MustCompile(`\n{3,}`)
	// a summary restates claims quoted further up, so a paragraph or a heading's section starting so needs no quote
	summaryRE = regexp.MustCompile(`(?i)^(?:结论|总结|小结|结语|综上|总之|总的来说|sammanfattning|sammantaget|slutsats|summary|in summary|to sum up|in conclusion|conclusion)`)
)

func isSummary(s string) bool {
	return summaryRE.MatchString(strings.TrimSpace(strings.ReplaceAll(s, "*", "")))
}

// dropEmptyQuotes removes 「」 pairs with nothing inside; the model writes them for either mark and a rewrite copies them from its draft.
func dropEmptyQuotes(answer string) string {
	if !emptyQuoteRE.MatchString(answer) {
		return answer
	}
	return strings.TrimLeft(blankRunRE.ReplaceAllString(emptyQuoteRE.ReplaceAllString(answer, ""), "\n\n"), "\n")
}

// sourceToolNames are the tools whose output is source text; a thinking or todo tool would echo the model itself
var sourceToolNames = map[string]bool{
	agenttools.ToolWebSearch: true,
	agenttools.ToolWebFetch:  true,
}

// retrievedText is what this turn's source tools returned, including the forced search in the user turn.
func retrievedText(messages []chat.Message) string {
	var b strings.Builder
	for _, m := range messages {
		switch {
		case m.Role == "tool" && (kbToolNames[m.Name] || sourceToolNames[m.Name]):
			b.WriteString(m.Content)
		case m.Role == "user":
			if i := strings.Index(m.Content, forcedSearchOpenTag); i >= 0 {
				b.WriteString(m.Content[i:])
			}
		default:
			continue
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// the parts sit outside <forced_search>: retrievedText takes that block as source text, and a part is no source
const quoteCheckContext = "<quote_check>\nThis is an automatic check by the system; the user does not see it. " +
	"These parts of your answer carry no verbatim quote from a retrieved passage: %s. " +
	"The system searched the bound knowledge bases again with them; the results follow.%s " +
	"Keep a part only when a passage states it, also in other words, or when you computed it from what a passage " +
	"or the question states and you show how; back each kept part with the supporting words copied verbatim between 「 and 」. " +
	"Remove every other part and say the knowledge base does not state it. " +
	"Then write your complete answer to the user's question again, in the language the user wrote in " +
	"(not the language of this message), without mentioning this check. " +
	"Add nothing from memory, general knowledge or public sources, even when labelled as such or offered as extra " +
	"help: when the passages do not answer the question, say so and stop.\n</quote_check>" +
	"\n\n<forced_search>\nResults:\n%s\n</forced_search>"

const shownEarlierNote = ` A chunk with view="shown_earlier" was given in full earlier in this conversation under the same id; ` +
	"its text is not repeated here."

// fullChunkRE is one passage with its text as renderKnowledgeChunks writes it; history replays raw tool output, so ids here are this turn's
var fullChunkRE = regexp.MustCompile(`(?s)    <chunk id="([^"]+)" index="(-?\d+)" view="full"[^>]*>\n.*?    </chunk>\n`)

// checkQuotes searches again with the answer's claim paragraphs that carry no quote and asks for the answer once more.
func (e *AgentEngine) checkQuotes(
	ctx context.Context, state *types.AgentState, messagesPtr *[]chat.Message,
	verdict *responseVerdict, sessionID, messageID string,
) bool {
	if e.toolRegistry == nil {
		return false
	}
	if _, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge); err != nil {
		return false
	}
	// the footer's condition: nothing retrieved means nothing to quote from
	if strings.TrimSpace(retrievedText(*messagesPtr)) == "" {
		return false
	}
	unquoted := unquotedParagraphs(verdict.finalAnswer)
	if len(unquoted) == 0 {
		return false
	}
	calls, quoted := forcedSearchCalls(quoteCheckQueries(unquoted), 0)
	if len(calls) == 0 {
		return false
	}
	for i := range calls {
		calls[i].ID = fmt.Sprintf("quote_check_%d", i) // forced_search_N are this turn's forced search
	}
	for i := range unquoted {
		unquoted[i] = strconv.Quote(strings.ReplaceAll(unquoted[i], "*", ""))
	}
	logger.Infof(ctx, "[Agent][Round-%d] %d paragraphs without a quote; searching again with %s",
		state.CurrentRound+1, len(unquoted), strings.Join(quoted, ", "))

	e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: calls}, &verdict.step, state.CurrentRound, sessionID, messageID)
	results := make([]string, 0, len(verdict.step.ToolCalls))
	for _, call := range verdict.step.ToolCalls {
		results = append(results, e.modelContext.ModelToolResultForTool(agenttools.ToolSearchKnowledge, call.Result))
	}
	note := ""
	if pointToShownPassages(results, retrievedText(*messagesPtr)) > 0 {
		note = shownEarlierNote
	}
	*messagesPtr = append(*messagesPtr, chat.Message{Role: "user", Content: fmt.Sprintf(quoteCheckContext,
		strings.Join(unquoted, ", "), note, strings.Join(results, "\n\n"))})
	state.RoundSteps = append(state.RoundSteps, verdict.step)
	return true
}

// pointToShownPassages replaces a passage whose text the model already has with its id and returns how many it replaced.
func pointToShownPassages(results []string, earlier string) int {
	shown := map[string]bool{}
	for _, m := range fullChunkRE.FindAllStringSubmatch(earlier, -1) {
		shown[m[1]] = true
	}
	replaced := 0
	for i := range results {
		results[i] = fullChunkRE.ReplaceAllStringFunc(results[i], func(block string) string {
			m := fullChunkRE.FindStringSubmatch(block)
			if !shown[m[1]] {
				shown[m[1]] = true
				return block
			}
			replaced++
			return fmt.Sprintf("    <chunk id=\"%s\" index=\"%s\" view=\"shown_earlier\" />\n", m[1], m[2])
		})
	}
	return replaced
}

// quoteCheckQueries are the first unquoted paragraphs, bold marks removed
func quoteCheckQueries(paragraphs []string) []string {
	var queries []string
	for _, p := range paragraphs {
		if q := firstRunes(strings.TrimSpace(strings.ReplaceAll(p, "*", "")), forcedSearchQueryRunes); q != "" && !slices.Contains(queries, q) {
			queries = append(queries, q)
		}
		if len(queries) == forcedSearchMaxPhrases {
			break
		}
	}
	return queries
}

// quoteCheckNote lists 「」 quotes missing from the sources and claim paragraphs without any quote.
func quoteCheckNote(answer, sources string) string {
	if strings.TrimSpace(sources) == "" {
		return ""
	}
	haystack := quoteKey(html.UnescapeString(queryEchoRE.ReplaceAllString(sources, "")))

	var missing []string
	quotes := quotesIn(answer)
	for _, q := range quotes {
		for _, part := range omissionRE.Split(q, -1) {
			if key := quoteKey(part); key != "" && !strings.Contains(haystack, key) {
				missing = append(missing, "「"+q+"」")
				break
			}
		}
	}

	var lines []string
	if unquoted := unquotedParagraphs(answer); len(unquoted) > 0 && len(quotes) == 0 {
		lines = append(lines, "> - 本回答没有附任何原文引用, 内容无法核对。")
	} else if len(unquoted) > 0 {
		previews := make([]string, 0, maxListedParagraphs)
		for i := 0; i < len(unquoted) && i < maxListedParagraphs; i++ {
			previews = append(previews, `"`+previewRunes(unquoted[i])+`"`)
		}
		lines = append(lines, fmt.Sprintf("> - 没有附原文引用的段落 (%d 段): %s", len(unquoted), strings.Join(previews, "、")))
	}
	if len(missing) > 0 {
		lines = append([]string{"> - 找不到出处的引用: " + strings.Join(missing, "、")}, lines...)
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n\n" + QuoteCheckHeading + "\n" + strings.Join(lines, "\n")
}

// unquotedParagraphs returns answer lines that read like claims but carry no 「」 quote; summaries are left out.
func unquotedParagraphs(answer string) []string {
	var out []string
	inFence, inSummary := false, false
	for _, raw := range strings.Split(answer, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(line, "#") {
			inSummary = isSummary(strings.TrimLeft(line, "# "))
			continue
		}
		if inFence || inSummary || line == "" || strings.ContainsAny(line[:1], "#|>") || strings.HasPrefix(line, "---") ||
			strings.HasSuffix(line, ":") || strings.HasSuffix(line, "：") || strings.Contains(line, "「") || len(quotesIn(line)) > 0 {
			continue
		}
		line = listMarkerRE.ReplaceAllString(markupTagRE.ReplaceAllString(line, ""), "")
		if letterCount(line) >= minParagraphRunes && !isSummary(line) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// quotesIn returns the spans offered as evidence: every 「」 quote, and “” or "" spans long enough to be a passage.
func quotesIn(s string) []string {
	var out []string
	// a <kb doc="…" chunk_id="…" /> citation quotes its attributes, not the source
	for _, m := range quoteRE.FindAllStringSubmatch(markupTagRE.ReplaceAllString(s, ""), -1) {
		switch {
		case m[1] != "":
			out = append(out, m[1])
		case letterCount(m[2]+m[3]) >= minLooseQuoteRunes:
			out = append(out, m[2]+m[3])
		}
	}
	return out
}

// quoteKey folds punctuation and spacing into one separator: width does not matter, but joining across a comma does
func quoteKey(s string) string {
	var b strings.Builder
	pendingSep := false
	for _, r := range s {
		if r == '*' {
			continue // markdown bold the model adds inside a quote is not a break in the passage
		}
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			pendingSep = b.Len() > 0
			continue
		}
		if pendingSep {
			b.WriteByte(' ')
			pendingSep = false
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func letterCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			n++
		}
	}
	return n
}

func previewRunes(s string) string {
	r := []rune(s)
	if len(r) <= paragraphPreviewRune {
		return s
	}
	return strings.TrimSpace(string(r[:paragraphPreviewRune])) + "…"
}
