package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// @region test:modal:targets -- TARGET SUMMARY MODAL

func TestTargetSummaryEmpty(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineWeeks, milestone{title: "A", duration: 2})
	m := newTargetSummaryModal(p)
	if len(m.rows) != 0 {
		t.Fatalf("got %d rows, want 0", len(m.rows))
	}
	v := plain(m.View())
	if !strings.Contains(v, "No targets set.") {
		t.Errorf("view is missing the empty state:\n%s", v)
	}
	if !strings.Contains(v, "TARGET SUMMARY") {
		t.Errorf("view is missing its title:\n%s", v)
	}
}

func TestTargetSummarySortsByDate(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "late", duration: 1, target: date(2026, time.September, 1)},
		milestone{title: "untargeted", duration: 1},
		milestone{title: "early", duration: 1, target: date(2026, time.July, 1)},
		milestone{title: "middle", duration: 1, target: date(2026, time.August, 1)},
	)
	m := newTargetSummaryModal(p)

	var got []string
	for _, r := range m.rows {
		got = append(got, r.title)
	}
	want := []string{"early", "middle", "late"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestTargetSummaryKeepsPlanOrderOnATie(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	same := date(2026, time.July, 1)
	p := targetProject(timelineNone,
		milestone{title: "first", duration: 1, target: same},
		milestone{title: "second", duration: 1, target: same},
	)
	m := newTargetSummaryModal(p)
	if m.rows[0].title != "first" || m.rows[1].title != "second" {
		t.Errorf("order = %q, %q; want first, second", m.rows[0].title, m.rows[1].title)
	}
}

func TestTargetSummaryIncludesFinishedMilestones(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{
			title: "done", duration: 1,
			finished: date(2026, time.June, 1),
			target:   date(2026, time.June, 10),
		},
	)
	m := newTargetSummaryModal(p)
	if len(m.rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(m.rows))
	}
	if !strings.Contains(plain(m.View()), checkmark) {
		t.Errorf("finished milestone lost its checkmark:\n%s", plain(m.View()))
	}
}

func TestTargetSummaryRowLayout(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "Build it", duration: 1, target: date(2026, time.July, 5)},
	)
	v := plain(newTargetSummaryModal(p).View())

	var row string
	for _, l := range strings.Split(v, "\n") {
		if strings.Contains(l, "Build it") {
			row = l
			break
		}
	}
	if row == "" {
		t.Fatalf("no row for the milestone:\n%s", v)
	}
	di, ti, si := strings.Index(row, "7.5"), strings.Index(row, "Build it"), strings.Index(row, "20d")
	if di < 0 || ti < 0 || si < 0 {
		t.Fatalf("row is missing a cell: %q", row)
	}
	if !(di < ti && ti < si) {
		t.Errorf("columns out of order in %q", row)
	}
}

func TestTruncateCell(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"short", 10, "short"},
		{"exactly ten", 11, "exactly ten"},
		{"truncate me please", 10, "truncate …"},
		{"abc", 1, "…"},
		{"abc", 0, ""},
		{"abc", -1, ""},
		{"ünïcödé title", 6, "ünïcö…"},
	}
	for _, tt := range tests {
		if got := truncateCell(tt.in, tt.width); got != tt.want {
			t.Errorf("truncateCell(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func TestTargetSummaryTruncatesLongTitles(t *testing.T) {
	withWidth(t, 60)
	defer stubNow(t, date(2026, time.June, 15))()

	long := strings.Repeat("very ", 20) + "long title"
	p := targetProject(timelineNone,
		milestone{title: long, duration: 1, target: date(2026, time.July, 5)},
	)
	v := plain(newTargetSummaryModal(p).View())
	if !strings.Contains(v, "…") {
		t.Errorf("long title was not truncated:\n%s", v)
	}
	for _, l := range strings.Split(v, "\n") {
		if w := len([]rune(l)); w > 60 {
			t.Errorf("line of %d columns exceeds the modal width: %q", w, l)
		}
	}
}

func TestTargetSummaryKeys(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "A", duration: 1, target: date(2026, time.July, 5)},
	)

	t.Run("q quits", func(t *testing.T) {
		left, cmd := modalUpdate(newTargetSummaryModal(p), keyRunes("q"))
		if left != nil {
			t.Errorf("modal = %v, want nil", left)
		}
		if cmd == nil {
			t.Fatal("cmd = nil, want tea.Quit")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("msg = %#v, want tea.QuitMsg", cmd())
		}
	})

	t.Run("any other key closes without quitting", func(t *testing.T) {
		for _, k := range []tea.KeyMsg{keyRunes("j"), keyRunes("t"), {Type: tea.KeyEnter}, {Type: tea.KeyEsc}} {
			left, cmd := modalUpdate(newTargetSummaryModal(p), k)
			if left != nil {
				t.Errorf("%v: modal = %v, want nil", k, left)
			}
			if cmd != nil {
				t.Errorf("%v: cmd = %v, want nil", k, cmd())
			}
		}
	})

	t.Run("non-key messages leave it open", func(t *testing.T) {
		left, _ := modalUpdate(newTargetSummaryModal(p), tea.WindowSizeMsg{Width: 80, Height: 24})
		if left == nil {
			t.Error("modal closed on a window resize")
		}
	})
}

func TestTargetSummaryClipsRatherThanWraps(t *testing.T) {
	withWidth(t, 50)
	defer stubNow(t, date(2026, time.June, 15))()

	// Velocity status cells are the widest the app produces, so a narrow
	// modal cannot hold date, title and status at once.
	p := targetProject(timelineVelocity,
		milestone{title: "done", duration: 3, finished: date(2026, time.June, 5)},
		milestone{title: "a long milestone title", duration: 2, target: date(2027, time.February, 1)},
	)
	m := newTargetSummaryModal(p)
	v := plain(m.View())

	// The rounded border adds a column either side of the modal's own width.
	limit := m.width + 2
	for _, l := range strings.Split(v, "\n") {
		if w := len([]rune(l)); w > limit {
			t.Errorf("line of %d columns exceeds the modal width %d: %q", w, limit, l)
		}
	}
	// One row in, one row out: nothing wrapped onto a line of its own.
	rows := 0
	for _, l := range strings.Split(v, "\n") {
		if strings.Contains(l, "2.1.27") {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("got %d lines carrying the date, want 1:\n%s", rows, v)
	}
	if strings.Contains(v, "│ 0.3") || strings.Contains(v, "\n0.3") {
		t.Errorf("a status wrapped onto its own line:\n%s", v)
	}
}
