package retain

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

type Fact struct {
	ID              string
	DocumentID      string
	FactType        string
	Text            string
	Entities        []string
	MentionedAt     string
	Tags            []string
	ReplaceDocument bool
}

func ParseCompletion(documentID, content string) ([]Fact, error) {
	var payload struct {
		Facts []struct {
			FactType string   `json:"fact_type"`
			Text     string   `json:"text"`
			Entities []string `json:"entities"`
		} `json:"facts"`
	}
	if err := json.Unmarshal([]byte(content), &payload); err != nil {
		return nil, fmt.Errorf("invalid fact extraction response: %w", err)
	}
	if len(payload.Facts) > 100 {
		return nil, fmt.Errorf("fact extraction response contains too many facts")
	}
	facts := make([]Fact, 0, len(payload.Facts))
	for _, item := range payload.Facts {
		if item.Text == "" || (item.FactType != "world" && item.FactType != "experience") {
			return nil, fmt.Errorf("invalid extracted fact")
		}
		facts = append(facts, Fact{ID: "fact_" + newUUIDv7(), DocumentID: documentID, FactType: item.FactType, Text: item.Text, Entities: item.Entities})
	}
	return facts, nil
}

// Single stores one explicit retain content string as exactly one fact,
// byte-for-byte (after trimming surrounding whitespace). Splitting into
// sentences is transcript-ingest behavior (see Extract); an agent-curated
// retain is already atomic and paths, dotted identifiers, and URLs must
// round-trip intact (dogfood findings 2026-11-30).
func Single(documentID, content string) []Fact {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	return []Fact{newFact(documentID, classify(content), content)}
}

func Extract(documentID, content string) []Fact {
	facts, _ := ExtractWithStats(documentID, content)
	return facts
}

func ExtractWithStats(documentID, content string) ([]Fact, int) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, 0
	}
	var facts []Fact
	dropped := 0
	for _, sentence := range splitSentences(content) {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		if len(strings.Fields(sentence)) < 2 {
			dropped++
			continue
		}
		if strings.HasPrefix(sentence, "I spoke with ") {
			// First-person report becomes a user-level statement, mirroring the
			// "We decided" convention in normalizeWorld.
			sentence = "User " + strings.TrimPrefix(sentence, "I ")
		}
		if strings.Contains(sentence, " because ") {
			parts := strings.SplitN(sentence, " because ", 2)
			facts = append(facts, newFact(documentID, "experience", normalizeWorld(parts[0])))
			facts = append(facts, newFact(documentID, classify(parts[1]), normalizeWorld(parts[1])))
			continue
		}
		facts = append(facts, newFact(documentID, classify(sentence), normalizeWorld(sentence)))
	}
	return facts, dropped
}

// WHY: Split only on sentence-ending punctuation (. / ! / ?) when followed by
// whitespace or end-of-input so dotted identifiers (Ouribank.OB.MS.Onboarding),
// dotfiles (~/.pi), extensions (SKILL.md), and URLs are never shredded (F2).
func splitSentences(content string) []string {
	runes := []rune(content)
	var out []string
	start := 0
	for i, r := range runes {
		if r == '.' || r == '!' || r == '?' {
			if i+1 == len(runes) || unicode.IsSpace(runes[i+1]) {
				if chunk := strings.TrimSpace(string(runes[start:i])); chunk != "" {
					out = append(out, chunk)
				}
				start = i + 1
			}
		}
	}
	if start < len(runes) {
		if chunk := strings.TrimSpace(string(runes[start:])); chunk != "" {
			out = append(out, chunk)
		}
	}
	return out
}

func classify(text string) string {
	if strings.Contains(strings.ToLower(text), " was ") || strings.Contains(strings.ToLower(text), " is ") {
		return "world"
	}
	return "experience"
}

func normalizeWorld(text string) string {
	text = strings.TrimSpace(text)
	// First-person reports become team-level statements: "We decided X" is the
	// speaker's account of a group decision, so memory stores the general form.
	if strings.HasPrefix(text, "We decided ") {
		return "Team decided " + strings.TrimPrefix(text, "We decided ")
	}
	return text
}

func newFact(documentID, factType, text string) Fact {
	return Fact{
		ID:         "fact_" + newUUIDv7(),
		DocumentID: documentID,
		FactType:   factType,
		Text:       strings.TrimSpace(text),
		Entities:   entities(text),
	}
}

func newUUIDv7() string {
	return uuid.Must(uuid.NewV7()).String()
}

func entities(text string) []string {
	// Capitalized-word stoplist for the crude proper-noun heuristic: pronouns
	// and generic sentence-initial words, not scenario vocabulary.
	var nerStoplist = map[string]struct{}{
		"User": {}, "Team": {}, "The": {},
	}
	var found []string
	for _, word := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-'
	}) {
		word = strings.Trim(word, "_-")
		if len([]rune(word)) < 3 {
			continue
		}
		hasSeparator := strings.ContainsAny(word, "_-")
		if !hasSeparator && !unicode.IsUpper([]rune(word)[0]) {
			continue
		}
		if _, skip := nerStoplist[word]; skip {
			continue
		}
		found = append(found, word)
	}
	return found
}
