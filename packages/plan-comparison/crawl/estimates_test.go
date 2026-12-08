package crawl_test

import (
	"testing"

	"plancomparison/crawl"
)

func TestRound1AndRound3(t *testing.T) {
	if got := crawl.Round1(45.67); got != 45.7 {
		t.Fatalf("Round1(45.67) = %v, want 45.7", got)
	}
	if got := crawl.Round1(12.34); got != 12.3 {
		t.Fatalf("Round1(12.34) = %v, want 12.3", got)
	}
	if got := crawl.Round3(153846.153846); got != 154000 {
		t.Fatalf("Round3(153846.153846) = %v, want 154000", got)
	}
	if got := crawl.Round3(1157.5); got != 1160 {
		t.Fatalf("Round3(1157.5) = %v, want 1160", got)
	}
	if got := crawl.Round3(2315); got != 2320 {
		t.Fatalf("Round3(2315) = %v, want 2320", got)
	}
	if got := crawl.Round3(0); got != 0 {
		t.Fatalf("Round3(0) = %v, want 0", got)
	}
}
