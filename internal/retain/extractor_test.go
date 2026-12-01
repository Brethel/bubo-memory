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

func TestSingleKeepsContentIntact(t *testing.T) {
	// Dogfood regression: paths, dotted identifiers, and URLs must survive
	// explicit retain byte-for-byte. Splitting belongs to transcript ingest.
	for _, content := range []string{
		"The POST /ob/onboarding/v1/transhipment endpoint lives in Ouribank.OB.MS.Onboarding (branch rc/homologacao-v2, NVO-772), not in Ouribank.OB.WKR.Orquestrador",
		"Skill ouribank-authenticated-browser (/home/brethel/.pi/agent/skills/ouribank-authenticated-browser/SKILL.md) wraps Playwright via scripts/auth-browser-fetch.mjs",
		"The deploy checklist lives at https://docs.example.test/runbook?id=42&section=deploy",
	} {
		facts := Single("doc_x", content)
		if len(facts) != 1 {
			t.Fatalf("Single(%q) produced %d facts, want 1", content, len(facts))
		}
		if facts[0].Text != content {
			t.Fatalf("stored text differs:\n got: %q\nwant: %q", facts[0].Text, content)
		}
		if facts[0].DocumentID != "doc_x" || facts[0].FactType == "" || facts[0].ID == "" {
			t.Fatalf("fact = %+v", facts[0])
		}
	}
	if facts := Single("doc_x", "   "); len(facts) != 0 {
		t.Fatalf("Single whitespace produced %d facts", len(facts))
	}
}

func TestExtractIncludesServiceAliasAndDatabaseEntities(t *testing.T) {
	facts := Extract("doc-1", "The auth_service was migrated to SQLite3.")
	if len(facts) != 1 || len(facts[0].Entities) != 2 || facts[0].Entities[0] != "auth_service" || facts[0].Entities[1] != "SQLite3" {
		t.Fatalf("facts = %+v", facts)
	}
}

func TestExtractPreservesDottedIdentifiersPathsAndURLs(t *testing.T) {
	// Dogfood regression (F2): Extract must split only on real sentence boundaries
	// (. / ! / ? followed by whitespace or end-of-string), never inside dotted
	// identifiers, filesystem paths, dotfiles, extensions, or URLs.
	qsa := "The POST /ob/onboarding/v1/transhipment endpoint (including the PJ branch with personType, company, partners, legalRepresentatives) lives in Ouribank.OB.MS.Onboarding (branch rc/homologacao-v2, NVO-772), not in Ouribank.OB.WKR.Orquestrador. The Orquestrador only reads the persisted QSA from DBOBC01 tables TBOBC_DadosAcionista and TBOBC_DadosRepresentanteLegal."
	qsaFacts := Extract("doc-qsa", qsa)
	if len(qsaFacts) != 2 {
		t.Fatalf("Extract(qsa) returned %d facts, want 2: %+v", len(qsaFacts), qsaFacts)
	}
	if !strings.Contains(qsaFacts[0].Text, "Ouribank.OB.MS.Onboarding") || !strings.Contains(qsaFacts[0].Text, "Ouribank.OB.WKR.Orquestrador") {
		t.Fatalf("qsaFacts[0] lost dotted repo names: %q", qsaFacts[0].Text)
	}

	browser := "Skill ouribank-authenticated-browser (/home/brethel/.pi/agent/skills/ouribank-authenticated-browser/SKILL.md) wraps Playwright persistent Chromium context (~/.cache/ouribank-auth-browser/chromium-profile) via scripts/auth-browser-fetch.mjs to reuse cached auth cookies headlessly and fall back to headed interactive login when inspecting GLPI ServiceDesk (servicedesk.ourinvest.com.br) or SSO-protected portals."
	browserFacts := Extract("doc-browser", browser)
	if len(browserFacts) != 1 {
		t.Fatalf("Extract(browser) returned %d facts, want 1: %+v", len(browserFacts), browserFacts)
	}
	for _, piece := range []string{
		"/home/brethel/.pi/agent/skills/ouribank-authenticated-browser/SKILL.md",
		"~/.cache/ouribank-auth-browser/chromium-profile",
		"scripts/auth-browser-fetch.mjs",
		"servicedesk.ourinvest.com.br",
	} {
		if !strings.Contains(browserFacts[0].Text, piece) {
			t.Fatalf("browserFacts[0] missing %q in %q", piece, browserFacts[0].Text)
		}
	}

	// Single-token noise chunks after a sentence boundary are dropped and counted.
	withNoise, dropped := ExtractWithStats("doc-noise", "The Orquestrador reads persisted QSA tables. OB. MS.")
	if len(withNoise) != 1 || withNoise[0].Text != "The Orquestrador reads persisted QSA tables" || dropped != 2 {
		t.Fatalf("ExtractWithStats(withNoise) = %+v, dropped=%d, want 1 clean fact and dropped=2", withNoise, dropped)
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
