package models

// DefaultProvider returns the canonical OpenCode Go provider row.
func DefaultProvider() Provider {
	return Provider{
		ID:   "opencode",
		Name: "OpenCode Go",
	}
}

// DefaultCommandCodeProvider returns the canonical Command Code provider row.
func DefaultCommandCodeProvider() Provider {
	return Provider{
		ID:   "command-code",
		Name: "Command Code",
	}
}

// DefaultOpenKodoProvider returns the canonical OpenKodo provider row.
func DefaultOpenKodoProvider() Provider {
	return Provider{
		ID:   "openkodo",
		Name: "OpenKodo",
	}
}

// DefaultTokenHarborProvider returns the canonical Token Harbor provider row.
func DefaultTokenHarborProvider() Provider {
	return Provider{
		ID:   "tokenharbor",
		Name: "Token Harbor",
	}
}

// DefaultVercelProvider returns the canonical Vercel provider row.
func DefaultVercelProvider() Provider {
	return Provider{
		ID:   "vercel",
		Name: "Vercel",
	}
}

// DefaultOpenDesignProvider returns the canonical OpenDesign provider row.
func DefaultOpenDesignProvider() Provider {
	return Provider{
		ID:   "opendesign",
		Name: "OpenDesign",
	}
}

// DefaultProviders returns all default providers tracked by the package.
func DefaultProviders() []Provider {
	return []Provider{
		DefaultProvider(),
		DefaultCommandCodeProvider(),
		DefaultOpenKodoProvider(),
		DefaultTokenHarborProvider(),
		DefaultVercelProvider(),
		DefaultOpenDesignProvider(),
	}
}

// DefaultPlan returns the canonical OpenCode Go subscription plan row.
func DefaultPlan() Plan {
	return newOpenCodePlan("oc-go", "OpenCode Go", 10, 60)
}

// DefaultGoPlusPlan returns the canonical OpenCode Go Plus subscription plan row.
func DefaultGoPlusPlan() Plan {
	return newOpenCodePlan("oc-go-plus", "OpenCode Go Plus", 40, 240)
}

// DefaultCommandCodeGoPlan returns the canonical Command Code Go Plan row.
func DefaultCommandCodeGoPlan() Plan {
	limit5h := 3.0
	limitWeekly := 6.0
	p5h := 30.0
	pWeekly := 60.0
	pMonthly := 100.0

	return Plan{
		ID:                  "cmd-go",
		ProviderID:          "command-code",
		Name:                "Go Plan",
		MonthlyPriceUSD:     1,
		MonthlyCreditUSD:    10,
		HasAPIAccess:        false,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     10,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultCommandCodeGoatPlan returns the canonical Command Code GOAT plan row.
func DefaultCommandCodeGoatPlan() Plan {
	limit5h := 20.0
	limitWeekly := 50.0
	p5h := 20.0
	pWeekly := 50.0
	pMonthly := 100.0

	return Plan{
		ID:                  "cmd-goat",
		ProviderID:          "command-code",
		Name:                "GOAT",
		MonthlyPriceUSD:     10,
		MonthlyCreditUSD:    100,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     100,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultOpenKodoLitePlan returns the canonical OpenKodo Lite subscription plan row.
func DefaultOpenKodoLitePlan() Plan {
	limit5h := 10.0
	limitWeekly := 20.0
	p5h := 25.0
	pWeekly := 50.0
	pMonthly := 100.0

	return Plan{
		ID:                  "ok-lite",
		ProviderID:          "openkodo",
		Name:                "Lite",
		MonthlyPriceUSD:     4.99,
		MonthlyCreditUSD:    40,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     40,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultOpenKodoGoPlan returns the canonical OpenKodo Go subscription plan row.
func DefaultOpenKodoGoPlan() Plan {
	limit5h := 18.0
	limitWeekly := 36.0
	p5h := 15.0
	pWeekly := 30.0
	pMonthly := 100.0

	return Plan{
		ID:                  "ok-go",
		ProviderID:          "openkodo",
		Name:                "Go",
		MonthlyPriceUSD:     9.9,
		MonthlyCreditUSD:    120,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     120,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultTokenHarborAgentPlan returns the canonical Token Harbor Agent Pass plan row.
func DefaultTokenHarborAgentPlan() Plan {
	limitWeekly := 2.5
	pWeekly := 25.0
	pMonthly := 100.0

	return Plan{
		ID:                  "th-agent",
		ProviderID:          "tokenharbor",
		Name:                "Agent Pass",
		MonthlyPriceUSD:     1.99,
		MonthlyCreditUSD:    10,
		HasAPIAccess:        true,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     10,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultVercelTokenPassPlan returns the canonical Vercel Token Pass plan row.
func DefaultVercelTokenPassPlan() Plan {
	p5h := 20.0
	pMonthly := 100.0

	return Plan{
		ID:                  "vc-pass",
		ProviderID:          "vercel",
		Name:                "Vercel Token Pass",
		MonthlyPriceUSD:     5,
		MonthlyCreditUSD:    100,
		HasAPIAccess:        true,
		LimitMonthlyUSD:     100,
		Limit5hPercent:      &p5h,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultOpenDesignGoPlan returns the canonical OpenDesign Go plan row.
func DefaultOpenDesignGoPlan() Plan {
	limit5h := 18.0
	limitWeekly := 55.0
	p5h := 8.18
	pWeekly := 25.0
	pMonthly := 100.0

	return Plan{
		ID:                  "od-go",
		ProviderID:          "opendesign",
		Name:                "OpenDesign Go",
		MonthlyPriceUSD:     10,
		MonthlyCreditUSD:    220,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     220,
		Limit5hPercent:      &p5h,
		LimitWeeklyPercent:  &pWeekly,
		LimitMonthlyPercent: &pMonthly,
	}
}

// DefaultPlans returns all subscription plans tracked by the package.
func DefaultPlans() []Plan {
	return []Plan{
		DefaultPlan(),
		DefaultGoPlusPlan(),
		DefaultCommandCodeGoPlan(),
		DefaultCommandCodeGoatPlan(),
		DefaultOpenKodoLitePlan(),
		DefaultOpenKodoGoPlan(),
		DefaultTokenHarborAgentPlan(),
		DefaultVercelTokenPassPlan(),
		DefaultOpenDesignGoPlan(),
	}
}

func newOpenCodePlan(id, name string, monthlyPriceUSD, monthlyCreditUSD float64) Plan {
	limit5h := monthlyCreditUSD * 0.20
	limitWeekly := monthlyCreditUSD * 0.50
	pct5h := 20.0
	pctWeekly := 50.0
	pctMonthly := 100.0
	return Plan{
		ID:                  id,
		ProviderID:          "opencode",
		Name:                name,
		MonthlyPriceUSD:     monthlyPriceUSD,
		MonthlyCreditUSD:    monthlyCreditUSD,
		HasAPIAccess:        true,
		Limit5hUSD:          &limit5h,
		LimitWeeklyUSD:      &limitWeekly,
		LimitMonthlyUSD:     monthlyCreditUSD,
		Limit5hPercent:      &pct5h,
		LimitWeeklyPercent:  &pctWeekly,
		LimitMonthlyPercent: &pctMonthly,
	}
}
