package agent

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	agenttools "github.com/Tencent/WeKnora/internal/agent/tools"
	"github.com/Tencent/WeKnora/internal/logger"
	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/Tencent/WeKnora/internal/types"
)

const numberCheckMinRunes = 2 // single digits are list items, paragraphs and chapters

const (
	numberTopicWindow = 6 // words on each side of a number that say what it is about
	topicStemRunes    = 5 // "besök" matches "besöka", "specialiserad" matches "specialiserade"
)

const numberCheckContext = "<number_check>\nThis is an automatic check by the system; the user does not see it. " +
	"No passage retrieved in this turn states these numbers from your answer: %s. " +
	"Keep a number only when a passage states it, or when you computed it from numbers a passage or the question " +
	"states and you show how. Remove every other one and say the knowledge base does not state it. " +
	"Then write your complete answer to the user's question again, in the language of your answer, " +
	"without mentioning this check.\n</number_check>" +
	"\n\n<forced_search>\nThe system searched the bound knowledge bases again for the lines that state them " +
	"(queries: %s). Results:\n%s\n</forced_search>"

var (
	numberRE  = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	htmlTagRE = regexp.MustCompile(`</?[A-Za-z][^<>]*>`) // markupTagRE would also drop the "< 45 … >" of "eGFR < 45 och > 30"
	// the query search_knowledge echoes back: the model's own guess is no source
	queryEchoRE = regexp.MustCompile(`<query>[^<]*</query>|\bfor "(?:[^"\\]|\\.)*"`)
	// a retrieved passage, also inside the forced search of a user message
	chunkBlockRE  = regexp.MustCompile(`(?s)<chunk\b.*?</chunk>`)
	sentenceEndRE = regexp.MustCompile(`\n\s*\n|[.!?;。](?:\s|$)`) // not a single newline: PDF text wraps mid-sentence
)

// checkNumbers searches again for the answer lines whose numbers no passage states and asks for the answer once more.
func (e *AgentEngine) checkNumbers(
	ctx context.Context, state *types.AgentState, messagesPtr *[]chat.Message,
	verdict *responseVerdict, sessionID, messageID string,
) bool {
	if e.toolRegistry == nil {
		return false
	}
	if _, err := e.toolRegistry.GetTool(agenttools.ToolSearchKnowledge); err != nil {
		return false
	}
	nums := unsupportedNumbers(verdict.finalAnswer, numberSources(*messagesPtr))
	if len(nums) == 0 {
		return false
	}
	calls, quoted := forcedSearchCalls(numberCheckQueries(verdict.finalAnswer, nums), 0)
	if len(calls) == 0 {
		return false
	}
	for i := range calls {
		calls[i].ID = fmt.Sprintf("number_check_%d", i) // forced_search_N are this turn's forced search
	}
	for i := range nums {
		nums[i] = strconv.Quote(nums[i])
	}
	logger.Infof(ctx, "[Agent][Round-%d] Numbers no passage states: %s; searching again", state.CurrentRound+1, strings.Join(nums, ", "))

	e.executeToolCallsParallel(ctx, &types.ChatResponse{ToolCalls: calls}, &verdict.step, state.CurrentRound, sessionID, messageID)
	results := make([]string, 0, len(verdict.step.ToolCalls))
	for _, call := range verdict.step.ToolCalls {
		results = append(results, e.modelContext.ModelToolResultForTool(agenttools.ToolSearchKnowledge, call.Result))
	}
	*messagesPtr = append(*messagesPtr, chat.Message{Role: "user", Content: fmt.Sprintf(numberCheckContext,
		strings.Join(nums, ", "), strings.Join(quoted, ", "), strings.Join(results, "\n\n"))})
	state.RoundSteps = append(state.RoundSteps, verdict.step)
	return true
}

// numberSourceSet: what was said counts as is; a passage sentence only when it shares a word with the answer around the number
type numberSourceSet struct {
	said      string
	sentences []string
}

// numberSources is what the user and every tool said: a database or MCP number counts, not only the knowledge search.
func numberSources(messages []chat.Message) numberSourceSet {
	var src numberSourceSet
	var b strings.Builder
	for _, m := range messages {
		content := m.Content
		switch m.Role {
		case "user":
		case "tool":
			content = queryEchoRE.ReplaceAllString(content, "")
		default:
			continue
		}
		for _, chunk := range chunkBlockRE.FindAllString(content, -1) {
			src.sentences = append(src.sentences, sentenceEndRE.Split(chunk, -1)...)
		}
		b.WriteString(chunkBlockRE.ReplaceAllString(content, "") + "\n")
	}
	src.said = b.String()
	return src
}

// unsupportedNumbers lists, in answer order, the numbers of 2+ characters that the sources never state.
func unsupportedNumbers(answer string, src numberSourceSet) []string {
	var out, stated []string
	for _, line := range strings.Split(htmlTagRE.ReplaceAllString(answer, ""), "\n") {
		words := strings.Fields(line)
		for i, word := range words {
			for _, loc := range numberRE.FindAllStringIndex(word, -1) {
				num := word[loc[0]:loc[1]]
				if utf8.RuneCountInString(num) < numberCheckMinRunes || !standaloneNumber(word, loc[0], loc[1]) ||
					slices.Contains(stated, num) {
					continue
				}
				// one line stating it next to the passage's words is enough: a summary line repeats a quoted number
				if src.states(num, topicStems(words, i)) {
					stated = append(stated, num)
				} else if !slices.Contains(out, num) {
					out = append(out, num)
				}
			}
		}
	}
	var unsupported []string
	for _, num := range out {
		if !slices.Contains(stated, num) {
			unsupported = append(unsupported, num)
		}
	}
	return unsupported
}

// states: without topic words around the number, any passage sentence that has it will do
func (src numberSourceSet) states(num string, topic []string) bool {
	if containsNumber(src.said, num) {
		return true
	}
	for _, sentence := range src.sentences {
		if containsNumber(sentence, num) &&
			(len(topic) == 0 || slices.ContainsFunc(wordStems(sentence), func(s string) bool { return slices.Contains(topic, s) })) {
			return true
		}
	}
	return false
}

// topicStems skips the unit right after the number ("90 dagar" fits any topic); the word before may name it ("Smittskyddslagen (2004:168)")
func topicStems(words []string, i int) []string {
	var stems []string
	for j := max(0, i-numberTopicWindow); j <= min(len(words)-1, i+numberTopicWindow); j++ {
		if j != i && j != i+1 {
			stems = append(stems, wordStems(words[j])...)
		}
	}
	return stems
}

// wordStems leaves out Han text: it has no spaces, so a Chinese line keeps the any-sentence rule
func wordStems(text string) []string {
	var stems []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) || unicode.Is(unicode.Han, r) }) {
		if r := []rune(w); len(r) >= topicStemRunes {
			stems = append(stems, string(r[:topicStemRunes]))
		}
	}
	return stems
}

// numberCheckQueries are the answer lines that state the numbers: a number alone finds nothing.
func numberCheckQueries(answer string, nums []string) []string {
	var queries []string
	for _, line := range strings.Split(htmlTagRE.ReplaceAllString(answer, ""), "\n") {
		line = strings.TrimSpace(strings.ReplaceAll(line, "*", ""))
		line = strings.TrimSpace(listMarkerRE.ReplaceAllString(line, ""))
		if slices.ContainsFunc(nums, func(num string) bool { return strings.Contains(line, num) }) {
			queries = append(queries, firstRunes(withoutNumbers(line, nums), forcedSearchQueryRunes))
		}
		if len(queries) == forcedSearchMaxPhrases {
			break
		}
	}
	return queries
}

// withoutNumbers drops the flagged numbers: "inom 90 dagar" found a rehabilitation plan followed up "inom 90 dagar"
func withoutNumbers(line string, nums []string) string {
	line = numberRE.ReplaceAllStringFunc(line, func(num string) string {
		if slices.Contains(nums, num) {
			return ""
		}
		return num
	})
	return strings.Join(strings.Fields(line), " ")
}

// standaloneNumber skips numbers glued to a word (2022年, 125mg) or inside a version or a longer number.
func standaloneNumber(s string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:start])
	after, _ := utf8.DecodeRuneInString(s[end:])
	return !wordRune(before) && before != '.' && before != ',' && before != ':' && !wordRune(after) // the 30 of "2017:30"
}

func containsNumber(text, num string) bool {
	for offset := 0; ; {
		i := strings.Index(text[offset:], num)
		if i < 0 {
			return false
		}
		i += offset
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(num):])
		if !unicode.IsDigit(before) && before != '.' && before != ',' && before != ':' && !unicode.IsDigit(after) {
			return true
		}
		offset = i + 1
	}
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
