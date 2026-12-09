package main

import (
	"strings"
	"testing"
)

func bodyFor(t *testing.T, it *milestone, active bool, mode timelineMode) string {
	t.Helper()
	// velocity is project-wide, so measure it over a project holding just this
	// milestone
	prj := project{items: []milestone{*it}, timeline: mode}
	v, ok := prj.velocity()
	ctx := detailContext{itemStart: mustDate(t, "Jun 1 2026"), isCurrent: true, timeline: mode, velocity: v, velocityOK: ok}
	var dv *detailViewModel
	if active {
		d := makeDetailViewModel(it, 80, ctx)
		dv = &d
	}
	return plain(getBody(it, dv, 80, 40, ctx))
}

// None mode drops every date-derived line for an unfinished item
func TestDetailBodyTimelineNoneUnfinished(t *testing.T) {
	defer stubNow(t, mustDate(t, "Sep 1 2026"))() // well past due
	it := tasksFixture()
	it.duration = 2

	out := bodyFor(t, it, true, timelineNone)
	for _, bad := range []string{"Due:", "Actual", "past", "Week ", "weekdays per", "tasks per"} {
		if strings.Contains(out, bad) {
			t.Errorf("None mode body contains %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{"Estimated: 2w", "hit c to mark", "Tasks done: 0", "Velocity:"} {
		if !strings.Contains(out, want) {
			t.Errorf("None mode body missing %q:\n%s", want, out)
		}
	}

	// inactive panel drops the hint but keeps the estimate
	inactive := bodyFor(t, it, false, timelineNone)
	if strings.Contains(inactive, "hit c") || !strings.Contains(inactive, "Estimated: 2w") {
		t.Errorf("inactive None body wrong:\n%s", inactive)
	}

	// weeks mode on the same item still shows dates
	weeks := bodyFor(t, it, true, timelineWeeks)
	for _, want := range []string{"Due:", "Actual", "Week ", "Tasks done:"} {
		if !strings.Contains(weeks, want) {
			t.Errorf("weeks mode body missing %q:\n%s", want, weeks)
		}
	}
}

// None mode drops the per-week quota: a bare count of this week's work, and
// velocity, are all that stay meaningful without a timeline.
func TestDetailBodyTimelineNoneStatusLine(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 3 2026"))()
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "a", completed: true, completedOn: mustDate(t, "Jun 2 2026")},
		{title: "b"},
	}}

	out := bodyFor(t, it, true, timelineNone)
	if !strings.Contains(out, "Tasks done: 1") {
		t.Errorf("count of this week missing:\n%s", out)
	}
	if strings.Contains(out, "Tasks done: 1/") {
		t.Errorf("None mode must not show a quota:\n%s", out)
	}
	if !strings.Contains(out, "Velocity: 1.0/wk") {
		t.Errorf("velocity missing:\n%s", out)
	}

	// still shown once everything is done
	it.tasks[1].completed = true
	it.tasks[1].completedOn = mustDate(t, "Jun 3 2026")
	if out := bodyFor(t, it, true, timelineNone); !strings.Contains(out, "Tasks done: 2") {
		t.Errorf("count missing when all tasks are done:\n%s", out)
	}
}

// None mode keeps completion date, estimate and the date-change hint, drops Actual
func TestDetailBodyTimelineNoneFinished(t *testing.T) {
	it := tasksFixture()
	it.duration = 2
	it.finished = mustDate(t, "Jun 20 2026")

	out := bodyFor(t, it, true, timelineNone)
	for _, want := range []string{"Completed on Jun 20, 2026", "Estimated: 2w", "-+ change date"} {
		if !strings.Contains(out, want) {
			t.Errorf("None mode finished body missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Actual") {
		t.Errorf("None mode finished body shows Actual:\n%s", out)
	}
	if weeks := bodyFor(t, it, true, timelineWeeks); !strings.Contains(weeks, "Actual: 3w") {
		t.Errorf("weeks mode finished body missing Actual:\n%s", weeks)
	}
}
