package opencode

import "math"

type requestShape struct {
	input  float64
	cached float64
	output float64
}

var defaultOpenCodeShape = requestShape{input: 800, cached: 65000, output: 250}

// Transcribed from the OpenCode Console landing script; keyed by bare API id.
var openCodeShapes = map[string]requestShape{
	"grok-4.7":                   {input: 390, cached: 32500, output: 120},
	"glm-5.3-flash":              {input: 1000, cached: 55000, output: 200},
	"glm-5.3":                    {input: 700, cached: 52000, output: 150},
	"glm-5.4":                    {input: 700, cached: 52000, output: 150},
	"glm-5.2":                    {input: 700, cached: 52000, output: 150},
	"gpt-6-luna":                 {input: 1000, cached: 50000, output: 220},
	"gpt-5.6-luna":               {input: 1000, cached: 50000, output: 220},
	"claude-haiku-5-5":           {input: 1100, cached: 55000, output: 240},
	"kimi-k3.1-pro":              {input: 1050, cached: 76500, output: 300},
	"kimi-k3.2-flash":            {input: 1050, cached: 76500, output: 300},
	"kimi-k3":                    {input: 1050, cached: 76500, output: 300},
	"muse-ember-1.1":             {input: 620, cached: 71400, output: 300},
	"muse-spark-1.3-contributor": {input: 620, cached: 71400, output: 300},
	"muse-spark-1.2-contributor": {input: 620, cached: 71400, output: 300},
	"longcat-2.5":                {input: 920, cached: 88900, output: 200},
	"step-5":                     {input: 1000, cached: 55000, output: 200},
	"step-5-preview":             {input: 1000, cached: 55000, output: 200},
	"deepseek-v4.1-flash":        {input: 410, cached: 71300, output: 310},
	"deepseek-v4-pro":            {input: 750, cached: 82000, output: 290},
	"minimax-m3.1-flash":         {input: 500, cached: 49400, output: 360},
	"minimax-m3":                 {input: 510, cached: 56000, output: 190},
	"minimax-m4":                 {input: 510, cached: 56000, output: 190},
	"mimo-v2.6-flash":            {input: 830, cached: 71500, output: 295},
	"mimo-v2.6-pro":              {input: 790, cached: 86000, output: 305},
	"qwen4-max":                  {input: 420, cached: 66000, output: 200},
	"qwen3.8-max":                {input: 420, cached: 66000, output: 200},
	"qwen3.8-flash":              {input: 600, cached: 58000, output: 200},
	"qwen3.7-plus":               {input: 500, cached: 57000, output: 190},
	"hy4":                        {input: 830, cached: 71500, output: 295},
	"hy4-flash":                  {input: 410, cached: 71300, output: 310},
}

type openCodePlanUsage struct {
	fiveHours  float64
	paidPeriod float64
}

var openCodePlanUsages = map[string]openCodePlanUsage{
	"oc-go": {fiveHours: 12, paidPeriod: 60},
}

func openCodePlanOI(planID string) float64 {
	u, ok := openCodePlanUsages[planID]
	if !ok || !(u.paidPeriod > 0) {
		return 0
	}
	return u.fiveHours / u.paidPeriod
}

func roundSig(n float64) float64 {
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return n
	}
	t := math.Pow(10, math.Max(0, math.Floor(math.Log10(n))-2))
	return math.Round(n/t) * t
}

func planEstimate(apiID string, rates OpenCodeBaseRates, planID string, monthlyUsage, goUsage float64, goRequests *float64) (per5h, perWeek, perMonth *float64) {
	var requests float64
	if goRequests != nil && goUsage > 0 {
		if planID == "oc-go" {
			requests = *goRequests
		} else {
			requests = roundSig(*goRequests * (monthlyUsage / goUsage) * openCodePlanOI(planID) / openCodePlanOI("oc-go"))
		}
	} else {
		shape, ok := openCodeShapes[apiID]
		if !ok {
			shape = defaultOpenCodeShape
		}
		cacheRead := rates.Input
		if rates.CacheRead != nil {
			cacheRead = *rates.CacheRead
		}
		cost := (shape.input*rates.Input + shape.cached*cacheRead + shape.output*rates.Output) / 1e6
		oi := openCodePlanOI(planID)
		if !(cost > 0) || math.IsNaN(cost) || math.IsInf(cost, 0) || !(oi > 0) || !(monthlyUsage > 0) {
			return nil, nil, nil
		}
		requests = roundSig(oi * monthlyUsage / cost)
	}
	if !(requests > 0) || math.IsNaN(requests) || math.IsInf(requests, 0) {
		return nil, nil, nil
	}
	week := round3(requests * 2.5)
	month := round3(requests * 5.0)
	return &requests, &week, &month
}
