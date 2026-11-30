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
	"sync"
	"unicode"
)

const (
	vectorDims       = 64
	bytesPerFloat32  = 4
	minEligibleRunes = 16
	minTokenLen      = 2
	MinSimilarity    = 0.25

	ActionNew        = "new"
	ActionConfirms   = "confirms"
	ActionSupersedes = "supersedes"
	ActionUnrelated  = "unrelated"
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
// Single-token shards (paths, URLs, bare identifiers) are fragments, never
// propositions: they must not reach triage or become observations (dogfood
// findings 2026-11-30).
func Eligible(text string) bool {
	text = strings.TrimSpace(text)
	if len([]rune(text)) < minEligibleRunes {
		return false
	}
	if len(strings.Fields(text)) < 2 {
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
	if verdict.Action != ActionNew && verdict.Action != ActionConfirms && verdict.Action != ActionSupersedes && verdict.Action != ActionUnrelated {
		return Verdict{}, fmt.Errorf("invalid consolidation action %q", verdict.Action)
	}
	if (verdict.Action == ActionNew || verdict.Action == ActionSupersedes) && strings.TrimSpace(verdict.Text) == "" {
		return Verdict{}, fmt.Errorf("%s verdict requires text", verdict.Action)
	}
	if (verdict.Action == ActionConfirms || verdict.Action == ActionSupersedes) && strings.TrimSpace(verdict.Target) == "" {
		return Verdict{}, fmt.Errorf("%s verdict requires target_observation_id", verdict.Action)
	}
	if verdict.Action == ActionNew && (verdict.Target != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("new verdict only accepts text")
	}
	if verdict.Action == ActionConfirms && (verdict.Text != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("confirms verdict only accepts target_observation_id")
	}
	if verdict.Action == ActionUnrelated && (verdict.Text != "" || verdict.Target != "" || verdict.Reason != "") {
		return Verdict{}, fmt.Errorf("unrelated verdict accepts no extra fields")
	}
	return verdict, nil
}

// WHY: One shared English function-word blocklist prevents the embedder, BM25
// query builder, and reflect history scanner from drifting onto separate lists.
var stopWords = map[string]struct{}{
	"a": {}, "all": {}, "an": {}, "and": {}, "are": {}, "for": {}, "from": {},
	"how": {}, "in": {}, "is": {}, "of": {}, "on": {}, "the": {}, "their": {},
	"to": {}, "was": {}, "what": {}, "when": {}, "where": {}, "who": {},
	"why": {}, "with": {},
}

// StopWords is exported for read-only inspection; callers should prefer IsStopWord.
var StopWords = stopWords

func IsStopWord(token string) bool {
	_, ok := stopWords[strings.ToLower(token)]
	return ok
}

var (
	// WHY: Guard synonyms with an RWMutex so concurrent tests calling SetSynonyms
	// cannot race with goroutines calling Embed.
	synonymsMu sync.RWMutex
	synonyms   = map[string]string{}
)

// SetSynonyms replaces the optional token-normalization lexicon applied by Embed
// before hashing. Production default is empty: the built-in embedder is a purely
// lexical hash vector (RELEASE_1.1_PLAN.md F08/E7).
func SetSynonyms(m map[string]string) {
	copied := make(map[string]string, len(m))
	for k, v := range m {
		copied[k] = v
	}
	synonymsMu.Lock()
	synonyms = copied
	synonymsMu.Unlock()
}

func Embed(text string) []float32 {
	vec := make([]float32, vectorDims)
	tokens := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	synonymsMu.RLock()
	activeSynonyms := synonyms
	synonymsMu.RUnlock()

	var norm float64
	for _, tok := range tokens {
		if IsStopWord(tok) || len(tok) < minTokenLen {
			continue
		}
		if syn, ok := activeSynonyms[tok]; ok {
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
	buf := make([]byte, len(vec)*bytesPerFloat32)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*bytesPerFloat32:], math.Float32bits(v))
	}
	return buf
}

func DecodeVector(blob []byte) []float32 {
	if len(blob)%bytesPerFloat32 != 0 {
		return nil
	}
	vec := make([]float32, len(blob)/bytesPerFloat32)
	for i := range vec {
		vec[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*bytesPerFloat32:]))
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
		return Verdict{Action: ActionUnrelated}
	}
	if len(candidates) == 0 || candidates[0].Similarity < MinSimilarity {
		return Verdict{Action: ActionNew, Text: factText}
	}
	top := candidates[0]
	// Deterministic contradiction heuristic: the migration idiom "X was migrated
	// to Y" contradicts any similar current-state belief and yields the derived
	// current-state assertion "X is Y". Pending v1.1 E2, this is the only
	// offline supersession signal; the LLM triage path supersedes via verdicts.
	if parts := strings.SplitN(factText, " was migrated to ", 2); len(parts) == 2 {
		targetVal := strings.TrimSpace(parts[1])
		return Verdict{
			Action: ActionSupersedes,
			Target: top.ID,
			Text:   strings.TrimSpace(parts[0]) + " is " + targetVal,
			Reason: "Migrated to " + targetVal + " on retain",
		}
	}
	return Verdict{Action: ActionConfirms, Target: top.ID}
}
