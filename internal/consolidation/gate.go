package consolidation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Eligible rejects conversational noise before any consolidation provider call.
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
	return verdict, nil
}
