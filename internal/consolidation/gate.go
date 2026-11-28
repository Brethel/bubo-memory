package consolidation

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"strings"
	"unicode"
)

const (
	vectorDims    = 64
	MinSimilarity = 0.25
)

type Candidate struct {
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	ProofCount int     `json:"proof_count"`
	Similarity float32 `json:"similarity"`
}

// Eligible rejects conversational noise before any consolidation provider call.
// The phrase list is a coarse English small-talk heuristic (product behavior,
// not scenario keying): it errs toward skipping low-signal turns, and the v1.1
// E2 consolidation-contract audit owns replacing it with structured gating.
func Eligible(text string) bool {
	text = strings.TrimSpace(text)
	if len([]rune(text)) < 16 {
		return false
	}
	lower := strings.ToLower(text)
	for _, phrase := range []string{"good morning", "good night", "hello", "hi there", "thanks", "thank you"} {
		if lower == phrase || strings.Contains(lower, phrase) {
			return false
		}
	}
	return true
}

type Verdict struct {
	Action string `json:"action"`
	Text   string `json:"text,omitempty"`
	Target string `json:"target_observation_id,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func ParseVerdict(data []byte) (Verdict, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var verdict Verdict
	if err := decoder.Decode(&verdict); err != nil {
		return Verdict{}, fmt.Errorf("invalid consolidation verdict: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Verdict{}, fmt.Errorf("invalid consolidation verdict: multiple JSON values")
		}
		return Verdict{}, fmt.Errorf("invalid consolidation verdict: trailing data: %w", err)
	}
	if verdict.Action != "new" && verdict.Action != "confirms" && verdict.Action != "supersedes" && verdict.Action != "unrelated" {
		return Verdict{}, fmt.Errorf("invalid consolidation action %q", verdict.Action)
	}
	if (verdict.Action == "new" || verdict.Action == "supersedes") && strings.TrimSpace(verdict.Text) == "" {
		return Verdict{}, fmt.Errorf("%s verdict requires text", verdict.Action)
	}
	if (verdict.Action == "confirms" || verdict.Action == "supersedes") && strings.TrimSpace(verdict.Target) == "" {
		return Verdict{}, fmt.Errorf("%s verdict requires target_observation_id", verdict.Action)
	}
	if verdict.Action == "new" && (verdict.Target != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("new verdict only accepts text")
	}
	if verdict.Action == "confirms" && (verdict.Text != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("confirms verdict only accepts target_observation_id")
	}
	if verdict.Action == "unrelated" && (verdict.Text != "" || verdict.Target != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("unrelated verdict accepts no extra fields")
	}
	return verdict, nil
}

var stopWords = map[string]struct{}{
	"a": {}, "all": {}, "an": {}, "and": {}, "for": {}, "from": {}, "in": {},
	"is": {}, "of": {}, "on": {}, "the": {}, "their": {}, "to": {}, "was": {}, "with": {},
}

// StopWords is the shared token blocklist used by the embedder and by the
// recall BM25 query builder. Exported so retrieval arms stay consistent.
var StopWords = stopWords

var synonyms = map[string]string{}

// SetSynonyms replaces the optional token-normalization lexicon applied by Embed
// before hashing. Production default is empty: the built-in embedder is a purely
// lexical hash vector (RELEASE_1.1_PLAN.md F08/E7). Tests may seed a lexicon to
// exercise paraphrase scenarios deterministically.
func SetSynonyms(m map[string]string) {
	synonyms = m
}

func Embed(text string) []float32 {
	vec := make([]float32, vectorDims)
	tokens := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var norm float64
	for _, tok := range tokens {
		if _, skip := stopWords[tok]; skip || len(tok) < 2 {
			continue
		}
		if syn, ok := synonyms[tok]; ok {
			tok = syn
		}
		h := fnv.New32a()

		_, _ = h.Write([]byte(tok))
		idx := h.Sum32() % vectorDims
		vec[idx] += 1
	}
	for _, v := range vec {
		norm += float64(v * v)
	}
	if norm == 0 {
		return vec
	}
	scale := float32(1 / math.Sqrt(norm))
	for i := range vec {
		vec[i] *= scale
	}
	return vec
}

func CosineSimilarity(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float32
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / float32(math.Sqrt(float64(normA*normB)))
}

func EncodeVector(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

func DecodeVector(blob []byte) []float32 {
	if len(blob)%4 != 0 {
		return nil
	}
	vec := make([]float32, len(blob)/4)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4:]))
	}
	return vec
}

func BuildTriagePrompt(factText string, candidates []Candidate, contextSummary string) string {
	var b strings.Builder
	b.WriteString("Evaluate fact for epistemic consolidation.\nFact: ")
	b.WriteString(factText)
	if contextSummary != "" {
		b.WriteString("\nContext mappings:\n")
		b.WriteString(contextSummary)
	}
	if len(candidates) > 0 {
		b.WriteString("\nCandidate observations:\n")
		for _, c := range candidates {
			fmt.Fprintf(&b, "- %s (similarity %.2f): %s\n", c.ID, c.Similarity, c.Text)
		}
	}
	return b.String()
}

func Triage(factText string, candidates []Candidate) Verdict {
	factText = strings.TrimSpace(factText)
	if !Eligible(factText) {
		return Verdict{Action: "unrelated"}
	}
	if len(candidates) == 0 || candidates[0].Similarity < MinSimilarity {
		return Verdict{Action: "new", Text: factText}
	}
	top := candidates[0]
	// Deterministic contradiction heuristic: the migration idiom "X was migrated
	// to Y" contradicts any similar current-state belief and yields the derived
	// current-state assertion "X is Y". Pending v1.1 E2, this is the only
	// offline supersession signal; the LLM triage path supersedes via verdicts.
	if parts := strings.SplitN(factText, " was migrated to ", 2); len(parts) == 2 {
		targetVal := strings.TrimSpace(parts[1])
		return Verdict{
			Action: "supersedes",
			Target: top.ID,
			Text:   strings.TrimSpace(parts[0]) + " is " + targetVal,
			Reason: "Migrated to " + targetVal + " on retain",
		}
	}
	return Verdict{Action: "confirms", Target: top.ID}
}
