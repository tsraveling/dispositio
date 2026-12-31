package main

import (
	"github.com/charmbracelet/lipgloss"
	"strings"
	"testing"
	"time"
)

// @region test:planner:target -- TARGET SEGMENT ON THE MILESTONE ROW

func TestTargetSegment(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	tests := []struct {
		name   string
		target time.Time
		used   int
		panel  int
		want   string
	}{
		{"no target renders nothing", time.Time{}, 0, 60, ""},
		{"room for the date", date(2026, time.October, 30), 20, 60, " ◎10.30"},
		{"next year keeps its year", date(2027, time.October, 30), 20, 60, " ◎10.30.27"},
		{"exactly fits", date(2026, time.October, 30), 53, 60, " ◎10.30"},
		{"one column short collapses to the glyph", date(2026, time.October, 30), 54, 60, " ◎"},
		{"the glyph exactly fits", date(2026, time.October, 30), 58, 60, " ◎"},
		{"a row that fits drops the glyph rather than wrap", date(2026, time.October, 30), 59, 60, ""},
		{"a row already past the edge keeps the glyph", date(2026, time.October, 30), 80, 60, " ◎"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			it := milestone{title: "A", duration: 1, target: tt.target}
			if got := plain(targetSegment(&it, tt.used, tt.panel)); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPlannerRowShowsTarget(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	p := projectFixture(t)
	p.items[1].target = date(2026, time.October, 30)
	m, _ := makePlannerViewModel(p)
	out := plain(m.plannerView())

	var row string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "second") {
			row = l
			break
		}
	}
	if row == "" {
		t.Fatalf("no row for the second milestone:\n%s", out)
	}
	if !strings.Contains(row, "◎10.30") {
		t.Errorf("row is missing the target: %q", row)
	}
	// The target sits between the title and the task count.
	if i, j := strings.Index(row, "second"), strings.Index(row, "◎"); i > j {
		t.Errorf("target precedes the title in %q", row)
	}

	// Milestones without a target get no marker at all.
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "first") || strings.Contains(l, "third") {
			if strings.Contains(l, "◎") {
				t.Errorf("untargeted milestone carries a marker: %q", l)
			}
		}
	}
}

// the planner's own panel width rule, mirrored so the test can assert against
// the same budget the renderer spends.
func plannerPanelWidth() int {
	if cfg.ww < minSideBySideWidth {
		return cfg.ww - 4
	}
	return cfg.ww/2 - 4
}

func TestPlannerRowTargetNeverBreaksARowThatFits(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	// The panel wraps any row wider than itself, so a target must never push
	// a row that fits over the edge. A row already past it wraps either way.
	for _, title := range []string{
		"Short",
		"A somewhat longer milestone title",
		strings.Repeat("wide ", 8) + "title",
	} {
		for _, w := range []int{60, 80, 100, 120, 160, 200} {
			withWidth(t, w)
			panel := plannerPanelWidth()

			with, _ := makePlannerViewModel(&project{
				name: "Venice", startDate: mustDate(t, "Jun 1 2026"),
				items: []milestone{{title: title, duration: 1, target: date(2026, time.October, 30)}},
			})
			without, _ := makePlannerViewModel(&project{
				name: "Venice", startDate: mustDate(t, "Jun 1 2026"),
				items: []milestone{{title: title, duration: 1}},
			})

			row := func(m plannerViewModel) int {
				for _, l := range strings.Split(plain(m.plannerView()), "\n") {
					if strings.Contains(l, title) {
						return lipgloss.Width(l)
					}
				}
				return -1
			}
			bare, targeted := row(without), row(with)
			if bare < 0 || targeted < 0 {
				t.Fatalf("at width %d the row went missing", w)
			}
			if bare <= panel && targeted > panel {
				t.Errorf("at width %d the target broke a row that fit: %d to %d columns, panel %d",
					w, bare, targeted, panel)
			}
		}
	}
}

func TestPlannerRowKeepsTheGlyphOnAnOverflowingRow(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()
	withWidth(t, 100)

	// Dropping the marker here bought nothing: the title alone already
	// overruns the panel, so the row wraps with or without it.
	long := strings.Repeat("wide ", 10) + "title"
	m, _ := makePlannerViewModel(&project{
		name: "Venice", startDate: mustDate(t, "Jun 1 2026"),
		items: []milestone{{title: long, duration: 1, target: date(2026, time.October, 30)}},
	})
	out := plain(m.plannerView())
	if !strings.Contains(out, targetGlyph) {
		t.Errorf("the overflowing row lost its target marker:\n%s", out)
	}
}

func TestPlannerRowTargetCollapsesWhenNarrow(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	short := "Movement"
	p := &project{
		name:      "Venice",
		startDate: mustDate(t, "Jun 1 2026"),
		items: []milestone{
			{title: short, duration: 1, target: date(2026, time.October, 30)},
		},
	}

	withWidth(t, 200)
	m, _ := makePlannerViewModel(p)
	if out := plain(m.plannerView()); !strings.Contains(out, "◎10.30") {
		t.Errorf("date dropped on a wide row:\n%s", out)
	}

	// A title padded to just inside the panel keeps the glyph and loses the
	// date. Finding the exact length by hand is brittle, so walk one out.
	withWidth(t, 120)
	panel := plannerPanelWidth()
	found := false
	for n := 1; n < panel; n++ {
		p.items[0].title = strings.Repeat("x", n)
		m, _ := makePlannerViewModel(p)
		out := plain(m.plannerView())
		if strings.Contains(out, "◎") && !strings.Contains(out, "◎10.30") {
			found = true
			break
		}
	}
	if !found {
		t.Error("no title length leaves room for the glyph but not the date")
	}
}

func TestPlannerRowTargetOnAFinishedMilestone(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	p := projectFixture(t)
	p.items[0].target = date(2026, time.June, 10)
	m, _ := makePlannerViewModel(p)
	out := plain(m.plannerView())

	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "first") {
			if !strings.Contains(l, "◎6.10") {
				t.Errorf("finished milestone lost its target: %q", l)
			}
			return
		}
	}
	t.Fatalf("no row for the first milestone:\n%s", out)
}

// @region test:detail:target -- TARGET LINE IN THE DETAIL PANE

func TestDetailTargetLine(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	t.Run("no target renders no line", func(t *testing.T) {
		it := milestone{title: "A", duration: 2}
		if got := targetLine(&it, detailContext{}, 60); got != "" {
			t.Errorf("got %q, want empty", plain(got))
		}
	})

	t.Run("this year drops the year", func(t *testing.T) {
		it := milestone{title: "A", duration: 2, target: date(2026, time.July, 4)}
		got := plain(targetLine(&it, detailContext{targetStatus: "x"}, 60))
		if !strings.HasPrefix(got, "◎ Jul 4") {
			t.Errorf("got %q, want it to start with ◎ Jul 4", got)
		}
		if strings.Contains(got, "2026") {
			t.Errorf("got %q, want no year", got)
		}
	})

	t.Run("another year keeps the year", func(t *testing.T) {
		it := milestone{title: "A", duration: 2, target: date(2027, time.July, 4)}
		got := plain(targetLine(&it, detailContext{targetStatus: "x"}, 60))
		if !strings.HasPrefix(got, "◎ Jul 4, 2027") {
			t.Errorf("got %q, want it to start with ◎ Jul 4, 2027", got)
		}
	})

	t.Run("the status is flush right", func(t *testing.T) {
		it := milestone{title: "A", duration: 2, target: date(2026, time.July, 4)}
		got := plain(targetLine(&it, detailContext{targetStatus: textStyle.Render("On track")}, 60))
		if w := len([]rune(got)); w != 60 {
			t.Errorf("line width = %d, want 60: %q", w, got)
		}
		if !strings.HasSuffix(got, "On track") {
			t.Errorf("got %q, want it to end with On track", got)
		}
	})
}

func TestDetailBodyShowsTarget(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineWeeks,
		milestone{title: "Build it", duration: 2, target: date(2026, time.July, 4)},
	)
	status, _ := p.targetStatus(0)
	ctx := detailContext{
		itemStart:    p.itemStartDate(0),
		isCurrent:    true,
		timeline:     timelineWeeks,
		targetStatus: status,
	}

	body := plain(getBody(&p.items[0], nil, 60, 40, ctx))
	if !strings.Contains(body, "◎ Jul 4") {
		t.Errorf("body is missing the target line:\n%s", body)
	}
	if !strings.Contains(body, "ahead") && !strings.Contains(body, "behind") && !strings.Contains(body, "On track") {
		t.Errorf("body is missing the status:\n%s", body)
	}

	// The target line sits directly under the title, above the description.
	lines := strings.Split(body, "\n")
	titleAt, targetAt := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "Build it") && titleAt < 0 {
			titleAt = i
		}
		if strings.Contains(l, "◎") && targetAt < 0 {
			targetAt = i
		}
	}
	if targetAt != titleAt+1 {
		t.Errorf("target line at %d, title at %d; want it directly under:\n%s", targetAt, titleAt, body)
	}
}

func TestDetailBodyWithoutTargetHasNoBlank(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineWeeks, milestone{title: "Build it", duration: 2})
	ctx := detailContext{itemStart: p.itemStartDate(0), timeline: timelineWeeks}
	body := plain(getBody(&p.items[0], nil, 60, 40, ctx))

	lines := strings.Split(body, "\n")
	if !strings.Contains(lines[0], "Build it") {
		t.Fatalf("unexpected first line %q", lines[0])
	}
	if strings.TrimSpace(lines[1]) != "" {
		t.Errorf("line after the title = %q, want the usual blank", lines[1])
	}
	if strings.TrimSpace(lines[2]) == "" {
		t.Errorf("a second blank was reserved for the absent target:\n%s", body)
	}
}

func TestDetailContextCarriesTargetStatus(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	p := projectFixture(t)
	p.items[1].target = date(2026, time.October, 30)
	m, _ := makePlannerViewModel(p)

	if got := m.detailContextFor(1).targetStatus; got == "" {
		t.Error("targetStatus is empty for a milestone with a target")
	}
	if got := m.detailContextFor(2).targetStatus; got != "" {
		t.Errorf("targetStatus = %q for a milestone without a target, want empty", plain(got))
	}
}

func TestDueCountdownAgreesWithTheTargetLine(t *testing.T) {
	// The two sit a few rows apart in the same pane, so they must not disagree
	// about how many days are left. Both read a UTC-midnight date against a
	// local clock.
	defer stubNow(t, time.Date(2026, time.June, 15, 10, 0, 0, 0, mountain))()

	// Jun 1 is a Monday; a 3-week milestone is due Jun 21, six days out.
	p := targetProject(timelineWeeks,
		milestone{title: "Movement", duration: 3, target: date(2026, time.June, 21)},
	)
	status, _ := p.targetStatus(0)
	ctx := detailContext{
		itemStart:    p.itemStartDate(0),
		isCurrent:    true,
		timeline:     timelineWeeks,
		targetStatus: status,
	}
	body := plain(getBody(&p.items[0], nil, 70, 40, ctx))

	if !strings.Contains(body, "(6d)") {
		t.Errorf("due countdown is not 6d:\n%s", body)
	}
	if !strings.Contains(body, "On track") {
		t.Errorf("target status is not On track:\n%s", body)
	}
	if strings.Contains(body, "(5d)") {
		t.Errorf("due countdown lost a day to the local clock:\n%s", body)
	}
}

func TestIsPastDue(t *testing.T) {
	// A UTC-midnight due date against a local clock: the line must stay dim
	// for the whole of the day itself, in any zone.
	due := date(2026, time.June, 21)
	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"the day before, local morning", time.Date(2026, time.June, 20, 10, 0, 0, 0, mountain), false},
		{"the day before, local night", time.Date(2026, time.June, 20, 23, 30, 0, 0, mountain), false},
		{"the due day, local morning", time.Date(2026, time.June, 21, 9, 0, 0, 0, mountain), false},
		{"the due day, local night", time.Date(2026, time.June, 21, 23, 30, 0, 0, mountain), false},
		{"the due day in UTC", date(2026, time.June, 21), false},
		{"the day after", time.Date(2026, time.June, 22, 0, 30, 0, 0, mountain), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, tt.now)()
			if got := isPastDue(due); got != tt.want {
				t.Errorf("isPastDue = %v, want %v", got, tt.want)
			}
		})
	}
}
