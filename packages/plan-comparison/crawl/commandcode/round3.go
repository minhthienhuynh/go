package commandcode

import "math"

// round3 rounds n to 3 significant digits half away from zero, matching JS Number(n.toPrecision(3)).
func round3(n float64) float64 {
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	abs := math.Abs(n)
	exp := int(math.Floor(math.Log10(abs))) - 2
	rounded := math.Floor(abs*math.Pow10(-exp)+0.5) * math.Pow10(exp)
	if n < 0 {
		return -rounded
	}
	return rounded
}
