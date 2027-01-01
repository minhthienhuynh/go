package routerplus

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

const routerPlusRawModelID = "deepseek/deepseek-v4.1-flash-1214"

var routerPlusRatesRe = regexp.MustCompile(
	`(?is)Each request takes its list price from the allowance:\s*\$([0-9]+(?:\.[0-9]+)?)\s+input,\s*\$([0-9]+(?:\.[0-9]+)?)\s+cached input\s+and\s+\$([0-9]+(?:\.[0-9]+)?)\s+output\s+per\s+1M tokens`,
)

func containsExactModelID(text, id string) bool {
	pattern := `(?:^|[^A-Za-z0-9._/-])` + regexp.QuoteMeta(id) + `(?:$|[^A-Za-z0-9._/-])`
	return regexp.MustCompile(pattern).MatchString(text)
}

func extractPassSection(markdown string) (string, error) {
	lines := strings.Split(markdown, "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "## RouterPlus Pass" {
			start = i
			break
		}
	}
	if start < 0 {
		return "", fmt.Errorf("routerplus: %w", crawl.ErrEmptyCrawlResult)
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "## ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n"), nil
}

func splitRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = strings.TrimSpace(part)
	}
	return out
}

func isTableRow(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "|")
}

func isSeparatorRow(line string) bool {
	if !isTableRow(line) {
		return false
	}
	cells := splitRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		c := strings.TrimSpace(cell)
		if c == "" {
			return false
		}
		core := strings.TrimPrefix(strings.TrimSuffix(c, ":"), ":")
		if core == "" {
			return false
		}
		for _, r := range core {
			if r != '-' {
				return false
			}
		}
	}
	return true
}

func parsePassValues(section string) (price, usage float64, err error) {
	lines := strings.Split(section, "\n")
	var passCol = -1
	var priceFound, usageFound bool
	for i := 0; i+1 < len(lines); i++ {
		if !isTableRow(lines[i]) || !isSeparatorRow(lines[i+1]) {
			continue
		}
		header := splitRow(lines[i])
		for col, cell := range header {
			if strings.EqualFold(strings.TrimSpace(cell), "RouterPlus Pass") {
				passCol = col
				break
			}
		}
		if passCol < 0 {
			continue
		}
		j := i + 2
		for ; j < len(lines) && isTableRow(lines[j]); j++ {
			row := splitRow(lines[j])
			if passCol >= len(row) {
				continue
			}
			label := strings.ToLower(strings.TrimSpace(row[0]))
			switch label {
			case "price a month":
				v, parseErr := parseLeadingUSD(row[passCol])
				if parseErr != nil {
					return 0, 0, fmt.Errorf("routerplus: %w", crawl.ErrEmptyCrawlResult)
				}
				price, priceFound = v, true
			case "usage a month":
				v, parseErr := parseLeadingUSD(row[passCol])
				if parseErr != nil {
					return 0, 0, fmt.Errorf("routerplus: %w", crawl.ErrEmptyCrawlResult)
				}
				usage, usageFound = v, true
			}
		}
		i = j - 1
		break
	}
	if !priceFound || !usageFound || price <= 0 || usage <= 0 {
		return 0, 0, fmt.Errorf("routerplus: %w", crawl.ErrEmptyCrawlResult)
	}
	return price, usage, nil
}

func parseLeadingUSD(raw string) (float64, error) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "$") {
		return 0, fmt.Errorf("invalid USD value %q", raw)
	}
	token := strings.TrimPrefix(fields[0], "$")
	token = strings.ReplaceAll(token, ",", "")
	if token == "" {
		return 0, fmt.Errorf("invalid USD value %q", raw)
	}
	v, err := strconv.ParseFloat(token, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, fmt.Errorf("invalid USD value %q", raw)
	}
	return v, nil
}

func buildProviderData(markdown string, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	fail := func() (models.ProviderSyncData, error) {
		return models.ProviderSyncData{}, fmt.Errorf("routerplus: %w", crawl.ErrEmptyCrawlResult)
	}
	section, err := extractPassSection(markdown)
	if err != nil {
		return fail()
	}
	if !containsExactModelID(section, routerPlusRawModelID) {
		return fail()
	}
	price, usage, err := parsePassValues(section)
	if err != nil {
		return fail()
	}
	match := routerPlusRatesRe.FindStringSubmatch(section)
	if len(match) != 4 {
		return fail()
	}
	input, errIn := strconv.ParseFloat(match[1], 64)
	cache, errCache := strconv.ParseFloat(match[2], 64)
	output, errOut := strconv.ParseFloat(match[3], 64)
	if errIn != nil || errCache != nil || errOut != nil ||
		input <= 0 || cache <= 0 || output <= 0 ||
		math.IsNaN(input) || math.IsNaN(cache) || math.IsNaN(output) {
		return fail()
	}

	provider := models.DefaultRouterPlusProvider()
	plan := models.DefaultRouterPlusPassPlan()
	plan.MonthlyPriceUSD = price
	plan.MonthlyCreditUSD = usage
	plan.LimitMonthlyUSD = usage

	if strings.TrimSpace(sourceURL) == "" {
		sourceURL = crawl.RouterPlusPricingURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()
	src := sourceURL
	canonicalID := models.BareLowerID(routerPlusRawModelID)

	return models.ProviderSyncData{
		Provider: provider,
		Plans:    []models.Plan{plan},
		Models: []models.AIModel{{
			ID:           canonicalID,
			Slug:         models.SlugFromCanonicalID(canonicalID),
			Name:         "DeepSeek V4.1 Flash 1214",
			SupportsText: true,
		}},
		Pricing: []models.ModelPricing{{
			ProviderID: provider.ID,
			ModelID:    canonicalID,
			Tier:       models.TierStandard,
			Input:      input,
			Output:     output,
			CacheRead:  cache,
		}},
		PlanModels: []models.PlanModelEstimate{{
			PlanID:            plan.ID,
			ModelID:           canonicalID,
			MonthlyCreditsUSD: usage,
			SourceURL:         &src,
			FetchedAt:         &ts,
		}},
	}, nil
}
