package opencode

import (
	"math"
	"testing"
)

func fp(v float64) *float64 { return &v }

func ptrVal(p *float64) float64 {
	if p == nil {
		return math.NaN()
	}
	return *p
}

func TestPlanEstimateDefaultShape(t *testing.T) {
	rates := OpenCodeBaseRates{APIID: "glm-5", Input: 1, Output: 3.2, CacheRead: fp(0.2)}

	p5, wk, mo := planEstimate("glm-5", rates, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 822 || ptrVal(wk) != 2060 || ptrVal(mo) != 4110 {
		t.Fatalf("oc-go = %v/%v/%v, want 822/2060/4110", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestPlanEstimateShapeOverridesKeyedByAPIID(t *testing.T) {
	ds := OpenCodeBaseRates{APIID: "deepseek-v4.1-flash", Input: 0.15, Output: 0.6, CacheRead: fp(0.003)}
	p5, wk, mo := planEstimate(ds.APIID, ds, "oc-go", 100, 100, nil)
	if ptrVal(p5) != 43300 || ptrVal(wk) != 108000 || ptrVal(mo) != 217000 {
		t.Fatalf("deepseek oc-go = %v/%v/%v, want 43300/108000/217000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	step := OpenCodeBaseRates{APIID: "step-5", Input: 1, Output: 2.7, CacheRead: fp(0.1)}
	p5, wk, mo = planEstimate(step.APIID, step, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 1700 || ptrVal(wk) != 4250 || ptrVal(mo) != 8500 {
		t.Fatalf("step-5 oc-go = %v/%v/%v, want 1700/4250/8500", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	// Keying by canonical DB id instead of bare API id misses the override
	// and falls back to the default shape (43000, not 43300).
	p5, _, _ = planEstimate("deepseek-v4.1-flash-1214", ds, "oc-go", 100, 100, nil)
	if ptrVal(p5) != 43000 {
		t.Fatalf("canonical-keyed lookup per5h = %v, want 43000 (default shape)", ptrVal(p5))
	}
}

func TestPlanEstimateCacheReadFallback(t *testing.T) {
	nilRates := OpenCodeBaseRates{APIID: "plain", Input: 2, Output: 4, CacheRead: nil}
	p5, wk, mo := planEstimate("plain", nilRates, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 90 || ptrVal(wk) != 225 || ptrVal(mo) != 450 {
		t.Fatalf("nil cache = %v/%v/%v, want 90/225/450", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	explicit := nilRates
	explicit.CacheRead = fp(2)
	p5b, _, _ := planEstimate("plain", explicit, "oc-go", 60, 60, nil)
	if ptrVal(p5b) != ptrVal(p5) {
		t.Fatalf("nil cache per5h %v != explicit input-rate cache %v", ptrVal(p5), ptrVal(p5b))
	}

	zeroRates := OpenCodeBaseRates{APIID: "plain", Input: 1, Output: 0, CacheRead: fp(0)}
	p5, wk, mo = planEstimate("plain", zeroRates, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 15000 || ptrVal(wk) != 37500 || ptrVal(mo) != 75000 {
		t.Fatalf("zero cache = %v/%v/%v, want 15000/37500/75000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestPlanEstimateGoRequests(t *testing.T) {
	rates := OpenCodeBaseRates{APIID: "glm-5", Input: 1, Output: 3.2, CacheRead: fp(0.2)}

	p5, wk, mo := planEstimate("glm-5", rates, "oc-go", 60, 60, fp(5000))
	if ptrVal(p5) != 5000 || ptrVal(wk) != 12500 || ptrVal(mo) != 25000 {
		t.Fatalf("go.requests oc-go = %v/%v/%v, want 5000/12500/25000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestPlanEstimateZeroCost(t *testing.T) {
	rates := OpenCodeBaseRates{APIID: "free", Input: 0, Output: 0, CacheRead: fp(0)}
	p5, wk, mo := planEstimate("free", rates, "oc-go", 60, 60, nil)
	if p5 != nil || wk != nil || mo != nil {
		t.Fatalf("zero cost = %v/%v/%v, want all nil", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestRoundSig(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{0, 0},
		{821.9178, 822},
		{3287.671, 3290},
		{43346.337, 43300},
		{9.99, 10},
		{999, 999},
		{1000, 1000},
		{1704.545, 1700},
		{5113.636, 5110},
	}
	for _, c := range cases {
		if got := roundSig(c.in); math.Abs(got-c.want) > 1e-9 {
			t.Fatalf("roundSig(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestPlanEstimateConsoleShapeOverridesLatest(t *testing.T) {
	kimiCache := 0.006
	kimi := OpenCodeBaseRates{APIID: "kimi-k3.2-flash", Input: 0.3, Output: 1.2, CacheRead: &kimiCache}
	p5, wk, mo := planEstimate(kimi.APIID, kimi, "oc-go", 15, 15, nil)
	if ptrVal(p5) != 2650 || ptrVal(wk) != 6630 || ptrVal(mo) != 13300 {
		t.Fatalf("kimi-k3.2-flash oc-go = %v/%v/%v, want 2650/6630/13300", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	museCache := 0.002
	muse := OpenCodeBaseRates{APIID: "muse-ember-1.1", Input: 0.07, Output: 0.35, CacheRead: &museCache}
	p5, wk, mo = planEstimate(muse.APIID, muse, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 41200 || ptrVal(wk) != 103000 || ptrVal(mo) != 206000 {
		t.Fatalf("muse-ember-1.1 oc-go = %v/%v/%v, want 41200/103000/206000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestRound3MatchesJSToPrecision(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{0, 0},
		{153846.153846, 154000},
		{1157.5, 1160},
		{2315, 2320},
		{216500, 217000},
		{21650, 21700},
		{108500, 109000},
		{108250, 108000},
		{11550, 11600},
		{303500, 304000},
	}
	for _, c := range cases {
		if got := round3(c.in); math.Abs(got-c.want) > 1e-6 {
			t.Errorf("round3(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
