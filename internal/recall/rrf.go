package recall

import "sort"

const DefaultK = 60

type ScoredID struct {
	ID    string
	Score float64
}

func FuseRRF(k int, arms ...[]string) []ScoredID {
	if k <= 0 {
		k = DefaultK
	}
	scores := make(map[string]float64)
	for _, arm := range arms {
		seenInArm := make(map[string]struct{}, len(arm))
		rank := 1
		for _, id := range arm {
			if id == "" {
				continue
			}
			if _, dup := seenInArm[id]; dup {
				continue
			}
			seenInArm[id] = struct{}{}
			scores[id] += 1.0 / float64(k+rank)
			rank++
		}
	}
	out := make([]ScoredID, 0, len(scores))
	for id, score := range scores {
		out = append(out, ScoredID{ID: id, Score: score})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].ID < out[j].ID
		}
		return out[i].Score > out[j].Score
	})
	return out
}
