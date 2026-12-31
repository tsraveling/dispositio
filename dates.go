package main

import "time"

// @region data:dates -- WEEK BOUNDARIES

// t reduced to its calendar date at UTC midnight. Times reach us from two
// sources: now(), which is local and carries a time of day, and dates parsed
// out of the file, which are already UTC midnight. Both sides of any date
// comparison go through here first.
func civilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// the Monday of t's week, anchored to UTC midnight.
func weekStart(t time.Time) time.Time {
	civil := civilDate(t)
	off := (int(civil.Weekday()) - int(time.Monday) + 7) % 7
	return civil.AddDate(0, 0, -off)
}

// whole days from a to b, negative when b precedes a. Rounds to the nearest
// day so the hour a DST shift adds or removes does not change the count.
func daysBetween(a, b time.Time) int {
	h := b.Sub(a).Hours()
	if h < 0 {
		return -int((-h + 12) / 24)
	}
	return int((h + 12) / 24)
}

// clock indirection so date-dependent logic is testable
var now = time.Now
