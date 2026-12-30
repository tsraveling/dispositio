package main

import (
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
		{"no room at all still shows the glyph", date(2026, time.October, 30), 59, 60, " ◎"},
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

func TestPlannerRowTargetCollapsesWhenNarrow(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	long := strings.Repeat("wide ", 8) + "title"
	p := &project{
		name:      "Venice",
		startDate: mustDate(t, "Jun 1 2026"),
		items: []milestone{
			{title: long, duration: 1, target: date(2026, time.October, 30)},
		},
	}

	withWidth(t, 60)
	m, _ := makePlannerViewModel(p)
	out := plain(m.plannerView())
	if !strings.Contains(out, "◎") {
		t.Fatalf("glyph missing entirely:\n%s", out)
	}
	if strings.Contains(out, "◎10.30") {
		t.Errorf("date survived a row too narrow to hold it:\n%s", out)
	}

	withWidth(t, 200)
	m, _ = makePlannerViewModel(p)
	if out := plain(m.plannerView()); !strings.Contains(out, "◎10.30") {
		t.Errorf("date dropped on a wide row:\n%s", out)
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
