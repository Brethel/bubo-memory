package consolidation

import (
	"sync"
	"testing"
)

func TestEligibleRejectsFragments(t *testing.T) {
	// Dogfood regression: token/path shards must never reach triage or become
	// observations. See docs/dogfooding/BUBO_DIAG_2026-11-30-1796055160.md.
	for _, fragment := range []string{
		"MS",
		"OB",
		"Orquestrador",
		"pi/agent/skills/ouribank-authenticated-browser/SKILL",
		"~/.cache/ouribank-auth-browser/chromium-profile",
		"https://servicedesk.ourinvest.com.br/browse/GLPI-131042",
	} {
		if Eligible(fragment) {
			t.Fatalf("Eligible(%q) = true, want false for fragment", fragment)
		}
	}
	if !Eligible("The POST /ob/onboarding/v1/transhipment endpoint lives in Ouribank.OB.MS.Onboarding") {
		t.Fatal("Eligible rejected a genuine multi-token sentence")
	}
}

func TestEligibleSkipsEphemeralConversation(t *testing.T) {
	for _, text := range []string{"Hi there", "User said good morning", "Thanks"} {
		if Eligible(text) {
			t.Fatalf("Eligible(%q) = true", text)
		}
	}
	if !Eligible("User prefers dark mode in all editors") {
		t.Fatal("durable fact was rejected")
	}
}

func TestParseVerdictStrictActions(t *testing.T) {
	verdict, err := ParseVerdict([]byte(`{"action":"confirms","target_observation_id":"obs-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if verdict.Action != "confirms" {
		t.Fatalf("action = %q", verdict.Action)
	}
	for _, input := range []string{
		`{"action":"maybe"}`,
		`{"action":"new"}`,
		`{"action":"new","text":"ok","target_observation_id":"obs-1"}`,
		`{"action":"confirms"}`,
		`{"action":"confirms","target_observation_id":"obs-1","text":"extra"}`,
		`{"action":"supersedes","text":"only text"}`,
		`{"action":"unrelated","text":"nope"}`,
		`{"action":"unrelated","extra":"nope"}`,
		`{"action":"unrelated"}{"action":"unrelated"}`,
		`{"action":"unrelated"} trailing`,
	} {
		if _, err := ParseVerdict([]byte(input)); err == nil {
			t.Fatalf("ParseVerdict(%s) succeeded", input)
		}
	}
}

func TestVectorSimilarityAndEncoding(t *testing.T) {
	obs := Embed("User prefers dark mode in all editors")
	corroborating := Embed("User set their IDE theme to dark mode")
	unrelated := Embed("Primary database is PostgreSQL")

	sim := CosineSimilarity(obs, corroborating)
	if sim < MinSimilarity {
		t.Fatalf("corroborating similarity = %v, want >= %v", sim, MinSimilarity)
	}
	if got := CosineSimilarity(obs, unrelated); got >= MinSimilarity {
		t.Fatalf("unrelated similarity = %v, want < %v", got, MinSimilarity)
	}

	blob := EncodeVector(obs)
	decoded := DecodeVector(blob)
	if len(decoded) != len(obs) || CosineSimilarity(obs, decoded) < 0.999 {
		t.Fatalf("round-trip vector mismatch")
	}
	if DecodeVector([]byte{1, 2, 3}) != nil {
		t.Fatal("expected nil for misaligned vector blob")
	}
	emptyVec := Embed("the and of")
	if CosineSimilarity(obs, emptyVec) != 0 || CosineSimilarity(nil, obs) != 0 {
		t.Fatal("expected 0 cosine similarity for zero/mismatched vectors")
	}
	prompt := BuildTriagePrompt("Fact text", []Candidate{{ID: "obs_1", Text: "Candidate", Similarity: 0.5}}, "- alias -> canonical (entity)")
	if prompt == "" {
		t.Fatal("expected non-empty triage prompt")
	}
	if got := Triage("hi", nil); got.Action != ActionUnrelated {
		t.Fatalf("Triage(short) = %+v, want unrelated", got)
	}
}

func TestDeterministicTriageVerdicts(t *testing.T) {
	novel := Triage("Dev server runs on port 8080", nil)
	if novel.Action != "new" || novel.Text != "Dev server runs on port 8080" {
		t.Fatalf("novel verdict = %+v", novel)
	}

	confirm := Triage("User set their IDE theme to dark mode", []Candidate{{
		ID:         "obs_1",
		Text:       "User prefers dark mode in all editors",
		ProofCount: 1,
		Similarity: 0.55,
	}})
	if confirm.Action != "confirms" || confirm.Target != "obs_1" {
		t.Fatalf("confirm verdict = %+v", confirm)
	}

	supersede := Triage("Primary database was migrated to SQLite3", []Candidate{{
		ID:         "obs_2",
		Text:       "Primary database is PostgreSQL",
		ProofCount: 2,
		Similarity: 0.55,
	}})
	if supersede.Action != "supersedes" || supersede.Target != "obs_2" || supersede.Text != "Primary database is SQLite3" || supersede.Reason != "Migrated to SQLite3 on retain" {
		t.Fatalf("supersede verdict = %+v", supersede)
	}
}

func TestSetSynonymsConcurrentSafetyAndStopWords(t *testing.T) {
	if !IsStopWord("the") || !IsStopWord("what") || IsStopWord("sqlite") {
		t.Fatal("unexpected IsStopWord result")
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			SetSynonyms(map[string]string{"bird": "owl"})
		}()
		go func() {
			defer wg.Done()
			_ = Embed("The mechanical owl bird")
		}()
	}
	wg.Wait()
	SetSynonyms(nil)
}
