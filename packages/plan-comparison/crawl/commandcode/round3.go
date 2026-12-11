package commandcode

import (
	"math"
	"strconv"
)

// round3 rounds n to 3 significant digits (matching JS Number(n.toPrecision(3))).
func round3(n float64) float64 {
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	v, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 3, 64), 64)
	if err != nil {
		return n
	}
	return v
}
