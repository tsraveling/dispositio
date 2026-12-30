package main

import (
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// @region ui:styles -- COLORS + SHARED STYLES

const (
	maxWidth     = 120
	maxLogHeight = 25
)

// Good checkmark characters: ✓ ✔ ☑ ▣ ◉ ● ■
const checkmark = "✔"

// marks a milestone carrying a target date
const targetGlyph = "◎"

var (
	primaryColor   = lipgloss.Color("206")
	secondaryColor = lipgloss.Color("174") // light gray
	textColor      = lipgloss.Color("254") // white
	fadeColor      = lipgloss.Color("250") // slightly dimmer white
	highlightColor = lipgloss.Color("226")
	dimColor       = lipgloss.Color("243")     // dim gray
	errorColor     = lipgloss.Color("#cc4444") // medium red
	warningColor   = lipgloss.Color("#ccaa22") // yellow
	logColor       = lipgloss.Color("#888888") // medium gray
	doneColor      = lipgloss.Color("118")     // green
	coolGreenColor = lipgloss.Color("#29a595") // cool blue-green
	targetColor    = lipgloss.Color("#e08a30") // orange

	doneStyle        = lipgloss.NewStyle().Foreground(doneColor).Italic(true)
	dimStyle         = lipgloss.NewStyle().Foreground(dimColor)
	taskStatusStyle  = lipgloss.NewStyle().Foreground(coolGreenColor)
	warningStyle     = lipgloss.NewStyle().Foreground(warningColor)
	fadeStyle        = lipgloss.NewStyle().Foreground(fadeColor)
	primaryStyle     = lipgloss.NewStyle().Foreground(primaryColor)
	highlightedStyle = lipgloss.NewStyle().Foreground(highlightColor).Bold(true)
	titleStyle       = lipgloss.NewStyle().Bold(true).Foreground(primaryColor)
	targetStyle      = lipgloss.NewStyle().Foreground(targetColor)
)

func fmtFullDate(d time.Time) string {
	return d.Format("Mon, Jan 2, 2006")
}

// the compact M.D.YY stamp, matching the planner's week-axis date column
func fmtShortDate(d time.Time) string {
	return d.Format("1.2.06")
}

// a target's compact stamp. The year is dropped while it matches the current
// one, so the common case reads as a day in the months ahead rather than a
// full date.
func fmtTargetDate(d time.Time) string {
	if d.Year() == now().Year() {
		return d.Format("1.2")
	}
	return d.Format("1.2.06")
}

// a target's long stamp, following fmtTargetDate's rule about the year.
func fmtTargetLongDate(d time.Time) string {
	if d.Year() == now().Year() {
		return d.Format("Jan 2")
	}
	return d.Format("Jan 2, 2006")
}

func detailStyle(w, h int, active bool) lipgloss.Style {
	borderColor := dimColor
	if active {
		borderColor = primaryColor
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(1, 2).
		MarginTop(1).
		Width(w - 2).
		// h-5 = terminal height minus the chrome this style adds: border (2),
		// vertical padding (2), and MarginTop (1). Keeps total height == h so
		// the panel doesn't overflow and push the top border off-screen.
		Height(h - 5)
}

func boxWidth(termWidth int) int {
	return min(termWidth, maxWidth)
}

func errorBoxStyle(w int) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(errorColor).
		Foreground(errorColor).
		Padding(1).
		Width(w - 2)
}

func outputBoxStyle(w int, done bool) lipgloss.Style {
	c := logColor
	if done {
		c = primaryColor
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c).
		Foreground(c).
		Padding(1).
		Width(w - 2)
}

func clampLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}
