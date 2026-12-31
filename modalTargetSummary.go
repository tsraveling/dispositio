package main

import (
	"fmt"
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
	rows []targetRow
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
	return &targetSummaryModal{rows: rows}
}

// Read live, not captured at construction: the terminal can be resized while
// the summary is open. cfg.updateWW floors the terminal at 30 columns, so the
// 20 only covers a cfg that has not seen a WindowSizeMsg yet.
func (m *targetSummaryModal) modalWidth() int {
	return max(20, min(cfg.ww-8, targetSummaryMaxWidth))
}

// lines of chrome the box wraps around its list: a border and a row of
// padding either side, then the title, a blank, a blank and the hint.
const targetSummaryChrome = 8

// rows the box can show without running off the screen. modalView crops the
// composite to the viewport silently, so an unbounded list loses its border,
// its title and its hint before it loses a row.
func (m *targetSummaryModal) visibleRows() int {
	if cfg.wh <= 0 {
		return len(m.rows)
	}
	return max(1, cfg.wh-targetSummaryChrome)
}

func (m *targetSummaryModal) Config() modalConfig {
	h := min(len(m.rows), m.visibleRows()) + targetSummaryChrome
	if len(m.rows) == 0 {
		// Title, a blank and the empty-state line, plus the padding and border.
		h = 7
	}
	return modalConfig{w: m.modalWidth(), h: h, xOffset: 0, yOffset: 0}
}

func (m *targetSummaryModal) Update(msg tea.Msg) (modal, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	// The table is view-only, so any key dismisses it. Quitting still wins:
	// q means quit everywhere else in the app. ctrl+c is handled upstream.
	if key.String() == "q" {
		return nil, tea.Quit
	}
	return nil, nil
}

// cuts a cell to width, marking the cut with an ellipsis. Measured in display
// columns, not runes: a wide glyph is one rune but two columns.
func truncateCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	r := []rune(s)
	cut := 0
	for i := 1; i <= len(r); i++ {
		if lipgloss.Width(string(r[:i])) > width-1 {
			break
		}
		cut = i
	}
	return string(r[:cut]) + "…"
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
	width := m.modalWidth()
	var b strings.Builder
	b.WriteString(titleStyle.Render("TARGET SUMMARY") + "\n\n")

	if len(m.rows) == 0 {
		b.WriteString(dimStyle.Italic(true).Render("No targets set."))
		return m.frame(b.String(), width)
	}

	// A list longer than the screen gives up its last rows to a count, so the
	// reader knows they are there rather than finding the box cropped.
	shown, hidden := m.rows, 0
	if limit := m.visibleRows(); len(shown) > limit {
		keep := max(0, limit-1)
		shown, hidden = shown[:keep], len(shown)-keep
	}

	// The status column takes what it needs and the title column absorbs the
	// rest, measured over the rows on screen only.
	statusCol := 0
	for _, r := range shown {
		statusCol = max(statusCol, lipgloss.Width(r.status))
	}
	// frame() adds a border, and 2 columns of padding either side.
	inner := width - 4
	titleCol := inner - targetSummaryDateCol - statusCol - 2*targetSummaryGap
	if titleCol < targetSummaryMinTitle {
		titleCol = targetSummaryMinTitle
	}

	// A wide status cell can still outrun a narrow modal once the title is at
	// its floor. Clip rather than wrap, so the columns keep lining up.
	clip := lipgloss.NewStyle().MaxWidth(inner)
	gap := strings.Repeat(" ", targetSummaryGap)
	for _, r := range shown {
		row := padCell(targetStyle.Render(r.date), targetSummaryDateCol) + gap +
			padCell(textStyle.Render(truncateCell(r.title, titleCol)), titleCol) + gap +
			r.status
		b.WriteString(clip.Render(row) + "\n")
	}
	if hidden > 0 {
		b.WriteString(clip.Render(dimStyle.Italic(true).Render(fmt.Sprintf("+%d more", hidden))) + "\n")
	}
	b.WriteString("\n" + dimStyle.Italic(true).Render("any key to close"))
	return m.frame(b.String(), width)
}

func (m *targetSummaryModal) frame(s string, width int) string {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(primaryColor).
		Padding(1, 2).
		Width(width).
		Render(s)
}
