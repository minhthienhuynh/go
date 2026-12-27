package vercel

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"plancomparison/crawl"
	"plancomparison/models"
)

type markdownTable struct {
	Header    []string
	Rows      [][]string
	Malformed bool
}

func trimRowLine(line string) string {
	return strings.TrimSpace(line)
}

func isTableRow(line string) bool {
	return strings.HasPrefix(trimRowLine(line), "|")
}

func splitRow(line string) []string {
	s := trimRowLine(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = strings.TrimSpace(part)
	}
	return out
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

func parseMarkdownTables(body string) []markdownTable {
	lines := strings.Split(body, "\n")
	var tables []markdownTable
	for i := 0; i+1 < len(lines); i++ {
		if !isTableRow(lines[i]) || !isSeparatorRow(lines[i+1]) {
			continue
		}
		table := markdownTable{Header: splitRow(lines[i])}
		j := i + 2
		for ; j < len(lines) && isTableRow(lines[j]); j++ {
			row := splitRow(lines[j])
			if len(row) == len(table.Header) {
				table.Rows = append(table.Rows, row)
			} else {
				table.Malformed = true
			}
		}
		tables = append(tables, table)
		i = j - 1
	}
	return tables
}

func headerIndex(header []string, name string) int {
	for i, h := range header {
		if strings.EqualFold(strings.TrimSpace(h), name) {
			return i
		}
	}
	return -1
}

func tokenPassColumn(header []string) int {
	for i, h := range header {
		lower := strings.ToLower(strings.TrimSpace(h))
		if strings.HasPrefix(lower, "token pass") && !strings.Contains(lower, "plus") {
			return i
		}
	}
	return -1
}

func parseUSD(raw string) (float64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "$", "")
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, " ", "")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid USD value %q", raw)
	}
	return v, nil
}

// parseTokenPassUSD reads the leading "$<amount>" token from a Token Pass
// cell, allowing a trailing rate note such as "off-peak ($100 at on-peak rates)".
func parseTokenPassUSD(raw string) (float64, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "$") {
		return 0, fmt.Errorf("invalid Token Pass USD value %q", raw)
	}
	token := strings.TrimPrefix(fields[0], "$")
	if token == "" {
		return 0, fmt.Errorf("invalid Token Pass USD value %q", raw)
	}
	return parseUSD(token)
}

func stripBackticks(s string) string {
	return strings.Trim(strings.TrimSpace(s), "`")
}

type featuredModel struct {
	Name string
	ID   string
}

func matchMultiplierRow(label string, featured []featuredModel) []string {
	matched := map[string]bool{}
	lower := strings.ToLower(label)
	if strings.Contains(lower, "including") && strings.Contains(label, "(") {
		base := models.MatchName(label)
		if base == "" {
			return nil
		}
		for _, f := range featured {
			name := models.MatchName(f.Name)
			if name == base || strings.HasPrefix(name, base+" ") {
				matched[f.ID] = true
			}
		}
	} else if strings.Contains(label, "/") {
		for _, part := range strings.Split(label, "/") {
			key := models.MatchName(part)
			for _, f := range featured {
				if models.MatchName(f.Name) == key {
					matched[f.ID] = true
				}
			}
		}
	} else {
		key := models.MatchName(label)
		for _, f := range featured {
			if models.MatchName(f.Name) == key {
				matched[f.ID] = true
			}
		}
	}
	out := make([]string, 0, len(matched))
	for id := range matched {
		out = append(out, id)
	}
	return out
}

// tokenPassCanonicalIDs are the 7 featured Token Pass models stated on the
// official landing page (https://vercel.com/get/token-pass#token-pass-plans,
// "Shared allowance for 7 featured models"). Doc-listed aliases/older snapshots
// such as deepseek-v4.1-flash and deepseek-v4.1-flash-1017 are excluded.
var tokenPassCanonicalIDs = []string{
	"glm-5.3",
	"deepseek-v4.1-flash-1214",
	"glm-5.4",
	"kimi-k3",
	"kimi-k3.1-pro",
	"glm-5.3-flash",
	"ergo-1.0",
}

// buildProviderData parses Vercel's Token Pass markdown tables into vc-pass
// models, list-price pricing rows, and per-model equivalent monthly credits for
// the 7 canonical landing-page models. It fails closed if any of the 7 is
// missing. Vercel publishes no request estimator, so native request estimates
// stay nil.
func buildProviderData(markdown string, fetchedAt time.Time, sourceURL string) (models.ProviderSyncData, error) {
	tables := parseMarkdownTables(markdown)

	var (
		multiplierTable *markdownTable
		featuredTable   *markdownTable
		priceTable      *markdownTable
	)
	for i := range tables {
		t := &tables[i]
		modelCol := headerIndex(t.Header, "Model")
		if modelCol < 0 {
			continue
		}
		if headerIndex(t.Header, "Model ID") >= 0 {
			featuredTable = t
			continue
		}
		if headerIndex(t.Header, "Input") >= 0 && headerIndex(t.Header, "Cached input") >= 0 && headerIndex(t.Header, "Output") >= 0 {
			priceTable = t
			continue
		}
		if tokenPassColumn(t.Header) >= 0 {
			multiplierTable = t
		}
	}
	if multiplierTable == nil || featuredTable == nil || priceTable == nil ||
		multiplierTable.Malformed || featuredTable.Malformed || priceTable.Malformed {
		return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
	}

	sourceURL = strings.TrimSpace(sourceURL)
	if sourceURL == "" {
		sourceURL = crawl.VercelTokenPassURL
	}
	if fetchedAt.IsZero() {
		fetchedAt = time.Now().UTC()
	}
	ts := fetchedAt.UTC()

	featuredNameCol := headerIndex(featuredTable.Header, "Model")
	featuredIDCol := headerIndex(featuredTable.Header, "Model ID")
	var featured []featuredModel
	for _, row := range featuredTable.Rows {
		if featuredNameCol >= len(row) || featuredIDCol >= len(row) {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		name := strings.TrimSpace(row[featuredNameCol])
		rawID := stripBackticks(row[featuredIDCol])
		bareID := models.BareLowerID(rawID)
		if name == "" || bareID == "" {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		featured = append(featured, featuredModel{Name: name, ID: bareID})
	}
	if len(featured) == 0 {
		return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
	}

	multModelCol := headerIndex(multiplierTable.Header, "Model")
	multPassCol := tokenPassColumn(multiplierTable.Header)
	creditsByID := map[string]float64{}
	for _, row := range multiplierTable.Rows {
		if multModelCol >= len(row) || multPassCol >= len(row) {
			continue
		}
		label := strings.TrimSpace(row[multModelCol])
		credits, err := parseTokenPassUSD(row[multPassCol])
		if err != nil || credits <= 0 {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		ids := matchMultiplierRow(label, featured)
		if len(ids) == 0 {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		for _, id := range ids {
			creditsByID[id] = credits
		}
	}

	priceNameCol := headerIndex(priceTable.Header, "Model")
	inputCol := headerIndex(priceTable.Header, "Input")
	cacheCol := headerIndex(priceTable.Header, "Cached input")
	outputCol := headerIndex(priceTable.Header, "Output")
	pricesByName := map[string][3]float64{}
	for _, row := range priceTable.Rows {
		if priceNameCol >= len(row) || inputCol >= len(row) || cacheCol >= len(row) || outputCol >= len(row) {
			continue
		}
		name := models.MatchName(row[priceNameCol])
		in, errIn := parseUSD(row[inputCol])
		cache, errCache := parseUSD(row[cacheCol])
		out, errOut := parseUSD(row[outputCol])
		if name == "" || errIn != nil || errCache != nil || errOut != nil || (in <= 0 && out <= 0) {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		pricesByName[name] = [3]float64{in, cache, out}
	}

	provider := models.DefaultVercelProvider()
	plan := models.DefaultVercelTokenPassPlan()

	byFeaturedID := make(map[string]featuredModel, len(featured))
	for _, f := range featured {
		credits, hasCredits := creditsByID[f.ID]
		if !hasCredits || credits <= 0 {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		if _, hasPrice := pricesByName[models.MatchName(f.Name)]; !hasPrice {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		byFeaturedID[f.ID] = f
	}

	outModels := make([]models.AIModel, 0, len(tokenPassCanonicalIDs))
	pricing := make([]models.ModelPricing, 0, len(tokenPassCanonicalIDs))
	estimates := make([]models.PlanModelEstimate, 0, len(tokenPassCanonicalIDs))

	for _, id := range tokenPassCanonicalIDs {
		f, ok := byFeaturedID[id]
		if !ok {
			return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
		}
		credits := creditsByID[f.ID]
		price := pricesByName[models.MatchName(f.Name)]

		outModels = append(outModels, models.AIModel{
			ID:           f.ID,
			Slug:         models.SlugFromCanonicalID(f.ID),
			Name:         f.Name,
			SupportsText: true,
		})
		pricing = append(pricing, models.ModelPricing{
			ProviderID: provider.ID,
			ModelID:    f.ID,
			Tier:       models.TierStandard,
			Input:      price[0],
			Output:     price[2],
			CacheRead:  price[1],
		})
		src := sourceURL
		tsCopy := ts
		estimates = append(estimates, models.PlanModelEstimate{
			PlanID:            plan.ID,
			ModelID:           f.ID,
			MonthlyCreditsUSD: credits,
			SourceURL:         &src,
			FetchedAt:         &tsCopy,
		})
	}

	if len(outModels) == 0 {
		return models.ProviderSyncData{}, fmt.Errorf("vercel: %w", crawl.ErrEmptyCrawlResult)
	}

	return models.ProviderSyncData{
		Provider:   provider,
		Plans:      []models.Plan{plan},
		Models:     outModels,
		Pricing:    pricing,
		PlanModels: estimates,
	}, nil
}
