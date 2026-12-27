package crawl

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"plancomparison/models"
)

var scheduleDayIndex = map[string]int{
	"mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6, "sun": 7,
}

var scheduleDayLabels = [...]string{"", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// ParseScheduleWindows parses Command Code's published form, for example
// "01–04 & 06–10 UTC, Mon–Fri". It returns nil when no hour range is found.
func ParseScheduleWindows(text string) []models.PricingWindow {
	timePart, dayPart, hasComma := strings.Cut(text, ",")
	timePart = strings.TrimSpace(timePart)
	timePart = strings.ReplaceAll(timePart, "UTC", "")
	timePart = strings.ReplaceAll(timePart, "utc", "")

	days := parseScheduleDays(dayPart)
	if !hasComma || len(days) == 0 {
		days = []int{1, 2, 3, 4, 5, 6, 7}
	}

	var windows []models.PricingWindow
	for _, rawRange := range strings.Split(timePart, "&") {
		start, end, ok := parseScheduleRange(rawRange)
		if !ok {
			continue
		}
		windows = append(windows, models.PricingWindow{
			Days:           append([]int(nil), days...),
			StartMinuteUTC: start,
			EndMinuteUTC:   end,
		})
	}
	return windows
}

// FormatWindowsUTC renders windows as "Mon–Fri 01:00–04:00 & 06:00–10:00 UTC".
func FormatWindowsUTC(windows []models.PricingWindow) string {
	type group struct {
		days   []int
		ranges []string
	}
	var groups []*group
	index := map[string]*group{}

	for _, window := range windows {
		days := uniqueSortedDays(window.Days)
		key := daySetKey(days)
		g := index[key]
		if g == nil {
			g = &group{days: days}
			index[key] = g
			groups = append(groups, g)
		}
		g.ranges = append(g.ranges, fmt.Sprintf(
			"%02d:%02d–%02d:%02d",
			window.StartMinuteUTC/60, window.StartMinuteUTC%60,
			window.EndMinuteUTC/60, window.EndMinuteUTC%60,
		))
	}

	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, formatScheduleDays(g.days)+" "+strings.Join(g.ranges, " & "))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " & ") + " UTC"
}

func parseScheduleDays(text string) []int {
	text = strings.TrimSpace(strings.ToLower(strings.ReplaceAll(text, "–", "-")))
	if text == "" {
		return nil
	}
	var days []int
	for _, rawPart := range strings.Split(text, ",") {
		part := strings.TrimSpace(rawPart)
		if start, end, ok := strings.Cut(part, "-"); ok {
			first, firstOK := scheduleDayIndex[strings.TrimSpace(start)]
			last, lastOK := scheduleDayIndex[strings.TrimSpace(end)]
			if !firstOK || !lastOK {
				return nil
			}
			for day := first; ; day++ {
				days = append(days, day)
				if day == last {
					break
				}
				if day == 7 {
					day = 0
				}
			}
			continue
		}
		day, ok := scheduleDayIndex[part]
		if !ok {
			return nil
		}
		days = append(days, day)
	}
	return uniqueSortedDays(days)
}

func parseScheduleRange(text string) (int, int, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(text), "–", "-"), "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, ok := parseScheduleMinute(parts[0])
	if !ok {
		return 0, 0, false
	}
	end, ok := parseScheduleMinute(parts[1])
	if !ok || end <= start {
		return 0, 0, false
	}
	return start, end, true
}

func parseScheduleMinute(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	parts := strings.Split(text, ":")
	if len(parts) > 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 24 {
		return 0, false
	}
	minute := 0
	if len(parts) == 2 {
		minute, err = strconv.Atoi(parts[1])
		if err != nil || minute < 0 || minute > 59 {
			return 0, false
		}
	}
	total := hour*60 + minute
	if total > 1440 {
		return 0, false
	}
	return total, true
}

func uniqueSortedDays(days []int) []int {
	seen := [8]bool{}
	var out []int
	for _, day := range days {
		if day < 1 || day > 7 || seen[day] {
			continue
		}
		seen[day] = true
		out = append(out, day)
	}
	sort.Ints(out)
	return out
}

func daySetKey(days []int) string {
	parts := make([]string, len(days))
	for i, day := range days {
		parts[i] = strconv.Itoa(day)
	}
	return strings.Join(parts, ",")
}

func formatScheduleDays(days []int) string {
	if len(days) == 7 {
		return "Daily"
	}
	if len(days) == 0 {
		return "Daily"
	}
	var parts []string
	for i := 0; i < len(days); {
		start := days[i]
		end := start
		j := i + 1
		for j < len(days) && days[j] == end+1 {
			end = days[j]
			j++
		}
		if end-start >= 2 {
			parts = append(parts, scheduleDayLabels[start]+"–"+scheduleDayLabels[end])
		} else {
			for k := i; k < j; k++ {
				parts = append(parts, scheduleDayLabels[days[k]])
			}
		}
		i = j
	}
	return strings.Join(parts, ", ")
}
