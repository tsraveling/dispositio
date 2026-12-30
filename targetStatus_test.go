package main

import (
	"testing"
	"time"
)

// @region test:target:status -- STATUS CELL BY MODE

// Jun 1 2026 is a Monday, so it is its own week start and the planner's axis
// hangs off it cleanly.
var projStart = date(2026, time.June, 1)

func targetProject(mode timelineMode, items ...milestone) *project {
	return &project{startDate: projStart, timeline: mode, items: items}
}

func TestTargetStatusNoTarget(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()
	p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})

	if got, ok := p.targetStatus(0); ok || got != "" {
		t.Errorf("got (%q, %v), want (\"\", false)", got, ok)
	}
	if _, ok := p.targetStatus(-1); ok {
		t.Error("negative index returned ok")
	}
	if _, ok := p.targetStatus(99); ok {
		t.Error("out-of-range index returned ok")
	}
}

func TestTargetStatusFinished(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	tests := []struct {
		name     string
		mode     timelineMode
		finished time.Time
		target   time.Time
		want     string
	}{
		{
			"finished early", timelineWeeks,
			date(2026, time.June, 10), date(2026, time.June, 30),
			targetAheadStyle.Render(checkmark + " 20d early"),
		},
		{
			"finished late", timelineWeeks,
			date(2026, time.June, 30), date(2026, time.June, 20),
			targetBehindStyle.Render(checkmark + " 10d late"),
		},
		{
			"finished on the target", timelineWeeks,
			date(2026, time.June, 20), date(2026, time.June, 20),
			targetAheadStyle.Render(checkmark + " On time"),
		},
		{
			"no-timeline mode uses the same shape", timelineNone,
			date(2026, time.June, 10), date(2026, time.June, 30),
			targetAheadStyle.Render(checkmark + " 20d early"),
		},
		{
			"velocity mode uses the same shape", timelineVelocity,
			date(2026, time.June, 30), date(2026, time.June, 20),
			targetBehindStyle.Render(checkmark + " 10d late"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := targetProject(tt.mode, milestone{
				title: "A", duration: 2, finished: tt.finished, target: tt.target,
			})
			got, ok := p.targetStatus(0)
			if !ok {
				t.Fatal("ok = false, want true")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", plain(got), plain(tt.want))
			}
		})
	}
}

func TestTargetStatusWeeksMode(t *testing.T) {
	// Milestone A starts Jun 1 and runs 2 weeks, so it is drawn through Jun 14
	// while it stays on schedule.
	tests := []struct {
		name   string
		now    time.Time
		item   milestone
		target time.Time
		want   string
	}{
		{
			"target in the projected last week is on track",
			date(2026, time.June, 8),
			milestone{title: "A", duration: 2},
			date(2026, time.June, 10),
			textStyle.Render("On track"),
		},
		{
			"target a week before the projection is behind",
			date(2026, time.June, 8),
			milestone{title: "A", duration: 2},
			date(2026, time.June, 3),
			targetBehindStyle.Render("1w behind"),
		},
		{
			"target three weeks past the projection is ahead",
			date(2026, time.June, 8),
			milestone{title: "A", duration: 2},
			date(2026, time.July, 1),
			targetAheadStyle.Render("3w ahead"),
		},
		{
			// The planned end, Jun 14, shares the target's week and would read
			// On track. Five weeks elapsed pushes the projection to Jul 5, three
			// weeks past it.
			"an overrunning milestone stretches past its estimate and reads behind",
			date(2026, time.July, 6),
			milestone{title: "A", duration: 2},
			date(2026, time.June, 10),
			targetBehindStyle.Render("3w behind"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, tt.now)()
			it := tt.item
			it.target = tt.target
			p := targetProject(timelineWeeks, it)
			got, ok := p.targetStatus(0)
			if !ok {
				t.Fatal("ok = false, want true")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", plain(got), plain(tt.want))
			}
		})
	}
}

func TestTargetStatusNoTimeline(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	tests := []struct {
		name   string
		target time.Time
		want   string
	}{
		{"future", date(2026, time.July, 5), textStyle.Render("20d")},
		{"today", date(2026, time.June, 15), textStyle.Render("Today")},
		{"past", date(2026, time.June, 5), targetBehindStyle.Render("10d late")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := targetProject(timelineNone, milestone{title: "A", duration: 2, target: tt.target})
			got, ok := p.targetStatus(0)
			if !ok {
				t.Fatal("ok = false, want true")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", plain(got), plain(tt.want))
			}
		})
	}
}

func TestPointDistance(t *testing.T) {
	fin := date(2026, time.June, 5)
	p := targetProject(timelineVelocity,
		milestone{title: "done", duration: 8, finished: fin},
		milestone{title: "current", duration: 3},
		milestone{title: "next", duration: 5},
		milestone{title: "target", duration: 2},
	)
	tests := []struct {
		idx  int
		want int
	}{
		{0, 0},  // finished milestones contribute nothing
		{1, 3},  // the current milestone alone
		{2, 8},  // 3 + 5
		{3, 10}, // 3 + 5 + 2, the worked example from the spec
	}
	for _, tt := range tests {
		if got := p.pointDistance(tt.idx); got != tt.want {
			t.Errorf("pointDistance(%d) = %d, want %d", tt.idx, got, tt.want)
		}
	}
	if got := p.pointDistance(99); got != 0 {
		t.Errorf("pointDistance(99) = %d, want 0", got)
	}
}

func TestTargetStatusVelocityPair(t *testing.T) {
	// Project start Jun 1, today Jun 15: three weeks counted, so one finished
	// 3-point milestone gives a project velocity of 1.0 points per week.
	defer stubNow(t, date(2026, time.June, 15))()

	build := func(targetIdx int, target time.Time, sizes ...int) *project {
		items := []milestone{{title: "done", duration: 3, finished: date(2026, time.June, 5)}}
		for i, s := range sizes {
			it := milestone{title: "m", duration: s}
			if i == targetIdx {
				it.target = target
			}
			items = append(items, it)
		}
		return targetProject(timelineVelocity, items...)
	}

	t.Run("required beats current, so current is red", func(t *testing.T) {
		// 4 weeks out, point distance 3 + 5 + 2 = 10, so req 2.5 against cur 1.0.
		p := build(2, date(2026, time.July, 13), 3, 5, 2)
		got, ok := p.targetStatus(3)
		if !ok {
			t.Fatal("ok = false")
		}
		want := textStyle.Render("req 2.5Δp | ") + targetBehindStyle.Render("cur 1.0Δp")
		if got != want {
			t.Errorf("got %q, want %q", plain(got), plain(want))
		}
	})

	t.Run("current beats required, so current is green", func(t *testing.T) {
		// 14 weeks out, distance 1, so req 0.1 against cur 1.0.
		p := build(0, date(2026, time.September, 21), 1)
		got, _ := p.targetStatus(1)
		want := textStyle.Render("req 0.1Δp | ") + targetAheadStyle.Render("cur 1.0Δp")
		if got != want {
			t.Errorf("got %q, want %q", plain(got), plain(want))
		}
	})

	t.Run("current matches required, so current is white", func(t *testing.T) {
		// 7 weeks out, distance 7, so req 1.0 against cur 1.0.
		p := build(0, date(2026, time.August, 3), 7)
		got, _ := p.targetStatus(1)
		want := textStyle.Render("req 1.0Δp | ") + textStyle.Render("cur 1.0Δp")
		if got != want {
			t.Errorf("got %q, want %q", plain(got), plain(want))
		}
	})

	t.Run("unknown current velocity renders a dim question mark", func(t *testing.T) {
		p := targetProject(timelineVelocity,
			milestone{title: "A", duration: 2, target: date(2026, time.July, 13)},
		)
		got, ok := p.targetStatus(0)
		if !ok {
			t.Fatal("ok = false")
		}
		want := textStyle.Render("req 0.5Δp | ") + dimStyle.Render("cur ?Δp")
		if got != want {
			t.Errorf("got %q, want %q", plain(got), plain(want))
		}
	})
}

func TestTargetStatusVelocityFallsBackOnAPastTarget(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	tests := []struct {
		name   string
		target time.Time
		want   string
	}{
		{"target passed", date(2026, time.June, 5), targetBehindStyle.Render("10d late")},
		{"target falls due today", date(2026, time.June, 15), targetBehindStyle.Render("Today")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := targetProject(timelineVelocity,
				milestone{title: "done", duration: 3, finished: date(2026, time.June, 5)},
				milestone{title: "A", duration: 2, target: tt.target},
			)
			got, ok := p.targetStatus(1)
			if !ok {
				t.Fatal("ok = false")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", plain(got), plain(tt.want))
			}
		})
	}
}

func TestDefaultTarget(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	t.Run("an existing target wins in every mode", func(t *testing.T) {
		want := date(2026, time.July, 4)
		for _, mode := range []timelineMode{timelineWeeks, timelineNone, timelineVelocity} {
			p := targetProject(mode, milestone{title: "A", duration: 2, target: want})
			if got := p.defaultTarget(0); !got.Equal(want) {
				t.Errorf("mode %v: got %v, want %v", mode, got, want)
			}
		}
	})

	t.Run("weeks mode opens on the projected last day", func(t *testing.T) {
		p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
		want := date(2026, time.June, 14) // Jun 1 + 14 days - 1
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("weeks mode follows an overrun out", func(t *testing.T) {
		defer stubNow(t, date(2026, time.July, 6))()
		p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
		// Five weeks elapsed beats the two-week estimate.
		want := date(2026, time.July, 5)
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("no-timeline mode falls back to a week out", func(t *testing.T) {
		p := targetProject(timelineNone, milestone{title: "A", duration: 2})
		want := date(2026, time.June, 22)
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("velocity mode without a pace falls back to a week out", func(t *testing.T) {
		p := targetProject(timelineVelocity, milestone{title: "A", duration: 2})
		want := date(2026, time.June, 22)
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("velocity mode with a pace opens on the span's last day", func(t *testing.T) {
		p := targetProject(timelineVelocity,
			milestone{title: "done", duration: 3, finished: date(2026, time.June, 5)},
			milestone{title: "A", duration: 2},
		)
		got := p.defaultTarget(1)
		if got.Before(now()) {
			t.Errorf("got %v, which is before today", got)
		}
		if end, ok := p.projectedEnd(1); !ok || !got.Equal(end) {
			t.Errorf("got %v, want the projected end %v (ok %v)", got, end, ok)
		}
	})

	t.Run("an out-of-range index falls back to a week out", func(t *testing.T) {
		p := targetProject(timelineWeeks)
		want := date(2026, time.June, 22)
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}
