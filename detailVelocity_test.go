package main

import (
	"strings"
	"testing"
)

func velCtx(t *testing.T, p *project, idx int) detailContext {
	t.Helper()
	pv, pvOK, _ := p.projectVelocity()
	v, vOK := p.velocity()
	return detailContext{
		itemStart:       p.itemStartDate(idx),
		isCurrent:       p.isCurrent(idx),
		timeline:        p.timeline,
		velocity:        v,
		velocityOK:      vOK,
		pointVelocity:   pv,
		pointVelocityOK: pvOK,
	}
}

func TestEstimateLabelPerMode(t *testing.T) {
	it := &milestone{title: "m", duration: 5}
	if got := estimateLabel(it, timelineVelocity); got != "5p" {
		t.Errorf("velocity label = %q, want 5p", got)
	}
	for _, mode := range []timelineMode{timelineWeeks, timelineNone} {
		if got := estimateLabel(it, mode); got != "5w" {
			t.Errorf("%v label = %q, want 5w", mode, got)
		}
	}
}

func TestEstimateAndElapsedLines(t *testing.T) {
	tests := []struct {
		mode           timelineMode
		duration       int
		wantEstimate   string
		elapsed        int
		wantElapsedStr string
	}{
		{timelineWeeks, 3, "Estimated: 3w", 4, "Actual: 4w"},
		{timelineNone, 1, "Estimated: 1w", 0, "Actual: <1w"},
		{timelineVelocity, 3, "Estimated Size: 3 points", 4, "Duration: 4w"},
		{timelineVelocity, 1, "Estimated Size: 1 point", 0, "Duration: <1w"},
	}
	for _, tt := range tests {
		it := &milestone{title: "m", duration: tt.duration}
		if got := estimateLine(it, tt.mode); got != tt.wantEstimate {
			t.Errorf("%v estimate = %q, want %q", tt.mode, got, tt.wantEstimate)
		}
		if got := elapsedLine(tt.elapsed, tt.mode); got != tt.wantElapsedStr {
			t.Errorf("%v elapsed = %q, want %q", tt.mode, got, tt.wantElapsedStr)
		}
	}
}

// The estimate is flush right on the title's first line, and survives a pane
// too narrow to hold the title beside it.
func TestTitleBlockRightAlignsEstimate(t *testing.T) {
	it := &milestone{title: "Short", duration: 5}
	lines := titleBlock(it, timelineVelocity, 20)
	if len(lines) != 1 {
		t.Fatalf("want one line, got %d: %q", len(lines), lines)
	}
	if got := plain(lines[0]); got != "Short             5p" {
		t.Errorf("line = %q", got)
	}

	long := &milestone{title: "A milestone title long enough to wrap twice over", duration: 13}
	wrapped := titleBlock(long, timelineVelocity, 20)
	if len(wrapped) < 2 {
		t.Fatalf("want a wrapped title, got %q", wrapped)
	}
	if !strings.HasSuffix(plain(wrapped[0]), "13p") {
		t.Errorf("estimate missing from first line: %q", plain(wrapped[0]))
	}
	for i, l := range wrapped {
		if got := len(plain(l)); got > 20 {
			t.Errorf("line %d is %d wide, over the 20 available: %q", i, got, plain(l))
		}
	}

	// Even at an absurd width the estimate stays on screen.
	narrow := titleBlock(long, timelineVelocity, 4)
	if !strings.Contains(plain(narrow[0]), "13p") {
		t.Errorf("estimate lost at width 4: %q", plain(narrow[0]))
	}
}

func TestWeekBudget(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()

	// 2 points over two weeks: one point a week, so a 3-pointer budgets 3.
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "open", duration: 3},
	)
	ctx := velCtx(t, p, 1)
	got, ok := ctx.weekBudget(&p.items[1])
	if !ok {
		t.Fatal("want a budget once velocity is known")
	}
	if got != 3 {
		t.Errorf("budget = %v, want 3", got)
	}

	// Nothing finished: no pace, so no budget and no dates.
	open := velProject(t, milestone{title: "open", duration: 3})
	octx := velCtx(t, open, 0)
	if _, ok := octx.weekBudget(&open.items[0]); ok {
		t.Error("want no budget before anything finishes")
	}
	if octx.dated(&open.items[0]) {
		t.Error("velocity mode with no pace must not claim dates")
	}

	// Weeks mode always has dates; None mode never does.
	if !(detailContext{timeline: timelineWeeks}).dated(&milestone{duration: 2}) {
		t.Error("weeks mode should be dated")
	}
	if (detailContext{timeline: timelineNone}).dated(&milestone{duration: 2}) {
		t.Error("none mode should not be dated")
	}
}

// Velocity mode with no pace yet falls back to the estimate-only presentation.
func TestDetailBodyVelocityUnknownFallsBack(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "open", duration: 3, tasks: []task{{title: "t"}}})
	out := plain(getBody(&p.items[0], nil, 60, 30, velCtx(t, p, 0)))

	if !strings.Contains(out, "Estimated Size: 3 points") {
		t.Errorf("want the point estimate in:\n%s", out)
	}
	for _, unwanted := range []string{"Due:", "Estimated: 3w", "Actual:"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("did not want %q in:\n%s", unwanted, out)
		}
	}
	if !strings.Contains(out, "3p") {
		t.Errorf("want the title-row estimate in:\n%s", out)
	}
}

// With a pace known, velocity mode shows dates derived from the point budget.
func TestDetailBodyVelocityShowsDates(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "open", duration: 3, tasks: []task{{title: "t"}}},
	)
	out := plain(getBody(&p.items[1], nil, 60, 30, velCtx(t, p, 1)))
	if !strings.Contains(out, "Due:") {
		t.Errorf("want a due date in:\n%s", out)
	}
	if strings.Contains(out, "Estimated: 3w") {
		t.Errorf("weeks wording leaked into velocity mode:\n%s", out)
	}
}

// A finished milestone reads its size in points and its elapsed time as a
// duration, never as the "actual" of a week estimate it never had.
func TestDetailBodyVelocityFinishedWording(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 22 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 15 2026")},
	)
	out := plain(getBody(&p.items[0], nil, 60, 30, velCtx(t, p, 0)))
	if !strings.Contains(out, "Estimated Size: 2 points") {
		t.Errorf("want the point estimate in:\n%s", out)
	}
	if !strings.Contains(out, "Duration:") {
		t.Errorf("want a duration line in:\n%s", out)
	}
	if strings.Contains(out, "Actual:") {
		t.Errorf("weeks wording leaked into velocity mode:\n%s", out)
	}
}

// Weeks mode is untouched by any of this.
func TestDetailBodyWeeksWordingUnchanged(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 22 2026"))()
	p := &project{
		startDate: mustDate(t, velStart),
		timeline:  timelineWeeks,
		items:     []milestone{{title: "done", duration: 2, finished: mustDate(t, "Jun 15 2026")}},
	}
	out := plain(getBody(&p.items[0], nil, 60, 30, velCtx(t, p, 0)))
	for _, want := range []string{"Estimated: 2w", "Actual:", "2w"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Estimated Size") || strings.Contains(out, "Duration:") {
		t.Errorf("velocity wording leaked into weeks mode:\n%s", out)
	}
}

// The status line paces against the point budget, with one decimal, not
// against the raw point count.
func TestStatusLineVelocityUsesPointBudget(t *testing.T) {
	// 2 points landed by week 1, measured over 4 weeks: 0.5 points a week, so
	// a point costs two weeks.
	defer stubNow(t, mustDate(t, "Jun 22 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "current", duration: 3, tasks: []task{{title: "a"}, {title: "b"}}},
		milestone{title: "ahead", duration: 5, tasks: []task{{title: "c"}, {title: "d"}}},
	)

	// The current milestone is 3 points, so 6.0 weeks, not 3.
	cur := plain(milestoneStatusLine(&p.items[1], velCtx(t, p, 1), 60))
	if !strings.Contains(cur, "Week 2/6.0") {
		t.Errorf("want \"Week 2/6.0\" in:\n%q", cur)
	}

	// The one still ahead is 5 points, so 10.0 weeks.
	ahead := plain(milestoneStatusLine(&p.items[2], velCtx(t, p, 2), 60))
	if !strings.Contains(ahead, "2 in 10.0 weeks") {
		t.Errorf("want a decimal week budget in:\n%q", ahead)
	}
	if !strings.Contains(ahead, "/week") {
		t.Errorf("want a per-week pace in:\n%q", ahead)
	}
}

// Task velocity is a separate measure and this feature must not disturb it.
func TestTaskVelocitySegmentUnchangedInVelocityMode(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026"),
			tasks: []task{{title: "a", completed: true, completedOn: mustDate(t, "Jun 2 2026")}}},
		milestone{title: "open", duration: 3, tasks: []task{{title: "b"}}},
	)
	out := plain(milestoneStatusLine(&p.items[1], velCtx(t, p, 1), 60))
	if !strings.Contains(out, "Velocity: 0.5/wk") {
		t.Errorf("want the unchanged task velocity in:\n%q", out)
	}
}
