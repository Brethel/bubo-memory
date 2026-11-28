package recall

import (
	"math"
	"testing"
)

func TestFuseRRFCombinesAndDeduplicatesArms(t *testing.T) {
	semantic := []string{"mem_2", "mem_1"}
	bm25 := []string{"mem_2", "mem_3"}
	graph := []string{"mem_4", "mem_2"}

	fused := FuseRRF(DefaultK, semantic, bm25, graph)
	if len(fused) != 4 {
		t.Fatalf("got %d fused items, want 4: %+v", len(fused), fused)
	}
	if fused[0].ID != "mem_2" {
		t.Fatalf("top ranked ID = %q, want mem_2", fused[0].ID)
	}
	wantMem2 := 1.0/(60+1) + 1.0/(60+1) + 1.0/(60+2)
	if math.Abs(fused[0].Score-wantMem2) > 1e-9 {
		t.Fatalf("mem_2 score = %v, want %v", fused[0].Score, wantMem2)
	}

	// Tie-breaking, duplicate within single arm, empty ID, and k<=0 fallback.
	tied := FuseRRF(0, []string{"", "mem_b", "mem_b"}, []string{"mem_a"})
	if len(tied) != 2 || tied[0].ID != "mem_a" || tied[1].ID != "mem_b" {
		t.Fatalf("tied = %+v, want [mem_a mem_b]", tied)
	}
}
