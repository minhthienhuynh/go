package crawl

import (
	"math"
	"strconv"
)

// Round1 rounds n to 1 decimal place.
func Round1(n float64) float64 {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	return math.Round(n*10) / 10
}

// Round3 rounds n to 3 significant digits (matching JS Number(n.toPrecision(3))).
func Round3(n float64) float64 {
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	v, err := strconv.ParseFloat(strconv.FormatFloat(n, 'g', 3, 64), 64)
	if err != nil {
		return n
	}
	return v
}
