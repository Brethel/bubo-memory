package db

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// WHY: The Hindsight client sends budget as an enum ("low" | "mid" | "high")
// while Bubo's native clients send an integer. Decode both into a normalized
// FlexBudget; absent/zero keeps the caller's default-count behavior.
const (
	BudgetLow  = 5
	BudgetMid  = 20
	BudgetHigh = 50
)

type FlexBudget struct {
	set   bool
	Value int
}

func (b *FlexBudget) UnmarshalJSON(data []byte) error {
	raw := string(data)
	if raw == "null" {
		return nil
	}
	if unquoted, err := strconv.Unquote(raw); err == nil {
		switch unquoted {
		case "low":
			b.set, b.Value = true, BudgetLow
			return nil
		case "mid":
			b.set, b.Value = true, BudgetMid
			return nil
		case "high":
			b.set, b.Value = true, BudgetHigh
			return nil
		default:
			return fmt.Errorf("invalid budget %q: must be low, mid, high, or an integer", unquoted)
		}
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		return fmt.Errorf("invalid budget: must be low, mid, high, or an integer")
	}
	b.set, b.Value = true, n
	return nil
}

func (b *FlexBudget) Int(defaultValue int) int {
	if !b.set || b.Value == 0 {
		return defaultValue
	}
	return b.Value
}

// NewFlexBudget builds a preset budget for in-process callers (MCP tools),
// mirroring what the JSON decoders produce for HTTP clients.
func NewFlexBudget(value int) FlexBudget {
	return FlexBudget{set: true, Value: value}
}
