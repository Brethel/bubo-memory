package retain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestExtractConversationIntoAtomicFacts(t *testing.T) {
	facts := Extract("doc-1", "I spoke with Bob today. We decided to rewrite the memory engine in Go because Python was too slow.")
	want := []struct {
		kind string
		text string
	}{
		{"experience", "User spoke with Bob today"},
		{"experience", "Team decided to rewrite the memory engine in Go"},
		{"world", "Python was too slow"},
	}
	if len(facts) != len(want) {
		t.Fatalf("got %d facts, want %d: %+v", len(facts), len(want), facts)
	}
	for i, expected := range want {
		if facts[i].FactType != expected.kind || facts[i].Text != expected.text {
			t.Errorf("fact %d = (%q, %q), want (%q, %q)", i, facts[i].FactType, facts[i].Text, expected.kind, expected.text)
		}
	}
	if len(facts[0].Entities) != 1 || facts[0].Entities[0] != "Bob" {
		t.Fatalf("entities = %v, want [Bob]", facts[0].Entities)
	}
	for _, f := range facts {
		parsed, err := uuid.Parse(strings.TrimPrefix(f.ID, "fact_"))
		if err != nil || parsed.Version() != 7 {
			t.Fatalf("fact ID %q is not UUIDv7 (err=%v)", f.ID, err)
		}
	}
}

func TestExtractRejectsEmptyContent(t *testing.T) {
	if facts := Extract("doc-1", "   "); len(facts) != 0 {
		t.Fatalf("got %d facts for empty content", len(facts))
	}
}

func TestExtractIncludesServiceAliasAndDatabaseEntities(t *testing.T) {
	facts := Extract("doc-1", "The auth_service was migrated to SQLite3.")
	if len(facts) != 1 || len(facts[0].Entities) != 2 || facts[0].Entities[0] != "auth_service" || facts[0].Entities[1] != "SQLite3" {
		t.Fatalf("facts = %+v", facts)
	}
}

func TestParseCompletionValidationBranches(t *testing.T) {
	facts, err := ParseCompletion("doc-1", `{"facts":[{"fact_type":"world","text":"SQLite uses WAL mode","entities":["SQLite"]}]}`)
	if err != nil || len(facts) != 1 {
		t.Fatalf("ParseCompletion valid = %+v, err = %v", facts, err)
	}
	for _, bad := range []string{
		`not-json`,
		`{"facts":[{"fact_type":"invalid","text":"x"}]}`,
		`{"facts":[{"fact_type":"world","text":""}]}`,
	} {
		if _, err := ParseCompletion("doc-1", bad); err == nil {
			t.Fatalf("ParseCompletion(%s) unexpectedly succeeded", bad)
		}
	}
	var many strings.Builder
	many.WriteString(`{"facts":[`)
	for i := 0; i < 101; i++ {
		if i > 0 {
			many.WriteByte(',')
		}
		many.WriteString(`{"fact_type":"world","text":"fact"}`)
	}
	many.WriteString(`]}`)
	if _, err := ParseCompletion("doc-1", many.String()); err == nil {
		t.Fatal("expected error for >100 facts")
	}
}
