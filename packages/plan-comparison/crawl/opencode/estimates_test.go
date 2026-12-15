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

	p5, wk, mo = planEstimate("glm-5", rates, "oc-go-plus", 240, 60, nil)
	if ptrVal(p5) != 3290 || ptrVal(wk) != 8220 || ptrVal(mo) != 16400 {
		t.Fatalf("oc-go-plus = %v/%v/%v, want 3290/8220/16400", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
}

func TestPlanEstimateShapeOverridesKeyedByAPIID(t *testing.T) {
	ds := OpenCodeBaseRates{APIID: "deepseek-v4.1-flash", Input: 0.15, Output: 0.6, CacheRead: fp(0.003)}
	p5, wk, mo := planEstimate(ds.APIID, ds, "oc-go", 100, 100, nil)
	if ptrVal(p5) != 43300 || ptrVal(wk) != 108000 || ptrVal(mo) != 216000 {
		t.Fatalf("deepseek oc-go = %v/%v/%v, want 43300/108000/216000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
	p5, wk, mo = planEstimate(ds.APIID, ds, "oc-go-plus", 200, 100, nil)
	if ptrVal(p5) != 86700 || ptrVal(wk) != 217000 || ptrVal(mo) != 434000 {
		t.Fatalf("deepseek oc-go-plus = %v/%v/%v, want 86700/217000/434000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	step := OpenCodeBaseRates{APIID: "step-5", Input: 1, Output: 2.7, CacheRead: fp(0.1)}
	p5, wk, mo = planEstimate(step.APIID, step, "oc-go", 60, 60, nil)
	if ptrVal(p5) != 1700 || ptrVal(wk) != 4250 || ptrVal(mo) != 8500 {
		t.Fatalf("step-5 oc-go = %v/%v/%v, want 1700/4250/8500", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}
	p5, wk, mo = planEstimate(step.APIID, step, "oc-go-plus", 180, 60, nil)
	if ptrVal(p5) != 5110 || ptrVal(wk) != 12800 || ptrVal(mo) != 25600 {
		t.Fatalf("step-5 oc-go-plus = %v/%v/%v, want 5110/12800/25600", ptrVal(p5), ptrVal(wk), ptrVal(mo))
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
	p5, wk, mo = planEstimate("glm-5", rates, "oc-go-plus", 240, 60, fp(5000))
	if ptrVal(p5) != 20000 || ptrVal(wk) != 50000 || ptrVal(mo) != 100000 {
		t.Fatalf("go.requests oc-go-plus = %v/%v/%v, want 20000/50000/100000", ptrVal(p5), ptrVal(wk), ptrVal(mo))
	}

	// Zero go usage falls back to the cost formula.
	p5, wk, mo = planEstimate("glm-5", rates, "oc-go-plus", 240, 0, fp(5000))
	if ptrVal(p5) != 3290 || ptrVal(wk) != 8220 || ptrVal(mo) != 16400 {
		t.Fatalf("goUsage=0 fallback = %v/%v/%v, want 3290/8220/16400", ptrVal(p5), ptrVal(wk), ptrVal(mo))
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
