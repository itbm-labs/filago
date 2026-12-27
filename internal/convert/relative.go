package convert

import "time"

// timeUnits are the units of RelativeTime from the longest to the shortest.
var timeUnits = []struct {
	length                         time.Duration
	pastOne, past, soonOne, future string
}{
	{365 * 24 * time.Hour, "1 year ago", ":count years ago", "in 1 year", "in :count years"},
	{30 * 24 * time.Hour, "1 month ago", ":count months ago", "in 1 month", "in :count months"},
	{7 * 24 * time.Hour, "1 week ago", ":count weeks ago", "in 1 week", "in :count weeks"},
	{24 * time.Hour, "1 day ago", ":count days ago", "in 1 day", "in :count days"},
	{time.Hour, "1 hour ago", ":count hours ago", "in 1 hour", "in :count hours"},
	{time.Minute, "1 minute ago", ":count minutes ago", "in 1 minute", "in :count minutes"},
	{time.Second, "1 second ago", ":count seconds ago", "in 1 second", "in :count seconds"},
}

// RelativeTime describes t relative to now, for example "5 minutes ago". It returns the text
// with a placeholder for the number, so that the caller can translate it.
func RelativeTime(t, now time.Time) (text string, params map[string]any) {
	diff := now.Sub(t)
	if diff.Abs() < 5*time.Second {
		return "just now", nil
	}
	for _, unit := range timeUnits {
		count := int(diff.Abs() / unit.length)
		if count == 0 {
			continue
		}
		one, many := unit.pastOne, unit.past
		if diff < 0 {
			one, many = unit.soonOne, unit.future
		}
		if count == 1 {
			return one, nil
		}
		return many, map[string]any{"count": count}
	}
	return "just now", nil
}
