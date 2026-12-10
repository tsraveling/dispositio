package main

import "testing"

func TestWeekStart(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"monday is its own week start", "Jun 1 2026", "Jun 1 2026"},
		{"midweek snaps back", "Jun 4 2026", "Jun 1 2026"},
		{"sunday belongs to the week it ends", "Jun 7 2026", "Jun 1 2026"},
		{"next monday starts a new week", "Jun 8 2026", "Jun 8 2026"},
		{"across a month boundary", "Jul 1 2026", "Jun 29 2026"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := weekStart(mustDate(t, tt.in))
			if !got.Equal(mustDate(t, tt.want)) {
				t.Errorf("weekStart(%s) = %s, want %s", tt.in, got.Format(dateFormat), tt.want)
			}
		})
	}
}

// yolo

func TestDaysBetween(t *testing.T) {
	tests := []struct {
		from, to string
		want     int
	}{
		{"Jun 1 2026", "Jun 1 2026", 0},
		{"Jun 1 2026", "Jun 8 2026", 7},
		{"Jun 1 2026", "Jul 1 2026", 30},
		{"Jun 8 2026", "Jun 1 2026", -7},
		{"Mar 1 2026", "Mar 29 2026", 28}, // spans a DST shift
	}
	for _, tt := range tests {
		got := daysBetween(mustDate(t, tt.from), mustDate(t, tt.to))
		if got != tt.want {
			t.Errorf("daysBetween(%s, %s) = %d, want %d", tt.from, tt.to, got, tt.want)
		}
	}
}
