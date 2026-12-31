package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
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
			// On track. Jul 6 is the Monday of the milestone's sixth week, so
			// the projection runs to Jul 12, four weeks past the target's.
			"an overrunning milestone stretches past its estimate and reads behind",
			date(2026, time.July, 6),
			milestone{title: "A", duration: 2},
			date(2026, time.June, 10),
			targetBehindStyle.Render("4w behind"),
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

	t.Run("weeks mode opens on the planned last day", func(t *testing.T) {
		// Jun 8 is the second week of a two-week milestone, so it is still on
		// schedule and the plan is what the projection follows.
		defer stubNow(t, date(2026, time.June, 8))()
		p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
		want := date(2026, time.June, 14) // Jun 1 + 14 days - 1
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("weeks mode follows an overrun out", func(t *testing.T) {
		defer stubNow(t, date(2026, time.July, 6))()
		p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
		// Jul 6 opens the milestone's sixth week, which beats the two-week
		// estimate, so the projection runs to the end of that week.
		want := date(2026, time.July, 12)
		if got := p.defaultTarget(0); !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("the projection never lands in the past", func(t *testing.T) {
		// Counting whole elapsed spans put the end a day behind on the Monday
		// that opened each new week.
		for d := 1; d <= 60; d++ {
			stamp := date(2026, time.June, 1).AddDate(0, 0, d)
			restore := stubNow(t, stamp)
			p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
			got, ok := p.projectedEnd(0)
			restore()

			if !ok {
				t.Fatal("ok = false")
			}
			if got.Before(stamp) {
				t.Errorf("on %v the projected end is %v, already past",
					stamp.Format(dateFormat), got.Format(dateFormat))
			}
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

// @region test:target:tz -- CLOCK SKEW BETWEEN LOCAL now() AND UTC DATES

// A zone behind UTC, which is where the skew bites: from mid-morning onward
// the local day and the UTC instant disagree about which date it is.
var mountain = time.FixedZone("MST", -7*3600)

func TestTargetStatusIsSteadyAcrossZones(t *testing.T) {
	// 10:00 in Denver on Jun 15 is 17:00 UTC the same day. Differencing that
	// instant against a UTC-midnight target used to lose a whole day.
	local := time.Date(2026, time.June, 15, 10, 0, 0, 0, mountain)

	tests := []struct {
		name   string
		mode   timelineMode
		target time.Time
		want   string
	}{
		{"no-timeline, due today", timelineNone, date(2026, time.June, 15), textStyle.Render("Today")},
		{"no-timeline, due tomorrow", timelineNone, date(2026, time.June, 16), textStyle.Render("1d")},
		{"no-timeline, due yesterday", timelineNone, date(2026, time.June, 14), targetBehindStyle.Render("1d late")},
		{"no-timeline, twenty days out", timelineNone, date(2026, time.July, 5), textStyle.Render("20d")},
		{"velocity, due today", timelineVelocity, date(2026, time.June, 15), targetBehindStyle.Render("Today")},
		{"velocity, due yesterday", timelineVelocity, date(2026, time.June, 14), targetBehindStyle.Render("1d late")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, local)()
			p := targetProject(tt.mode, milestone{title: "A", duration: 2, target: tt.target})
			got, ok := p.targetStatus(0)
			if !ok {
				t.Fatal("ok = false")
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", plain(got), plain(tt.want))
			}
		})
	}
}

func TestTargetStatusAgreesWhateverTheClockReads(t *testing.T) {
	// The same calendar day must give the same answer at every hour, in every
	// zone. Only the date is meaningful; the time of day is not.
	target := date(2026, time.July, 5)
	var want string
	for _, zone := range []*time.Location{time.UTC, mountain, time.FixedZone("NZST", 12*3600)} {
		for _, hour := range []int{0, 9, 13, 23} {
			stamp := time.Date(2026, time.June, 15, hour, 30, 0, 0, zone)
			restore := stubNow(t, stamp)
			p := targetProject(timelineNone, milestone{title: "A", duration: 2, target: target})
			got, _ := p.targetStatus(0)
			restore()

			if want == "" {
				want = got
				continue
			}
			if got != want {
				t.Errorf("%v %02d:30 gave %q, want %q", zone, hour, plain(got), plain(want))
			}
		}
	}
	if plain(want) != "20d" {
		t.Errorf("baseline = %q, want 20d", plain(want))
	}
}

func TestVelocityRequirementIgnoresTheTimeOfDay(t *testing.T) {
	// Jun 15 to Jul 13 is 28 days, so 4 weeks exactly. A local clock leaking
	// into the division used to round the requirement off.
	target := date(2026, time.July, 13)
	var want string
	for _, stamp := range []time.Time{
		date(2026, time.June, 15),
		time.Date(2026, time.June, 15, 10, 0, 0, 0, mountain),
		time.Date(2026, time.June, 15, 23, 45, 0, 0, mountain),
	} {
		restore := stubNow(t, stamp)
		p := targetProject(timelineVelocity,
			milestone{title: "done", duration: 3, finished: date(2026, time.June, 5)},
			milestone{title: "A", duration: 5, target: target},
		)
		got, _ := p.targetStatus(1)
		restore()

		if want == "" {
			want = got
			continue
		}
		if got != want {
			t.Errorf("at %v got %q, want %q", stamp, plain(got), plain(want))
		}
	}
	// 5 open points over 4 weeks.
	if !strings.Contains(plain(want), "req 1.2Δp") {
		t.Errorf("baseline = %q, want req 1.2Δp", plain(want))
	}
}

func TestFinishedOnTheTargetReadsOnTime(t *testing.T) {
	defer stubNow(t, time.Date(2026, time.June, 20, 10, 0, 0, 0, mountain))()

	// Completing a milestone stamps a calendar date, so the status must not
	// depend on the hour it was ticked off.
	it := milestone{title: "A", duration: 2, target: date(2026, time.June, 20)}
	d := makeDetailViewModel(&it, 60, detailContext{timeline: timelineWeeks})
	d.confirm = newConfirm(confirmToggleCompletion, "")
	d.applyConfirm()

	if h, m, s := it.finished.Clock(); h|m|s != 0 {
		t.Errorf("finished = %v, want a date with no time of day", it.finished)
	}

	p := targetProject(timelineWeeks, it)
	got, ok := p.targetStatus(0)
	if !ok {
		t.Fatal("ok = false")
	}
	want := targetAheadStyle.Render(checkmark + " On time")
	if got != want {
		t.Errorf("got %q, want %q", plain(got), plain(want))
	}

	// And it must still read the same once the file has been through a save
	// and a reload, which re-parses the date as UTC midnight.
	var out project
	parseProject(renderProject(*p), &out)
	out.timeline = timelineWeeks
	out.startDate = p.startDate
	if reloaded, _ := out.targetStatus(0); reloaded != got {
		t.Errorf("after a reload got %q, want %q", plain(reloaded), plain(got))
	}
}

// @region test:target:colour -- VERDICT COLOURS

// lipgloss drops colour outside a terminal, so a rendered string carries no
// verdict under test. Assert on the style the code picked, as detailStatus's
// paceStyle tests already do.
func fg(s lipgloss.Style) lipgloss.TerminalColor { return s.GetForeground() }

func TestDayDiffCellColours(t *testing.T) {
	tests := []struct {
		name     string
		days     int
		finished bool
		text     string
		colour   lipgloss.TerminalColor
	}{
		{"open, due in twenty days", 20, false, "20d", lipgloss.TerminalColor(textColor)},
		{"open, due today", 0, false, "Today", lipgloss.TerminalColor(textColor)},
		{"open, ten days late", -10, false, "10d late", lipgloss.TerminalColor(errorColor)},
		{"finished twenty days early", 20, true, checkmark + " 20d early", lipgloss.TerminalColor(doneColor)},
		{"finished on the day", 0, true, checkmark + " On time", lipgloss.TerminalColor(doneColor)},
		{"finished ten days late", -10, true, checkmark + " 10d late", lipgloss.TerminalColor(errorColor)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, style := dayDiffCell(tt.days, tt.finished)
			if text != tt.text {
				t.Errorf("text = %q, want %q", text, tt.text)
			}
			if got := fg(style); got != tt.colour {
				t.Errorf("colour = %v, want %v", got, tt.colour)
			}
		})
	}
}

func TestWeeksOffCellColours(t *testing.T) {
	tests := []struct {
		delta  int
		text   string
		colour lipgloss.TerminalColor
	}{
		{2, "2w behind", lipgloss.TerminalColor(errorColor)},
		{1, "1w behind", lipgloss.TerminalColor(errorColor)},
		{0, "On track", lipgloss.TerminalColor(textColor)},
		{-1, "1w ahead", lipgloss.TerminalColor(doneColor)},
		{-3, "3w ahead", lipgloss.TerminalColor(doneColor)},
	}
	for _, tt := range tests {
		text, style := weeksOffCell(tt.delta)
		if text != tt.text {
			t.Errorf("delta %d: text = %q, want %q", tt.delta, text, tt.text)
		}
		if got := fg(style); got != tt.colour {
			t.Errorf("delta %d: colour = %v, want %v", tt.delta, got, tt.colour)
		}
	}
}

func TestVelocityBandStyle(t *testing.T) {
	tests := []struct {
		name     string
		cur, req float64
		colour   lipgloss.TerminalColor
	}{
		{"well ahead", 2.5, 1.0, lipgloss.TerminalColor(doneColor)},
		{"a tenth ahead is already green", 1.1, 1.0, lipgloss.TerminalColor(doneColor)},
		{"rounds up to a tenth ahead", 1.06, 1.0, lipgloss.TerminalColor(doneColor)},
		{"rounds to the same tenth, above", 1.04, 1.0, lipgloss.TerminalColor(textColor)},
		{"exactly level", 1.0, 1.0, lipgloss.TerminalColor(textColor)},
		{"rounds to the same tenth, below", 0.96, 1.0, lipgloss.TerminalColor(textColor)},
		{"a tenth behind is already red", 0.9, 1.0, lipgloss.TerminalColor(errorColor)},
		{"well behind", 0.2, 2.5, lipgloss.TerminalColor(errorColor)},
		{"nothing required, nothing done", 0, 0, lipgloss.TerminalColor(textColor)},
		{"the band is decided on what the pair displays", 0.94999, 1.04999, lipgloss.TerminalColor(errorColor)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fg(velocityBandStyle(tt.cur, tt.req)); got != tt.colour {
				t.Errorf("colour = %v, want %v", got, tt.colour)
			}
		})
	}
}

func TestTargetStatusPicksTheRightVerdictColour(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	// End to end: the cell the pane receives carries the right words, and the
	// branch that produced it carries the right verdict.
	tests := []struct {
		name   string
		mode   timelineMode
		it     milestone
		text   string
		colour lipgloss.TerminalColor
	}{
		// Jun 15 opens the third week of a two-week milestone, so the
		// projection has stretched to Jun 21.
		{
			"weeks mode, behind", timelineWeeks,
			milestone{title: "A", duration: 2, target: date(2026, time.June, 3)},
			"2w behind", lipgloss.TerminalColor(errorColor),
		},
		{
			"weeks mode, ahead", timelineWeeks,
			milestone{title: "A", duration: 2, target: date(2026, time.July, 1)},
			"2w ahead", lipgloss.TerminalColor(doneColor),
		},
		{
			"no timeline, late", timelineNone,
			milestone{title: "A", duration: 2, target: date(2026, time.June, 5)},
			"10d late", lipgloss.TerminalColor(errorColor),
		},
		{
			"finished early", timelineNone,
			milestone{
				title: "A", duration: 2,
				finished: date(2026, time.June, 1),
				target:   date(2026, time.June, 21),
			},
			checkmark + " 20d early", lipgloss.TerminalColor(doneColor),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := targetProject(tt.mode, tt.it)
			got, ok := p.targetStatus(0)
			if !ok {
				t.Fatal("ok = false")
			}
			if plain(got) != tt.text {
				t.Errorf("text = %q, want %q", plain(got), tt.text)
			}
			// Re-derive the cell through the style-bearing helper and check it
			// renders to the same words, so the two cannot drift apart.
			var want string
			switch {
			case tt.it.isFinished():
				text, style := dayDiffCell(daysBetween(tt.it.finished, tt.it.target), true)
				want, _ = style.Render(text), fg(style)
				if fg(style) != tt.colour {
					t.Errorf("colour = %v, want %v", fg(style), tt.colour)
				}
			case tt.mode == timelineWeeks:
				end, _ := p.projectedEnd(0)
				text, style := weeksOffCell(daysBetween(weekStart(tt.it.target), weekStart(end)) / 7)
				want = style.Render(text)
				if fg(style) != tt.colour {
					t.Errorf("colour = %v, want %v", fg(style), tt.colour)
				}
			default:
				text, style := dayDiffCell(daysUntil(tt.it.target), false)
				want = style.Render(text)
				if fg(style) != tt.colour {
					t.Errorf("colour = %v, want %v", fg(style), tt.colour)
				}
			}
			if got != want {
				t.Errorf("status = %q, helper = %q", plain(got), plain(want))
			}
		})
	}
}

func TestActualWeeksIgnoresTheTimeOfDay(t *testing.T) {
	// itemStart is a UTC-midnight Monday; now() is local. A raw subtraction
	// used to tip over a week boundary partway through the local evening, so
	// the planner grew a row on an overdue milestone at some arbitrary hour.
	itemStart := date(2026, time.June, 1)
	it := milestone{title: "A", duration: 1}

	var want int
	for i, stamp := range []time.Time{
		date(2026, time.June, 8),
		time.Date(2026, time.June, 8, 9, 0, 0, 0, mountain),
		time.Date(2026, time.June, 8, 18, 0, 0, 0, mountain),
		time.Date(2026, time.June, 8, 23, 59, 0, 0, mountain),
		time.Date(2026, time.June, 8, 11, 0, 0, 0, time.FixedZone("NZST", 12*3600)),
	} {
		restore := stubNow(t, stamp)
		got := it.actualWeeks(itemStart)
		restore()

		if i == 0 {
			want = got
			continue
		}
		if got != want {
			t.Errorf("at %v actualWeeks = %d, want %d", stamp, got, want)
		}
	}
	if want != 1 {
		t.Errorf("baseline = %d weeks, want 1", want)
	}
}

func TestProjectedEndIgnoresTheTimeOfDay(t *testing.T) {
	// actualWeeks feeds actualDuration, which feeds projectedEnd, which the
	// weeks-mode target status compares against. The skew reached all of it.
	var want time.Time
	for i, stamp := range []time.Time{
		date(2026, time.June, 8),
		time.Date(2026, time.June, 8, 18, 0, 0, 0, mountain),
		time.Date(2026, time.June, 8, 23, 59, 0, 0, mountain),
	} {
		restore := stubNow(t, stamp)
		p := targetProject(timelineWeeks, milestone{title: "A", duration: 1})
		got, ok := p.projectedEnd(0)
		restore()

		if !ok {
			t.Fatal("ok = false")
		}
		if i == 0 {
			want = got
			continue
		}
		if !got.Equal(want) {
			t.Errorf("at %v projectedEnd = %v, want %v", stamp, got, want)
		}
	}
}

func TestVelocityPairSurvivesAClockCrossingMidnight(t *testing.T) {
	// The guard that rules out a zero divisor and the division itself must
	// share one clock reading. A TUI redraws on every keystroke and can sit
	// open overnight, so two reads can straddle midnight.
	target := date(2026, time.July, 13)
	p := targetProject(timelineVelocity,
		milestone{title: "done", duration: 3, finished: date(2026, time.June, 5)},
		milestone{title: "A", duration: 5, target: target},
	)

	calls := 0
	prev := now
	now = func() time.Time {
		calls++
		// The first read lands on the day before the target; every later one
		// lands on the target itself, where the day count is zero.
		if calls == 1 {
			return time.Date(2026, time.July, 12, 23, 59, 59, 0, time.UTC)
		}
		return date(2026, time.July, 13)
	}
	t.Cleanup(func() { now = prev })

	got, ok := p.targetStatus(1)
	if !ok {
		t.Fatal("ok = false")
	}
	for _, bad := range []string{"Inf", "NaN"} {
		if strings.Contains(plain(got), bad) {
			t.Errorf("status = %q, which came from a divide by zero", plain(got))
		}
	}
}

func TestStampForIsADate(t *testing.T) {
	defer stubNow(t, time.Date(2026, time.June, 15, 14, 30, 0, 0, mountain))()

	got := stampFor(true)
	if h, m, s := got.Clock(); h|m|s != 0 {
		t.Errorf("stampFor = %v, want a date with no time of day", got)
	}
	if y, mo, d := got.Date(); y != 2026 || mo != time.June || d != 15 {
		t.Errorf("stampFor = %v, want the local calendar date Jun 15 2026", got)
	}
	if !stampFor(false).IsZero() {
		t.Error("stampFor(false) is not zero")
	}
}

func TestIsPastDueNormalisesBothSides(t *testing.T) {
	defer stubNow(t, time.Date(2026, time.June, 21, 9, 0, 0, 0, mountain))()

	// Yesterday, written two ways: UTC midnight as the file stores it, and a
	// local evening as a clock would hand it over. The local form is 03:00 UTC
	// the next day, so an unnormalised caller sees it as still to come.
	utc := date(2026, time.June, 20)
	local := time.Date(2026, time.June, 20, 20, 0, 0, 0, mountain)

	if !isPastDue(utc) {
		t.Error("yesterday does not count as past")
	}
	if isPastDue(utc) != isPastDue(local) {
		t.Errorf("isPastDue(UTC) = %v, isPastDue(local) = %v for the same calendar day",
			isPastDue(utc), isPastDue(local))
	}
	// And the day something actually falls due is not yet past.
	if isPastDue(date(2026, time.June, 21)) {
		t.Error("the due day itself counts as past")
	}
}

func TestProjectedEndOfAFinishedMilestoneDoesNotDrift(t *testing.T) {
	// weeksInto is driven by the clock and knows nothing of a finish date, so
	// using it unguarded walked a finished milestone's projection forward a
	// week at a time. The only way in is defaultTarget, which does not
	// short-circuit on isFinished.
	mk := func() *project {
		return targetProject(timelineWeeks, milestone{
			title: "A", duration: 2, finished: date(2026, time.June, 5),
		})
	}

	var want time.Time
	for i, stamp := range []time.Time{
		date(2026, time.June, 8),
		date(2026, time.June, 15),
		date(2026, time.July, 20),
		date(2027, time.January, 4),
	} {
		restore := stubNow(t, stamp)
		got, ok := mk().projectedEnd(0)
		def := mk().defaultTarget(0)
		restore()

		if !ok {
			t.Fatal("ok = false")
		}
		if i == 0 {
			want = got
			// The planner draws this milestone for one week, so it ends on
			// the Sunday of the week it started.
			if !want.Equal(date(2026, time.June, 7)) {
				t.Fatalf("projectedEnd = %v, want Jun 7 2026", want.Format(dateFormat))
			}
		}
		if !got.Equal(want) {
			t.Errorf("at %v projectedEnd = %v, want %v",
				stamp.Format(dateFormat), got.Format(dateFormat), want.Format(dateFormat))
		}
		if !def.Equal(want) {
			t.Errorf("at %v defaultTarget = %v, want %v",
				stamp.Format(dateFormat), def.Format(dateFormat), want.Format(dateFormat))
		}
	}
}

func TestProjectedEndFollowsTheWeeksThePlannerDraws(t *testing.T) {
	defer stubNow(t, date(2026, time.July, 20))()

	tests := []struct {
		name string
		it   milestone
		want time.Time
	}{
		{
			"finished inside its first week",
			milestone{title: "A", duration: 2, finished: date(2026, time.June, 5)},
			date(2026, time.June, 7),
		},
		{
			"finished in its second week",
			milestone{title: "A", duration: 2, finished: date(2026, time.June, 9)},
			date(2026, time.June, 14),
		},
		{
			"open and still inside its estimate is capped by the plan",
			milestone{title: "A", duration: 12},
			date(2026, time.August, 23), // Jun 1 + 12 weeks - 1
		},
		{
			"open and overrunning follows the clock",
			milestone{title: "A", duration: 2},
			date(2026, time.July, 26), // the Sunday of the week holding Jul 20
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := targetProject(timelineWeeks, tt.it)
			got, ok := p.projectedEnd(0)
			if !ok {
				t.Fatal("ok = false")
			}
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got.Format(dateFormat), tt.want.Format(dateFormat))
			}
			// Whatever the milestone's state, the projection must match the
			// last week the planner actually draws for it.
			drawn := p.itemStartDate(0).AddDate(0, 0, tt.it.weeksRendered(p.itemStartDate(0))*7-1)
			if tt.it.isFinished() && !got.Equal(drawn) {
				t.Errorf("projection %v does not match the drawn span ending %v",
					got.Format(dateFormat), drawn.Format(dateFormat))
			}
		})
	}
}
