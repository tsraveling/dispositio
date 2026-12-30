package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// @region modal:date -- REUSABLE DATE ENTRY MODAL

// emitted when the user commits; cleared means the date was removed rather
// than set. Esc is handled by modalUpdate and emits nothing.
type dateChosenMsg struct {
	date    time.Time
	cleared bool
}

type dateSegment int

const (
	segMonth dateSegment = iota
	segDay
	segYear
	segCount
)

// Year, month and day are held as ints rather than a time.Time: time.Date
// normalises an overflow, so stepping Jan 31 to February would silently become
// March 3 instead of clamping to the end of the month.
type dateModal struct {
	title      string
	year       int
	month      time.Month
	day        int
	seg        dateSegment
	allowClear bool
}

func newDateModal(title string, d time.Time, allowClear bool) *dateModal {
	y, mo, dy := d.Date()
	return &dateModal{title: title, year: y, month: mo, day: dy, allowClear: allowClear}
}

// days in the given month, via the zeroth day of the month after it.
func daysInMonth(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func (m *dateModal) date() time.Time {
	return time.Date(m.year, m.month, m.day, 0, 0, 0, 0, time.UTC)
}

// pulls the day back onto the month after month or year has moved, so Jan 31
// becomes Feb 28 rather than spilling into March.
func (m *dateModal) clampDay() {
	if last := daysInMonth(m.year, m.month); m.day > last {
		m.day = last
	}
}

func (m *dateModal) step(delta int) {
	switch m.seg {
	case segMonth:
		m.month = time.Month((int(m.month)-1+delta+12)%12 + 1)
		m.clampDay()
	case segDay:
		last := daysInMonth(m.year, m.month)
		m.day = (m.day-1+delta+last)%last + 1
	case segYear:
		m.year += delta
		m.clampDay()
	}
}

func (m *dateModal) Config() modalConfig {
	return modalConfig{w: 46, h: 9, xOffset: 0, yOffset: 0}
}

func (m *dateModal) Update(msg tea.Msg) (modal, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "left", "h":
		if m.seg > 0 {
			m.seg--
		}
	case "right", "l":
		if m.seg < segCount-1 {
			m.seg++
		}
	case "up", "k":
		m.step(1)
	case "down", "j":
		m.step(-1)
	case "enter":
		chosen := dateChosenMsg{date: m.date()}
		return nil, func() tea.Msg { return chosen }
	case "x":
		if m.allowClear {
			return nil, func() tea.Msg { return dateChosenMsg{cleared: true} }
		}
	}
	return m, nil
}

// the date line: a dim weekday that tracks the rest, then the three segments
// with the selected one picked out.
func (m *dateModal) dateLine() string {
	seg := func(s dateSegment, text string) string {
		if s == m.seg {
			return highlightedStyle.Render(text)
		}
		return textStyle.Render(text)
	}
	d := m.date()
	return dimStyle.Render(d.Format("Mon")) + textStyle.Render(" ") +
		seg(segMonth, d.Format("January")) + textStyle.Render(" ") +
		seg(segDay, fmt.Sprintf("%d", m.day)) + textStyle.Render(", ") +
		seg(segYear, fmt.Sprintf("%d", m.year))
}

func (m *dateModal) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.title) + "\n\n")
	b.WriteString(m.dateLine() + "\n\n")

	help := "enter save  esc cancel"
	if m.allowClear {
		help += "  x clear"
	}
	b.WriteString(dimStyle.Render(help))

	c := m.Config()
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(primaryColor).
		Padding(1, 2).
		Width(c.w).
		Render(b.String())
}
