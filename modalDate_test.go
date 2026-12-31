package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// @region test:modal:date -- DATE MODAL STEPPING + COMMIT

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// drives the modal through a key sequence, returning what is left of it and
// the message its last keypress emitted, if any.
func driveDateModal(t *testing.T, m *dateModal, keys ...string) (modal, tea.Msg) {
	t.Helper()
	var cur modal = m
	var out tea.Msg
	for _, k := range keys {
		var msg tea.Msg = keyRunes(k)
		switch k {
		case "left", "right", "up", "down", "enter", "esc":
			msg = tea.KeyMsg{Type: map[string]tea.KeyType{
				"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp,
				"down": tea.KeyDown, "enter": tea.KeyEnter, "esc": tea.KeyEsc,
			}[k]}
		}
		var cmd tea.Cmd
		cur, cmd = modalUpdate(cur, msg)
		out = nil
		if cmd != nil {
			out = cmd()
		}
		if cur == nil {
			break
		}
	}
	return cur, out
}

func TestDaysInMonth(t *testing.T) {
	tests := []struct {
		y    int
		m    time.Month
		want int
	}{
		{2026, time.January, 31},
		{2026, time.February, 28},
		{2028, time.February, 29}, // leap
		{2000, time.February, 29}, // leap century
		{1900, time.February, 28}, // non-leap century
		{2026, time.April, 30},
		{2026, time.December, 31},
	}
	for _, tt := range tests {
		if got := daysInMonth(tt.y, tt.m); got != tt.want {
			t.Errorf("daysInMonth(%d, %v) = %d, want %d", tt.y, tt.m, got, tt.want)
		}
	}
}

func TestDateModalStep(t *testing.T) {
	tests := []struct {
		name  string
		start time.Time
		seg   dateSegment
		delta int
		want  time.Time
	}{
		{"month up", date(2026, time.July, 4), segMonth, 1, date(2026, time.August, 4)},
		{"month down", date(2026, time.July, 4), segMonth, -1, date(2026, time.June, 4)},
		{"month wraps december to january, year held", date(2026, time.December, 4), segMonth, 1, date(2026, time.January, 4)},
		{"month wraps january to december, year held", date(2026, time.January, 4), segMonth, -1, date(2026, time.December, 4)},
		{"jan 31 to february clamps to the 28th", date(2026, time.January, 31), segMonth, 1, date(2026, time.February, 28)},
		{"jan 31 to february clamps to the 29th in a leap year", date(2028, time.January, 31), segMonth, 1, date(2028, time.February, 29)},
		{"may 31 down to april clamps to the 30th", date(2026, time.May, 31), segMonth, -1, date(2026, time.April, 30)},
		{"day up", date(2026, time.July, 4), segDay, 1, date(2026, time.July, 5)},
		{"day down", date(2026, time.July, 4), segDay, -1, date(2026, time.July, 3)},
		{"day wraps within its own month", date(2026, time.July, 31), segDay, 1, date(2026, time.July, 1)},
		{"day wraps backwards to the month's last", date(2026, time.July, 1), segDay, -1, date(2026, time.July, 31)},
		{"day wrap respects a short month", date(2026, time.February, 28), segDay, 1, date(2026, time.February, 1)},
		{"year up", date(2026, time.July, 4), segYear, 1, date(2027, time.July, 4)},
		{"year down", date(2026, time.July, 4), segYear, -1, date(2025, time.July, 4)},
		{"leap day stepping off a leap year clamps", date(2028, time.February, 29), segYear, 1, date(2029, time.February, 28)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newDateModal("T", tt.start, true)
			m.seg = tt.seg
			m.step(tt.delta)
			if got := m.date(); !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got.Format(dateFormat), tt.want.Format(dateFormat))
			}
		})
	}
}

func TestDateModalSegmentClamping(t *testing.T) {
	m := newDateModal("T", date(2026, time.July, 4), true)
	if m.seg != segMonth {
		t.Fatalf("opening segment = %v, want segMonth", m.seg)
	}

	driveDateModal(t, m, "left", "left")
	if m.seg != segMonth {
		t.Errorf("after two lefts seg = %v, want segMonth", m.seg)
	}

	driveDateModal(t, m, "right", "right", "right", "right")
	if m.seg != segYear {
		t.Errorf("after four rights seg = %v, want segYear", m.seg)
	}

	driveDateModal(t, m, "h")
	if m.seg != segDay {
		t.Errorf("after h seg = %v, want segDay", m.seg)
	}
	driveDateModal(t, m, "l")
	if m.seg != segYear {
		t.Errorf("after l seg = %v, want segYear", m.seg)
	}
}

func TestDateModalCommit(t *testing.T) {
	t.Run("enter emits the date and closes", func(t *testing.T) {
		m := newDateModal("T", date(2026, time.July, 4), true)
		left, msg := driveDateModal(t, m, "enter")
		if left != nil {
			t.Errorf("modal = %v, want nil", left)
		}
		got, ok := msg.(dateChosenMsg)
		if !ok {
			t.Fatalf("msg = %#v, want dateChosenMsg", msg)
		}
		if got.cleared {
			t.Error("cleared = true, want false")
		}
		if !got.date.Equal(date(2026, time.July, 4)) {
			t.Errorf("date = %v, want Jul 4 2026", got.date)
		}
	})

	t.Run("enter carries the edited date", func(t *testing.T) {
		m := newDateModal("T", date(2026, time.July, 4), true)
		left, msg := driveDateModal(t, m, "up", "right", "up", "up", "enter")
		if left != nil {
			t.Errorf("modal = %v, want nil", left)
		}
		got := msg.(dateChosenMsg)
		if !got.date.Equal(date(2026, time.August, 6)) {
			t.Errorf("date = %v, want Aug 6 2026", got.date.Format(dateFormat))
		}
	})

	t.Run("x clears and closes", func(t *testing.T) {
		m := newDateModal("T", date(2026, time.July, 4), true)
		left, msg := driveDateModal(t, m, "x")
		if left != nil {
			t.Errorf("modal = %v, want nil", left)
		}
		got, ok := msg.(dateChosenMsg)
		if !ok {
			t.Fatalf("msg = %#v, want dateChosenMsg", msg)
		}
		if !got.cleared {
			t.Error("cleared = false, want true")
		}
	})

	t.Run("x does nothing when clearing is not allowed", func(t *testing.T) {
		m := newDateModal("T", date(2026, time.July, 4), false)
		left, msg := driveDateModal(t, m, "x")
		if left == nil {
			t.Error("modal closed, want it left open")
		}
		if msg != nil {
			t.Errorf("msg = %#v, want nil", msg)
		}
	})

	t.Run("esc closes without emitting", func(t *testing.T) {
		m := newDateModal("T", date(2026, time.July, 4), true)
		left, msg := driveDateModal(t, m, "esc")
		if left != nil {
			t.Errorf("modal = %v, want nil", left)
		}
		if msg != nil {
			t.Errorf("msg = %#v, want nil", msg)
		}
	})
}

func TestDateModalView(t *testing.T) {
	m := newDateModal("MILESTONE TARGET", date(2026, time.July, 4), true)
	v := m.View()
	for _, want := range []string{"MILESTONE TARGET", "Sat", "July", "4", "2026", "enter save", "esc cancel", "x clear"} {
		if !strings.Contains(v, want) {
			t.Errorf("view is missing %q", want)
		}
	}

	noClear := newDateModal("T", date(2026, time.July, 4), false)
	if strings.Contains(noClear.View(), "x clear") {
		t.Error("view offers x clear when clearing is not allowed")
	}
}

func TestDateModalWeekdayTracksTheDate(t *testing.T) {
	m := newDateModal("T", date(2026, time.July, 4), true) // Saturday
	if !strings.Contains(m.View(), "Sat") {
		t.Fatal("view is missing Sat")
	}
	m.seg = segDay
	m.step(1) // Jul 5 2026 is a Sunday
	if !strings.Contains(m.View(), "Sun") {
		t.Error("weekday did not follow the day")
	}
}

func TestNoModalTrapsTheInterrupt(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, date(2026, time.July, 4))()

	p := &project{startDate: date(2026, time.June, 1), items: []milestone{
		{title: "A", duration: 1, target: date(2026, time.July, 4)},
	}}

	mods := map[string]modal{
		"date":     newDateModal("T", date(2026, time.July, 4), true),
		"settings": newSettingsModal(p),
		"help":     newPlannerHelpModal(timelineWeeks),
		"summary":  newTargetSummaryModal(p),
	}
	for name, m := range mods {
		t.Run(name, func(t *testing.T) {
			left, cmd := modalUpdate(m, tea.KeyMsg{Type: tea.KeyCtrlC})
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
	}
}
