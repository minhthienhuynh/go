package tokenharbor

import (
	"math"
	"testing"
)

func TestEffectivePricingScale(t *testing.T) {
	cases := []struct {
		name                                  string
		in, out, read, write, effective, want float64
	}{
		{"doubles catalog price", .15, .6, .003, 0, .001848, 2},
		{"keeps promo price", .15, .6, .003, 0, .000924, 1},
		{"uses cache write as uncached when positive", .1, .5, .01, .125, .00083, 1},
		{"scales cache write", .15, .6, .003, .001, .001252, 2},
		{"raw cost zero falls back to 1", 0, 0, 0, 0, .001, 1},
		{"effective cost zero falls back to 1", .15, .6, .003, 0, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := effectivePricingScale(tc.in, tc.out, tc.read, tc.write, tc.effective); math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("scale = %v, want %v", got, tc.want)
			}
		})
	}
}
