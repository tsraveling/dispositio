package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	limit := m.modalWidth() + 2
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

func TestTruncateCellCountsColumnsNotRunes(t *testing.T) {
	// Each of these glyphs is one rune but two display columns, so a
	// rune-count cut would let the cell render twice as wide as asked.
	wide := "東京都千代田区"
	for _, width := range []int{4, 6, 8, 10} {
		got := truncateCell(wide, width)
		if w := lipgloss.Width(got); w > width {
			t.Errorf("truncateCell(%q, %d) = %q, %d columns wide", wide, width, got, w)
		}
	}
	if got := truncateCell("東京", 10); got != "東京" {
		t.Errorf("a cell that already fits was cut: %q", got)
	}
}

func TestTargetSummaryAlignsWideTitles(t *testing.T) {
	// 60 columns leaves a title column of 32, which a 20-glyph wide title
	// overruns at 40 columns while counting only 20 runes.
	withWidth(t, 60)
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "東京都千代田区丸の内一丁目九番地五号", duration: 1, target: date(2026, time.July, 1)},
		milestone{title: "plain ascii title", duration: 1, target: date(2026, time.July, 2)},
	)
	v := plain(newTargetSummaryModal(p).View())

	// Both status cells must begin in the same display column, counted in
	// columns rather than bytes.
	var cols []int
	for _, l := range strings.Split(v, "\n") {
		for _, want := range []string{"16d", "17d"} {
			if i := strings.Index(l, want); i >= 0 {
				cols = append(cols, lipgloss.Width(l[:i]))
			}
		}
	}
	if len(cols) != 2 {
		t.Fatalf("got %d status cells, want 2:\n%s", len(cols), v)
	}
	if cols[0] != cols[1] {
		t.Errorf("status columns start at %d and %d:\n%s", cols[0], cols[1], v)
	}
	if !strings.Contains(v, "…") {
		t.Errorf("the wide title was not truncated:\n%s", v)
	}
}

func TestTargetSummaryFollowsAResize(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "A milestone", duration: 1, target: date(2026, time.July, 1)},
	)
	withWidth(t, 120)
	m := newTargetSummaryModal(p)
	wide := m.modalWidth()

	withWidth(t, 50)
	if narrow := m.modalWidth(); narrow >= wide {
		t.Errorf("width stayed at %d after the terminal shrank to 50", narrow)
	}
	limit := m.modalWidth() + 2
	for _, l := range strings.Split(plain(m.View()), "\n") {
		if w := len([]rune(l)); w > limit {
			t.Errorf("line of %d columns exceeds %d after a resize: %q", w, limit, l)
		}
	}
	// modalView consumes only the offsets out of modalConfig, so asserting on
	// Config().w would prove nothing. The width that matters is the one the
	// rendered box actually takes, checked above.
	withWidth(t, 120)
	if w := lipgloss.Width(m.View()); w != wide+2 {
		t.Errorf("box is %d columns after returning to width 120, want %d", w, wide+2)
	}
}

func TestTargetSummaryFitsANarrowTerminal(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "A milestone", duration: 1, target: date(2026, time.July, 1)},
	)
	// 30 is the floor cfg.updateWW enforces.
	for _, w := range []int{30, 40, 60, 120} {
		withWidth(t, w)
		for _, l := range strings.Split(plain(newTargetSummaryModal(p).View()), "\n") {
			if got := len([]rune(l)); got > w {
				t.Errorf("at terminal width %d a line ran to %d columns: %q", w, got, l)
			}
		}
	}
}

func withSize(t *testing.T, w, h int) {
	t.Helper()
	prev := cfg
	cfg.updateWW(w)
	cfg.updateWH(h)
	t.Cleanup(func() { cfg = prev })
}

func TestTargetSummaryFitsTheScreenHeight(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	var items []milestone
	for i := range 40 {
		items = append(items, milestone{
			title:    fmt.Sprintf("milestone %d", i),
			duration: 1,
			target:   date(2026, time.July, 1).AddDate(0, 0, i),
		})
	}
	p := targetProject(timelineNone, items...)

	for _, h := range []int{10, 16, 24, 40, 60} {
		withSize(t, 120, h)
		m := newTargetSummaryModal(p)
		v := plain(m.View())
		lines := strings.Split(v, "\n")

		if len(lines) > h {
			t.Errorf("at terminal height %d the box is %d lines", h, len(lines))
		}
		// Cropping by the compositor would eat these, so their presence is the
		// proof the box fits.
		if !strings.Contains(v, "TARGET SUMMARY") {
			t.Errorf("at height %d the title was lost:\n%s", h, v)
		}
		if !strings.Contains(v, "any key to close") {
			t.Errorf("at height %d the hint was lost:\n%s", h, v)
		}
		if !strings.HasPrefix(lines[0], "╭") || !strings.HasPrefix(lines[len(lines)-1], "╰") {
			t.Errorf("at height %d the border was lost:\n%s", h, v)
		}
	}
}

func TestTargetSummaryCountsTheRowsItDropped(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	var items []milestone
	for i := range 30 {
		items = append(items, milestone{
			title:    fmt.Sprintf("milestone %d", i),
			duration: 1,
			target:   date(2026, time.July, 1).AddDate(0, 0, i),
		})
	}
	p := targetProject(timelineNone, items...)

	withSize(t, 120, 20)
	m := newTargetSummaryModal(p)
	v := plain(m.View())

	shown := 0
	for i := range 30 {
		if strings.Contains(v, fmt.Sprintf("milestone %d ", i)) || strings.Contains(v, fmt.Sprintf("milestone %d\n", i)) {
			shown++
		}
	}
	if shown == 0 || shown == 30 {
		t.Fatalf("got %d of 30 rows on a 20-row terminal:\n%s", shown, v)
	}
	if !strings.Contains(v, fmt.Sprintf("+%d more", 30-shown)) {
		t.Errorf("the dropped rows were not counted (showed %d):\n%s", shown, v)
	}
}

func TestTargetSummaryShowsEveryRowWhenItFits(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	p := targetProject(timelineNone,
		milestone{title: "alpha", duration: 1, target: date(2026, time.July, 1)},
		milestone{title: "beta", duration: 1, target: date(2026, time.July, 2)},
		milestone{title: "gamma", duration: 1, target: date(2026, time.July, 3)},
	)
	withSize(t, 120, 40)
	v := plain(newTargetSummaryModal(p).View())

	for _, want := range []string{"alpha", "beta", "gamma"} {
		if !strings.Contains(v, want) {
			t.Errorf("row %q is missing:\n%s", want, v)
		}
	}
	if strings.Contains(v, "more") {
		t.Errorf("a list that fits reported dropped rows:\n%s", v)
	}
}

func TestTargetSummaryConfigHeightMatchesTheBox(t *testing.T) {
	defer stubNow(t, date(2026, time.June, 15))()

	var many []milestone
	for i := range 30 {
		many = append(many, milestone{
			title:    fmt.Sprintf("milestone %d", i),
			duration: 1,
			target:   date(2026, time.July, 1).AddDate(0, 0, i),
		})
	}

	cases := []struct {
		name  string
		items []milestone
	}{
		{"no targets", []milestone{{title: "A", duration: 1}}},
		{"one target", []milestone{{title: "A", duration: 1, target: date(2026, time.July, 1)}}},
		{"more targets than the screen holds", many},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withSize(t, 120, 24)
			m := newTargetSummaryModal(targetProject(timelineNone, tc.items...))
			got := len(strings.Split(plain(m.View()), "\n"))
			if h := m.Config().h; h != got {
				t.Errorf("Config().h = %d, the box renders %d lines", h, got)
			}
		})
	}
}
