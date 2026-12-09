package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSplitCompletionDate(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		wantTitle string
		wantDate  string // "" means none
	}{
		{"a stamped title", "do the thing [06.02.26]", "do the thing", "Jun 2 2026"},
		{"no stamp", "do the thing", "do the thing", ""},
		{"a bracket mid-title is left alone", "do [06.02.26] the thing", "do [06.02.26] the thing", ""},
		{"non-numeric brackets are left alone", "do the thing [ab.cd.ef]", "do the thing [ab.cd.ef]", ""},
		{"a four-digit year is not the stamp format", "do the thing [06.02.2026]", "do the thing [06.02.2026]", ""},
		{"an impossible date is left alone", "do the thing [13.45.26]", "do the thing [13.45.26]", ""},
		{"extra space before the stamp", "do the thing   [06.02.26]", "do the thing", "Jun 2 2026"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, on := splitCompletionDate(tt.in)
			if title != tt.wantTitle {
				t.Errorf("title = %q, want %q", title, tt.wantTitle)
			}
			if tt.wantDate == "" {
				if !on.IsZero() {
					t.Errorf("date = %v, want none", on)
				}
			} else if !on.Equal(mustDate(t, tt.wantDate)) {
				t.Errorf("date = %v, want %s", on, tt.wantDate)
			}
		})
	}
}

func TestFormatCompletionDateRoundTrips(t *testing.T) {
	for _, d := range []string{"Jan 1 2026", "Jun 2 2026", "Dec 25 2026", "Oct 9 2027"} {
		stamped := "task" + formatCompletionDate(mustDate(t, d))
		title, on := splitCompletionDate(stamped)
		if title != "task" || !on.Equal(mustDate(t, d)) {
			t.Errorf("%s: round trip gave %q, %v", d, title, on)
		}
	}
}

// Only a completed item carries a stamp into the file, so unchecking a task
// drops the date.
func TestStampedTitle(t *testing.T) {
	d := mustDate(t, "Jun 2 2026")
	if got := stampedTitle("a", true, d); got != "a [06.02.26]" {
		t.Errorf("completed: got %q", got)
	}
	if got := stampedTitle("a", false, d); got != "a" {
		t.Errorf("not completed: got %q", got)
	}
	// single digits pad out, so stamps all share one width
	if got := stampedTitle("a", true, mustDate(t, "Jan 5 2027")); got != "a [01.05.27]" {
		t.Errorf("padding: got %q", got)
	}
}

func TestParseStripsStampsIntoFields(t *testing.T) {
	src := "# M\n\n- [x] done [06.02.26]\n  - [x] sub done [06.03.26]\n  - [ ] sub open\n- [ ] open [12.25.26]\n"
	var p project
	parseProject(src, &p)

	tasks := p.items[0].tasks
	if tasks[0].title != "done" || !tasks[0].completedOn.Equal(mustDate(t, "Jun 2 2026")) {
		t.Errorf("task: %q %v", tasks[0].title, tasks[0].completedOn)
	}
	if tasks[0].subtasks[0].title != "sub done" || !tasks[0].subtasks[0].completedOn.Equal(mustDate(t, "Jun 3 2026")) {
		t.Errorf("subtask: %q %v", tasks[0].subtasks[0].title, tasks[0].subtasks[0].completedOn)
	}
	if !tasks[0].subtasks[1].completedOn.IsZero() {
		t.Error("an open subtask must carry no date")
	}
	// an open task keeps its brackets as plain text
	if tasks[1].title != "open [12.25.26]" || !tasks[1].completedOn.IsZero() {
		t.Errorf("open task: %q %v", tasks[1].title, tasks[1].completedOn)
	}
}

// Checking a task stamps it; unchecking clears it.
func TestToggleStampsAndClears(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 2 2026"))()
	it := &milestone{title: "M", duration: 1, tasks: []task{{title: "a"}}}
	d := newDetail(t, it)
	d.taskCursor, d.subCursor = 0, -1

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	if !it.tasks[0].completed || !it.tasks[0].completedOn.Equal(mustDate(t, "Jun 2 2026")) {
		t.Fatalf("after check: %+v", it.tasks[0])
	}

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	if it.tasks[0].completed || !it.tasks[0].completedOn.IsZero() {
		t.Fatalf("after uncheck: %+v", it.tasks[0])
	}
}

func TestToggleStampsSubtask(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 2 2026"))()
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "a", open: true, subtasks: []subtask{{title: "s"}}},
	}}
	d := newDetail(t, it)
	d.taskCursor, d.subCursor = 0, 0

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	if !it.tasks[0].subtasks[0].completedOn.Equal(mustDate(t, "Jun 2 2026")) {
		t.Fatalf("after check: %+v", it.tasks[0].subtasks[0])
	}

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	if !it.tasks[0].subtasks[0].completedOn.IsZero() {
		t.Fatalf("after uncheck: %+v", it.tasks[0].subtasks[0])
	}
}

// Sweeping a parent complete stamps it and every subtask it closes, leaving
// dates already recorded alone.
func TestConfirmCompleteSubtasksStamps(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 5 2026"))()
	earlier := mustDate(t, "Jun 2 2026")
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "a", subtasks: []subtask{
			{title: "already", completed: true, completedOn: earlier},
			{title: "open"},
		}},
	}}
	d := newDetail(t, it)
	d.taskCursor, d.subCursor = 0, -1
	d.confirm = newConfirm(confirmCompleteSubtasks, "")
	d.applyConfirm()

	if !it.tasks[0].completedOn.Equal(mustDate(t, "Jun 5 2026")) {
		t.Errorf("parent: %v", it.tasks[0].completedOn)
	}
	if !it.tasks[0].subtasks[0].completedOn.Equal(earlier) {
		t.Errorf("an already-stamped subtask must keep its date: %v", it.tasks[0].subtasks[0].completedOn)
	}
	if !it.tasks[0].subtasks[1].completedOn.Equal(mustDate(t, "Jun 5 2026")) {
		t.Errorf("newly closed subtask: %v", it.tasks[0].subtasks[1].completedOn)
	}
}

// Promoting and demoting carry the stamp, so a subtask finished last week
// keeps its date when it becomes a task.
func TestPromoteDemoteCarryStamp(t *testing.T) {
	on := mustDate(t, "Jun 2 2026")
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "parent", open: true, subtasks: []subtask{{title: "s", completed: true, completedOn: on}}},
	}}
	d := newDetail(t, it)
	d.taskCursor, d.subCursor = 0, 0

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("H")})
	if len(it.tasks) != 2 || !it.tasks[1].completedOn.Equal(on) {
		t.Fatalf("after promote: %+v", it.tasks)
	}

	d.taskCursor, d.subCursor = 1, -1
	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	if len(it.tasks) != 1 || !it.tasks[0].subtasks[0].completedOn.Equal(on) {
		t.Fatalf("after demote: %+v", it.tasks)
	}
}

// The stamp is rendered, but never inside the edit field, so editing a task
// cannot touch its date.
func TestStampHiddenWhileEditing(t *testing.T) {
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "a", completed: true, completedOn: mustDate(t, "Jun 2 2026")},
	}}
	d := newDetail(t, it)
	d.taskCursor, d.subCursor = 0, -1

	if out := plain(getBody(it, &d, 80, 40, d.ctx)); !strings.Contains(out, "a [06.02.26]") {
		t.Errorf("stamp missing from the row:\n%s", out)
	}

	d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	if got := d.input.Value(); got != "a" {
		t.Errorf("edit field holds %q, want the bare title", got)
	}
	if out := plain(getBody(it, &d, 80, 40, d.ctx)); strings.Contains(out, "[06.02.26]") {
		t.Errorf("stamp shown while editing:\n%s", out)
	}

	// saving the edit leaves the date untouched
	d.setCurTitle("a renamed")
	d.mode = detailNormal
	if !it.tasks[0].completedOn.Equal(mustDate(t, "Jun 2 2026")) {
		t.Errorf("date lost on edit: %v", it.tasks[0].completedOn)
	}
	if out := plain(getBody(it, &d, 80, 40, d.ctx)); !strings.Contains(out, "a renamed [06.02.26]") {
		t.Errorf("stamp missing after rename:\n%s", out)
	}
}

// The whole path: check a task, save, reload, and the date is on disk and
// countable. Unchecking takes it back off.
func TestStampSurvivesSaveAndReload(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 2 2026"))()
	fp := filepath.Join(t.TempDir(), "ROADMAP.md")
	src := "```\nProject Name: E2E\nProject Start: Jun 1 2026\n```\n\n# M (2)\n\n- [ ] alpha\n- [ ] beta\n"
	if err := writeFile(fp, src); err != nil {
		t.Fatal(err)
	}

	check := func(p *project) {
		t.Helper()
		d := makeDetailViewModel(&p.items[0], 80, detailContext{itemStart: p.itemStartDate(0), timeline: p.timeline})
		d.taskCursor, d.subCursor = 0, -1
		d, _ = d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
		if err := p.save(); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		b, err := os.ReadFile(fp)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	p, err := loadProject(fp)
	if err != nil {
		t.Fatal(err)
	}
	check(p)

	if !strings.Contains(read(), "- [x] alpha [06.02.26]") {
		t.Fatalf("stamp missing on disk:\n%s", read())
	}

	reloaded, err := loadProject(fp)
	if err != nil {
		t.Fatal(err)
	}
	if n := reloaded.tasksCompletedInWeek(now()); n != 1 {
		t.Errorf("reloaded week count = %d, want 1", n)
	}
	if v, ok := reloaded.velocity(); !ok || v != 1 {
		t.Errorf("reloaded velocity = %v (%v), want 1", v, ok)
	}

	check(reloaded) // toggles it back off
	if strings.Contains(read(), "06.02.26") {
		t.Errorf("stamp survived an uncheck:\n%s", read())
	}
}

// The milestone-completion prompt renders below the task list and leaves the
// cursor row intact, so it must not blank that row's date. The delete and
// sweep prompts do replace the row, so there the date goes.
func TestStampVisibilityPerConfirmKind(t *testing.T) {
	it := &milestone{title: "M", duration: 1, tasks: []task{
		{title: "a", completed: true, completedOn: mustDate(t, "Jun 2 2026")},
	}}
	tests := []struct {
		kind    confirmKind
		visible bool
	}{
		{confirmToggleCompletion, true},
		{confirmDeleteItem, false},
		{confirmCompleteSubtasks, false},
	}
	for _, tt := range tests {
		d := newDetail(t, it)
		d.taskCursor, d.subCursor = 0, -1
		d.confirm = newConfirm(tt.kind, "Prompt?")
		d.mode = detailConfirming

		out := plain(getBody(it, &d, 80, 40, d.ctx))
		if got := strings.Contains(out, "[06.02.26]"); got != tt.visible {
			t.Errorf("confirm kind %v: stamp visible = %v, want %v, in:\n%s", tt.kind, got, tt.visible, out)
		}
	}
}

// A file written on Windows arrives with CRLF. The CR must not ride along in
// titles, or stamps go unrecognised and the first check-off writes a CR into
// the middle of a line.
func TestParseHandlesCRLF(t *testing.T) {
	src := "```\r\nProject Name: CRLF\r\n```\r\n\r\n# M (2)\r\n\r\n- [x] done [06.02.26]\r\n  - [x] sub [06.03.26]\r\n- [ ] open\r\n"
	var p project
	parseProject(src, &p)

	if p.name != "CRLF" {
		t.Errorf("name = %q", p.name)
	}
	tasks := p.items[0].tasks
	if tasks[0].title != "done" || !tasks[0].completedOn.Equal(mustDate(t, "Jun 2 2026")) {
		t.Errorf("task = %q, %v", tasks[0].title, tasks[0].completedOn)
	}
	if tasks[0].subtasks[0].title != "sub" || tasks[0].subtasks[0].completedOn.IsZero() {
		t.Errorf("subtask = %q, %v", tasks[0].subtasks[0].title, tasks[0].subtasks[0].completedOn)
	}
	if tasks[1].title != "open" {
		t.Errorf("open task = %q", tasks[1].title)
	}
	if out := renderProject(p); strings.Contains(out, "\r") {
		t.Errorf("a CR survived into the output:\n%q", out)
	}
}

// Documents a known sharp edge rather than asserting it is right: a task that
// was already complete and already ended in a date-shaped bracket is read as a
// stamp, because nothing distinguishes a stamp this app wrote from a note a
// person typed. Unchecking it then drops that text from the file.
func TestCompletedTaskWithBracketedNoteIsReadAsAStamp(t *testing.T) {
	var p project
	parseProject("# M\n\n- [x] ship v1 [12.25.26]\n", &p)

	tk := p.items[0].tasks[0]
	if tk.title != "ship v1" || !tk.completedOn.Equal(mustDate(t, "Dec 25 2026")) {
		t.Fatalf("got %q, %v", tk.title, tk.completedOn)
	}

	// checked, it round-trips unchanged
	if out := renderProject(p); !strings.Contains(out, "- [x] ship v1 [12.25.26]") {
		t.Errorf("round trip changed a checked task:\n%s", out)
	}

	// unchecked, the bracket text does not come back
	p.items[0].tasks[0].completed = false
	p.items[0].tasks[0].completedOn = mustDate(t, "Jan 1 0001")
	if out := renderProject(p); strings.Contains(out, "12.25.26") {
		t.Errorf("unexpected: the note survived an uncheck:\n%s", out)
	}
}
