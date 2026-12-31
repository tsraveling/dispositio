package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func TestCeilDiv(t *testing.T) {
	tests := []struct{ a, b, want int }{
		{0, 3, 0}, {1, 3, 1}, {3, 3, 1}, {4, 3, 2}, {6, 3, 2}, {7, 3, 3},
		{5, 0, 5},  // a zero divisor is treated as one week
		{-2, 3, 0}, // an overshoot never asks for negative work
	}
	for _, tt := range tests {
		if got := ceilDiv(tt.a, tt.b); got != tt.want {
			t.Errorf("ceilDiv(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestThreeColumn(t *testing.T) {
	t.Run("justifies when the segments fit", func(t *testing.T) {
		got := threeColumn("LL", "CC", "RR", 40)
		if lipgloss.Width(got) != 40 {
			t.Fatalf("width = %d, want 40:\n%q", lipgloss.Width(got), got)
		}
		if !strings.HasPrefix(got, "LL") || !strings.HasSuffix(got, "RR") {
			t.Errorf("not flush to both edges: %q", got)
		}
		// centre sits within a character of the middle
		mid := strings.Index(got, "CC") + 1
		if mid < 19 || mid > 21 {
			t.Errorf("centre at %d, want near 20: %q", mid, got)
		}
	})

	t.Run("justifies on the last width that still leaves a gap", func(t *testing.T) {
		if got := threeColumn("LLLL", "CCCC", "RRRR", 14); got != "LLLL CCCC RRRR" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("falls back to a four-space join when too narrow", func(t *testing.T) {
		got := threeColumn("LLLL", "CCCC", "RRRR", 10)
		if got != "LLLL    CCCC    RRRR" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("an empty centre gives two columns", func(t *testing.T) {
		got := threeColumn("LL", "", "RR", 20)
		if got != "LL"+strings.Repeat(" ", 16)+"RR" {
			t.Errorf("got %q", got)
		}
	})
}

// builds the status line for a milestone, with velocity measured over a
// project holding only it.
func statusFor(t *testing.T, it *milestone, start string, mode timelineMode) string {
	t.Helper()
	prj := project{items: []milestone{*it}, timeline: mode}
	v, ok := prj.velocity()
	ctx := detailContext{itemStart: mustDate(t, start), isCurrent: true, timeline: mode, velocity: v, velocityOK: ok}
	return plain(milestoneStatusLine(it, ctx, 80))
}

// Three tasks left over two remaining weeks of a three-week milestone asks for
// two a week.
func TestStatusLineInProgress(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))() // Monday of week two
	it := &milestone{title: "M", duration: 3, tasks: []task{
		dated(t, "a", "Jun 2 2026"),
		{title: "b"}, {title: "c"}, {title: "d"},
	}}

	got := statusFor(t, it, "Jun 1 2026", timelineWeeks)
	for _, want := range []string{"Week 2/3", "Tasks done: 0/2", "Velocity: 0.5/wk"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%q", want, got)
		}
	}
}

// Past its planned span, the week counter keeps climbing rather than pinning.
func TestStatusLineOverrun(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 6 2026"))() // week six of a two-week plan
	it := &milestone{title: "M", duration: 2, tasks: []task{{title: "a"}, {title: "b"}}}

	got := statusFor(t, it, "Jun 1 2026", timelineWeeks)
	if !strings.Contains(got, "Week 6/2") {
		t.Errorf("missing overrun week in:\n%q", got)
	}
	// weeks remaining clamps to one, so the whole backlog lands on this week
	if !strings.Contains(got, "Tasks done: 0/2") {
		t.Errorf("missing clamped quota in:\n%q", got)
	}
}

// A milestone that has not started yet reports the shape of the plan, not a
// week it is not in.
func TestStatusLineFuture(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 1 2026"))()
	it := &milestone{title: "M", duration: 4, tasks: []task{
		{title: "a"}, {title: "b"}, {title: "c"}, {title: "d"}, {title: "e"},
	}}

	got := statusFor(t, it, "Jul 6 2026", timelineWeeks)
	for _, want := range []string{"5 in 4 weeks", "~2/week"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%q", want, got)
		}
	}
	if strings.Contains(got, "Week ") || strings.Contains(got, "Tasks done") {
		t.Errorf("future milestone must not report a current week:\n%q", got)
	}
}

func TestStatusLineVelocityUnknown(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	it := &milestone{title: "M", duration: 3, tasks: []task{{title: "a", completed: true}, {title: "b"}}}
	got := statusFor(t, it, "Jun 1 2026", timelineWeeks)
	if !strings.Contains(got, "Velocity: ?") {
		t.Errorf("want an unknown velocity in:\n%q", got)
	}
}

// Colour tracks how much of the week is gone without the quota being met.
func TestPaceStyle(t *testing.T) {
	tests := []struct {
		name       string
		day        string
		done, need int
		want       lipgloss.Color
	}{
		{"quota met beats every other rule", "Jun 7 2026", 2, 2, doneColor},
		{"quota beaten", "Jun 7 2026", 5, 2, doneColor},
		{"monday behind is still quiet", "Jun 1 2026", 0, 2, dimColor},
		{"tuesday with some progress", "Jun 2 2026", 1, 2, textColor},
		{"wednesday behind warns", "Jun 3 2026", 1, 2, warningColor},
		{"thursday behind warns", "Jun 4 2026", 1, 2, warningColor},
		{"friday behind is an error", "Jun 5 2026", 1, 2, errorColor},
		{"sunday behind is an error", "Jun 7 2026", 1, 2, errorColor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, mustDate(t, tt.day))()
			got := paceStyle(tt.done, tt.need).GetForeground()
			if got != lipgloss.TerminalColor(tt.want) {
				t.Errorf("colour = %v, want %v", got, tt.want)
			}
		})
	}
}

// itemStart is a UTC-midnight Monday and now() is local, so deciding "future"
// by instant flips the line for hours either side of the boundary. It has to
// be decided by week.
func TestStatusLineFutureBoundaryIgnoresZoneOffset(t *testing.T) {
	it := &milestone{title: "M", duration: 3, tasks: []task{{title: "a"}, {title: "b"}, {title: "c"}}}
	start := mustDate(t, "Jun 8 2026") // a Monday, UTC midnight

	// local wall-clock readings, which is what the user actually sees
	tests := []struct {
		name   string
		zone   string
		y      int
		mo     time.Month
		d, h   int
		future bool
	}{
		{"the sunday evening before, behind UTC", "America/New_York", 2026, time.June, 7, 20, true},
		{"the monday morning it starts, ahead of UTC", "Australia/Sydney", 2026, time.June, 8, 8, false},
		{"midweek", "UTC", 2026, time.June, 10, 12, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tt.zone)
			if err != nil {
				t.Skipf("zone %s unavailable", tt.zone)
			}
			defer stubNow(t, time.Date(tt.y, tt.mo, tt.d, tt.h, 0, 0, 0, loc))()

			ctx := detailContext{itemStart: start, timeline: timelineWeeks}
			got := plain(milestoneStatusLine(it, ctx, 80))
			isFuture := strings.Contains(got, " in 3 weeks")
			if isFuture != tt.future {
				t.Errorf("future = %v, want %v, in:\n%q", isFuture, tt.future, got)
			}
			if !isFuture && strings.Contains(got, "Week 0/") {
				t.Errorf("there is no week zero:\n%q", got)
			}
		})
	}
}

// The week's quota is fixed when the week opens. Closing tasks must move the
// numerator only, or the pair reads as met before the work is done.
func TestStatusLineQuotaHoldsStillAsTasksClose(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))() // Monday of week two
	tasks := make([]task, 10)
	for i := range tasks {
		tasks[i] = task{title: string(rune('a' + i))}
	}
	it := &milestone{title: "M", duration: 3, tasks: tasks}
	ctx := detailContext{itemStart: mustDate(t, "Jun 1 2026"), timeline: timelineWeeks}

	// 10 open over the 2 weeks left asks for 5 this week, and keeps asking 5
	for i := 0; i < 6; i++ {
		got := plain(milestoneStatusLine(it, ctx, 80))
		want := fmt.Sprintf("Tasks done: %d/5", i)
		if !strings.Contains(got, want) {
			t.Fatalf("after %d closed: want %q in:\n%q", i, want, got)
		}
		if i < len(it.tasks) {
			it.tasks[i].completed = true
			it.tasks[i].completedOn = now()
		}
	}
}

// Green must not arrive before the quota does. Both halves come from the
// production functions, so a regression in either is caught here: lipgloss
// emits no ANSI under test, so the colour cannot be read back off the
// rendered line.
func TestStatusLineGoesGreenOnlyAtQuota(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	tasks := make([]task, 10)
	for i := range tasks {
		tasks[i] = task{title: string(rune('a' + i))}
	}
	it := &milestone{title: "M", duration: 3, tasks: tasks}

	for closed := 0; closed <= 5; closed++ {
		for i := 0; i < closed; i++ {
			it.tasks[i].completed = true
			it.tasks[i].completedOn = now()
		}
		doneThisWeek := it.tasksCompletedInWeek(now())
		needed := weeklyQuota(it, it.duration, weeksInto(mustDate(t, "Jun 1 2026")), doneThisWeek)
		green := paceStyle(doneThisWeek, needed).GetForeground() == lipgloss.TerminalColor(doneColor)
		if green != (closed >= 5) {
			t.Errorf("%d of 5 closed: green = %v", closed, green)
		}
		for i := range it.tasks {
			it.tasks[i].completed = false
			it.tasks[i].completedOn = time.Time{}
		}
	}
}

// Both halves of the upcoming-milestone line pace the same work. Counting
// remaining tasks on the left while dividing the total on the right made the
// pair contradict itself: "6 in 2 weeks" beside "~5/week".
func TestStatusLineFuturePacesRemainingWork(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 1 2026"))()

	tests := []struct {
		name        string
		total, done int
		left, rate  string
	}{
		{"nothing done yet", 10, 0, "10 in 2 weeks", "~5/week"},
		{"some already ticked off", 10, 4, "6 in 2 weeks", "~3/week"},
		{"nearly all done", 10, 9, "1 in 2 weeks", "~1/week"},
		{"all done", 10, 10, "0 in 2 weeks", "~0/week"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			it := &milestone{title: "M", duration: 2}
			for i := range tt.total {
				if i < tt.done {
					it.tasks = append(it.tasks, dated(t, fmt.Sprintf("t%d", i), "May 4 2026"))
					continue
				}
				it.tasks = append(it.tasks, task{title: fmt.Sprintf("t%d", i)})
			}

			got := statusFor(t, it, "Jul 6 2026", timelineWeeks)
			for _, want := range []string{tt.left, tt.rate} {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in:\n%q", want, got)
				}
			}
		})
	}
}

func TestStatusLineFutureVelocityPacesRemainingWork(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 1 2026"))()

	it := &milestone{title: "M", duration: 2}
	for i := range 10 {
		if i < 4 {
			it.tasks = append(it.tasks, dated(t, fmt.Sprintf("t%d", i), "May 4 2026"))
			continue
		}
		it.tasks = append(it.tasks, task{title: fmt.Sprintf("t%d", i)})
	}

	// 2 points at 0.5 points per week is a 4-week budget.
	ctx := detailContext{
		itemStart:       mustDate(t, "Jul 6 2026"),
		isCurrent:       true,
		timeline:        timelineVelocity,
		pointVelocity:   0.5,
		pointVelocityOK: true,
	}
	got := plain(milestoneStatusLine(it, ctx, 80))

	// 6 remaining over 4.0 weeks, not 10 over 4.0.
	for _, want := range []string{"6 in 4.0 weeks", "~1.5/week"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%q", want, got)
		}
	}
	if strings.Contains(got, "~2.5/week") {
		t.Errorf("the rate still divides the total:\n%q", got)
	}
}

// A fast project can round a small milestone's budget down to nothing. The
// due date then ran a day before the milestone's own start, and the pane
// called it past due.
func TestDueDateNeverPrecedesTheStart(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 1 2026"))()

	start := mustDate(t, "Jun 1 2026")
	it := &milestone{title: "M", duration: 1, tasks: []task{{title: "a"}}}
	ctx := detailContext{
		itemStart:       start,
		timeline:        timelineVelocity,
		pointVelocity:   21, // 1 point is 0.048 weeks, which rounds to no days
		pointVelocityOK: true,
	}

	budget, ok := ctx.weekBudget(it)
	if !ok {
		t.Fatal("weekBudget = false")
	}
	if days := int(math.Round(budget * 7)); days != 0 {
		t.Fatalf("the budget is %d days, so this no longer covers the case", days)
	}

	got := plain(getBody(it, nil, 80, 40, ctx))
	if !strings.Contains(got, "Due: "+fmtFullDate(start)) {
		t.Errorf("want a due date of %s in:\n%s", fmtFullDate(start), got)
	}
	if strings.Contains(got, fmtFullDate(start.AddDate(0, 0, -1))) {
		t.Errorf("the due date precedes the milestone's start:\n%s", got)
	}
}
