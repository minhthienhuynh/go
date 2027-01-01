package crawl_test

import (
	"reflect"
	"testing"

	"plancomparison/crawl"
	"plancomparison/models"
)

func TestParseScheduleWindows(t *testing.T) {
	want := []models.PricingWindow{
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
	}
	for _, text := range []string{
		"01–04 & 06–10 UTC, Mon–Fri",
		"01:00-04:00 & 06:00-10:00 UTC, Mon-Fri",
	} {
		if got := crawl.ParseScheduleWindows(text); !reflect.DeepEqual(got, want) {
			t.Fatalf("ParseScheduleWindows(%q) = %+v, want %+v", text, got, want)
		}
	}
	if got := crawl.ParseScheduleWindows("whenever"); got != nil {
		t.Fatalf("malformed schedule = %+v, want nil", got)
	}
}

func TestFormatWindowsUTC(t *testing.T) {
	windows := []models.PricingWindow{
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 60, EndMinuteUTC: 240},
		{Days: []int{1, 2, 3, 4, 5}, StartMinuteUTC: 360, EndMinuteUTC: 600},
	}
	if got, want := crawl.FormatWindowsUTC(windows), "Mon–Fri 01:00–04:00 & 06:00–10:00 UTC"; got != want {
		t.Fatalf("FormatWindowsUTC = %q, want %q", got, want)
	}

	daily := []models.PricingWindow{
		{Days: []int{1, 2, 3, 4, 5, 6, 7}, StartMinuteUTC: 0, EndMinuteUTC: 840},
	}
	if got, want := crawl.FormatWindowsUTC(daily), "Daily 00:00–14:00 UTC"; got != want {
		t.Fatalf("FormatWindowsUTC(daily) = %q, want %q", got, want)
	}
}
