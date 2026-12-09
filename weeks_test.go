package main

import (
	"testing"
	"time"
)

func dated(t *testing.T, title, on string) task {
	t.Helper()
	return task{title: title, completed: true, completedOn: mustDate(t, on)}
}

func TestTasksCompletedInWeek(t *testing.T) {
	m := milestone{tasks: []task{
		dated(t, "mon", "Jun 1 2026"),
		dated(t, "sun", "Jun 7 2026"),
		dated(t, "next mon", "Jun 8 2026"),
		dated(t, "prev sun", "May 31 2026"),
		{title: "open"},
		{title: "done long ago, never stamped", completed: true},
	}}
	// subtasks never count toward the weekly total
	m.tasks[4].subtasks = []subtask{{title: "s", completed: true, completedOn: mustDate(t, "Jun 2 2026")}}

	tests := []struct {
		name string
		when string
		want int
	}{
		{"week of Jun 1, asked on its monday", "Jun 1 2026", 2},
		{"same week, asked midweek", "Jun 4 2026", 2},
		{"same week, asked on its sunday", "Jun 7 2026", 2},
		{"the week after", "Jun 8 2026", 1},
		{"the week before", "May 25 2026", 1},
		{"a week with nothing in it", "Jun 15 2026", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := m.tasksCompletedInWeek(mustDate(t, tt.when)); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestProjectTasksCompletedInWeekSumsMilestones(t *testing.T) {
	p := project{items: []milestone{
		{tasks: []task{dated(t, "a", "Jun 1 2026")}},
		{tasks: []task{dated(t, "b", "Jun 3 2026"), dated(t, "c", "Jun 9 2026")}},
	}}
	if got := p.tasksCompletedInWeek(mustDate(t, "Jun 4 2026")); got != 2 {
		t.Errorf("got %d, want 2", got)
	}
}

// Weeks before the first stamp are excluded, so work finished before stamping
// existed does not drag the average down. Idle weeks after it are included.
func TestVelocity(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task
		now   string
		want  float64
		ok    bool
	}{
		{"no stamps anywhere", []task{{title: "a", completed: true}}, "Jun 10 2026", 0, false},
		{
			"four tasks in the one week so far",
			[]task{dated(t, "a", "Jun 1 2026"), dated(t, "b", "Jun 2 2026"), dated(t, "c", "Jun 3 2026"), dated(t, "d", "Jun 4 2026")},
			"Jun 5 2026", 4, true,
		},
		{
			"an idle second week halves it",
			[]task{dated(t, "a", "Jun 1 2026"), dated(t, "b", "Jun 2 2026"), dated(t, "c", "Jun 3 2026"), dated(t, "d", "Jun 4 2026")},
			"Jun 10 2026", 2, true,
		},
		{
			"unstamped tasks are ignored on both sides",
			[]task{dated(t, "a", "Jun 1 2026"), {title: "old", completed: true}, {title: "open"}},
			"Jun 1 2026", 1, true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, mustDate(t, tt.now))()
			p := project{items: []milestone{{tasks: tt.tasks}}}
			got, ok := p.velocity()
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Errorf("velocity = %v, want %v", got, tt.want)
			}
		})
	}
}

// Milestones are measured together: the earliest stamp in the whole project
// sets the start of the window.
func TestVelocitySpansMilestones(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 10 2026"))()
	p := project{items: []milestone{
		{tasks: []task{dated(t, "a", "Jun 1 2026")}},
		{tasks: []task{dated(t, "b", "Jun 9 2026"), dated(t, "c", "Jun 10 2026")}},
	}}
	got, ok := p.velocity()
	if !ok {
		t.Fatal("want data")
	}
	if got != 1.5 { // 3 tasks over 2 weeks
		t.Errorf("velocity = %v, want 1.5", got)
	}
}

// now() is local and file stamps parse as UTC. A task stamped on a Monday has
// to land in that Monday's week even when the two differ by most of a day.
func TestTasksCompletedInWeekIgnoresZoneOffset(t *testing.T) {
	for _, zone := range []string{"America/Los_Angeles", "Pacific/Kiritimati", "UTC"} {
		t.Run(zone, func(t *testing.T) {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Skipf("zone %s unavailable", zone)
			}
			m := milestone{tasks: []task{
				dated(t, "monday", "Jun 8 2026"), // UTC midnight, as parsed from a file
				dated(t, "sunday", "Jun 14 2026"),
				dated(t, "week before", "Jun 7 2026"),
			}}
			// mid-morning on the Wednesday of that same week, locally
			when := time.Date(2026, 6, 10, 9, 0, 0, 0, loc)
			if got := m.tasksCompletedInWeek(when); got != 2 {
				t.Errorf("got %d, want 2", got)
			}
		})
	}
}
