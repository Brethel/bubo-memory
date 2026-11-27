package consolidation

import "testing"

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
		`{"action":"confirms"}`,
		`{"action":"unrelated","extra":"nope"}`,
	} {
		if _, err := ParseVerdict([]byte(input)); err == nil {
			t.Fatalf("ParseVerdict(%s) succeeded", input)
		}
	}
}
