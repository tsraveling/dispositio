package main

import (
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// @region modal:targets -- TARGET SUMMARY MODAL

const (
	targetSummaryMaxWidth = 80
	targetSummaryGap      = 2  // columns between cells
	targetSummaryDateCol  = 9  // widest fmtTargetDate, e.g. 10.30.27
	targetSummaryMinTitle = 10 // below this the title is not worth printing
)

// one line of the summary: a milestone's target, its name and its status.
type targetRow struct {
	target time.Time
	date   string
	title  string
	status string
}

type targetSummaryModal struct {
	rows  []targetRow
	width int
}

// every milestone carrying a target, earliest first. Finished ones are kept:
// the summary is a record as much as a forecast.
func newTargetSummaryModal(p *project) *targetSummaryModal {
	var rows []targetRow
	for i := range p.items {
		if p.items[i].target.IsZero() {
			continue
		}
		status, _ := p.targetStatus(i)
		rows = append(rows, targetRow{
			target: p.items[i].target,
			date:   fmtTargetDate(p.items[i].target),
			title:  p.items[i].title,
			status: status,
		})
	}
	// Stable, so two milestones sharing a date keep the order the planner
	// shows them in.
	sort.SliceStable(rows, func(a, b int) bool {
		return rows[a].target.Before(rows[b].target)
	})
	return &targetSummaryModal{rows: rows, width: targetSummaryWidth()}
}

func targetSummaryWidth() int {
	return max(30, min(cfg.ww-8, targetSummaryMaxWidth))
}

func (m *targetSummaryModal) Config() modalConfig {
	h := len(m.rows) + 5
	if len(m.rows) == 0 {
		h = 6
	}
	return modalConfig{w: m.width, h: h, xOffset: 0, yOffset: 0}
}

func (m *targetSummaryModal) Update(msg tea.Msg) (modal, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	// The table is view-only, so any key dismisses it. Quitting still wins:
	// q means quit everywhere else in the app.
	switch key.String() {
	case "q", "ctrl+c":
		return nil, tea.Quit
	}
	return nil, nil
}

// cuts a cell to width, marking the cut with an ellipsis.
func truncateCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(r[:width-1]) + "…"
}

// pads a rendered cell out to width, counting display columns rather than
// bytes so a styled status cell still lines up.
func padCell(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

func (m *targetSummaryModal) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("TARGET SUMMARY") + "\n\n")

	if len(m.rows) == 0 {
		b.WriteString(dimStyle.Italic(true).Render("No targets set."))
		return m.frame(b.String())
	}

	// The status column takes what it needs and the title column absorbs the
	// rest, because a milestone name is the one cell that can safely be cut.
	statusCol := 0
	for _, r := range m.rows {
		statusCol = max(statusCol, lipgloss.Width(r.status))
	}
	// Width() is the modal's own width; frame() adds a border and 2 columns of
	// padding either side.
	inner := m.width - 4
	titleCol := inner - targetSummaryDateCol - statusCol - 2*targetSummaryGap
	if titleCol < targetSummaryMinTitle {
		titleCol = targetSummaryMinTitle
	}

	// A wide status cell can still outrun a narrow modal once the title is at
	// its floor. Clip the row rather than let it wrap: a status that runs off
	// the edge costs less than a table whose rows stop lining up.
	clip := lipgloss.NewStyle().MaxWidth(inner)
	gap := strings.Repeat(" ", targetSummaryGap)
	for _, r := range m.rows {
		row := padCell(targetStyle.Render(r.date), targetSummaryDateCol) + gap +
			padCell(textStyle.Render(truncateCell(r.title, titleCol)), titleCol) + gap +
			r.status
		b.WriteString(clip.Render(row) + "\n")
	}
	b.WriteString("\n" + dimStyle.Italic(true).Render("any key to close"))
	return m.frame(b.String())
}

func (m *targetSummaryModal) frame(s string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(primaryColor).
		Padding(1, 2).
		Width(m.width).
		Render(s)
}
