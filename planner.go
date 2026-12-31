package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// @region planner:model -- PLANNER DEF

type plannerMode int

const (
	normal plannerMode = iota
	editingTitle
	editingProjectName
	confirmingDeletion
)

type plannerViewModel struct {
	prj          project
	cursor       int // 0 = meta (start date), 1..N = items[0..N-1]
	mode         plannerMode
	detail       *detailViewModel
	input        textinput.Model
	preEditTitle string // original title before editing, for esc revert
	isNewItem    bool   // true when editing a newly added item (delete on esc)
	currentModal modal
	targetIdx    int   // milestone the open target modal edits; -1 when none
	saveErr      error // last save failure, surfaced in the view until the next save
}

// writes the project to disk, recording any failure for display. Save errors
// must not be dropped: the file on disk is the only copy of the user's work.
func (m *plannerViewModel) persist() {
	m.saveErr = m.prj.save()
}

func (m *plannerViewModel) itemIndex() int {
	return m.cursor - 1
}

func (m *plannerViewModel) onMeta() bool {
	return m.cursor == 0
}

// cursor on meta in normal mode, i.e. meta controls active.
func (m *plannerViewModel) isHoveringMeta() bool {
	return m.cursor == 0 && m.mode == normal
}

func makePlannerViewModel(p *project) (plannerViewModel, tea.Cmd) {
	ti := textinput.New()
	ti.Placeholder = "Item title..."
	ti.CharLimit = 0

	// Copy project into value mode so we can mutate it bubbletea-style
	m := plannerViewModel{prj: *p, input: ti, mode: normal, targetIdx: -1}

	// Start cursor on the current item (first non-completed),
	// or the last item if everything is completed.
	m.cursor = len(m.prj.items) // default: last item in cursor-space
	for i, it := range m.prj.items {
		if it.finished.IsZero() {
			m.cursor = i + 1
			break
		}
	}

	return m, m.Init()
}

func (m plannerViewModel) Init() tea.Cmd {
	return nil
}

func (m *plannerViewModel) detailPanelWidth() int {
	if cfg.ww >= minSideBySideWidth {
		return cfg.ww - cfg.ww/2
	}
	return cfg.ww
}

// the timeline slot and project-wide pace for the milestone at idx.
func (m *plannerViewModel) detailContextFor(idx int) detailContext {
	v, ok := m.prj.velocity()
	pv, pvOK, _ := m.prj.projectVelocity()
	status, _ := m.prj.targetStatus(idx)
	return detailContext{
		itemStart:       m.prj.itemStartDate(idx),
		isCurrent:       m.prj.isCurrent(idx),
		timeline:        m.prj.timeline,
		velocity:        v,
		velocityOK:      ok,
		pointVelocity:   pv,
		pointVelocityOK: pvOK,
		targetStatus:    status,
	}
}

// Velocity and the weekly count both move as tasks are checked off, so the
// open detail pane needs its context rebuilt after every save.
func (m *plannerViewModel) refreshDetailContext() {
	if m.detail != nil && !m.onMeta() {
		m.detail.ctx = m.detailContextFor(m.itemIndex())
	}
}

// opens the target modal against the milestone at idx, remembering which one
// the result applies to: the cursor may be elsewhere by the time it returns.
func (m *plannerViewModel) openTargetModal(idx int) {
	if idx < 0 || idx >= len(m.prj.items) {
		return
	}
	m.targetIdx = idx
	m.currentModal = newDateModal("MILESTONE TARGET", m.prj.defaultTarget(idx), true)
}

func (m *plannerViewModel) gotoDetail() {
	if !m.onMeta() {
		idx := m.itemIndex()
		dvm := makeDetailViewModel(&m.prj.items[idx], m.detailPanelWidth(), m.detailContextFor(idx))
		m.detail = &dvm
	}
}

func (m *plannerViewModel) insertItemAt(idx int) tea.Cmd {
	newItem := milestone{title: "", duration: 1}

	if len(m.prj.items) == 0 {
		m.prj.items = []milestone{newItem}
		idx = 0
	} else {
		idx = max(0, min(idx, len(m.prj.items)))
		m.prj.items = append(m.prj.items, milestone{})
		copy(m.prj.items[idx+1:], m.prj.items[idx:])
		m.prj.items[idx] = newItem
	}

	m.cursor = idx + 1 // convert to cursor-space
	m.preEditTitle = ""
	m.isNewItem = true
	m.mode = editingTitle
	m.input.SetValue("")
	m.input.Focus()
	return textinput.Blink
}

// steps the hovered milestone's estimate. Velocity mode reads duration as
// points and moves along the Fibonacci ladder; the other modes count weeks and
// move one at a time, never below one.
func (m *plannerViewModel) resizeItem(delta int) {
	if m.onMeta() {
		return
	}
	it := &m.prj.items[m.itemIndex()]
	was := it.duration
	switch {
	case m.prj.timeline == timelineVelocity && delta > 0:
		it.duration = ladderUp(it.duration)
	case m.prj.timeline == timelineVelocity:
		it.duration = ladderDown(it.duration)
	default:
		it.duration = max(1, it.duration+delta)
	}
	if it.duration != was {
		m.persist()
	}
}

// @region planner:messages -- PLANNER UPDATE()

func (m plannerViewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cfg.updateWW(msg.Width)
		cfg.updateWH(msg.Height)
		if m.detail != nil {
			m.detail.panelWidth = m.detailPanelWidth()
		}
	default:
		_ = msg
	}

	if _, ok := msg.(detailHelpMsg); ok {
		m.currentModal = newDetailHelpModal()
		return m, nil
	}
	if _, ok := msg.(detailCloseMsg); ok {
		m.detail = nil
		return m, nil
	}
	if _, ok := msg.(detailTargetMsg); ok {
		m.openTargetModal(m.itemIndex())
		return m, nil
	}
	if _, ok := msg.(detailTargetSummaryMsg); ok {
		m.currentModal = newTargetSummaryModal(&m.prj)
		return m, nil
	}
	if d, ok := msg.(dateChosenMsg); ok {
		if m.targetIdx >= 0 && m.targetIdx < len(m.prj.items) {
			if d.cleared {
				m.prj.items[m.targetIdx].target = time.Time{}
			} else {
				m.prj.items[m.targetIdx].target = d.date
			}
			m.persist()
			m.refreshDetailContext()
		}
		m.targetIdx = -1
		return m, nil
	}
	if _, ok := msg.(detailSaveMsg); ok {
		m.persist()
		m.refreshDetailContext()
		return m, nil
	}
	if s, ok := msg.(settingsSavedMsg); ok {
		m.prj.startDate = s.startDate
		wasVelocity := m.prj.timeline == timelineVelocity
		m.prj.timeline = s.timeline
		if s.timeline == timelineVelocity && !wasVelocity {
			m.prj.applyPointLadder()
		}
		m.persist()
		return m, nil
	}

	if _, ok := msg.(detailItemCompletedMsg); ok {
		completedIdx := -1
		for i := range m.prj.items {
			if &m.prj.items[i] == m.detail.item {
				completedIdx = i
				break
			}
		}

		if completedIdx >= 0 {
			activeIdx := -1
			for i, it := range m.prj.items {
				if it.finished.IsZero() {
					activeIdx = i
					break
				}
			}

			// If the completed item is after the active item, move it just before
			if activeIdx >= 0 && completedIdx > activeIdx {
				completed := m.prj.items[completedIdx]
				m.prj.items = append(m.prj.items[:completedIdx], m.prj.items[completedIdx+1:]...)
				m.prj.items = append(m.prj.items[:activeIdx], append([]milestone{completed}, m.prj.items[activeIdx:]...)...)
				m.cursor = activeIdx + 1 // cursor-space
			}
		}

		m.detail = nil
		m.persist()
		return m, nil
	}

	if _, ok := msg.(detailItemUncompletedMsg); ok {
		// When un-completing an item that sits before other completed items,
		// move it so it comes after the last completed item. This keeps all
		// finished items grouped at the top of the list.
		uncompletedIdx := -1
		for i := range m.prj.items {
			if &m.prj.items[i] == m.detail.item {
				uncompletedIdx = i
				break
			}
		}

		if uncompletedIdx >= 0 {
			lastFinishedIdx := -1
			for i, it := range m.prj.items {
				if !it.finished.IsZero() {
					lastFinishedIdx = i
				}
			}

			if lastFinishedIdx > uncompletedIdx {
				uncompleted := m.prj.items[uncompletedIdx]
				m.prj.items = append(m.prj.items[:uncompletedIdx], m.prj.items[uncompletedIdx+1:]...)
				m.prj.items = append(m.prj.items[:lastFinishedIdx], append([]milestone{uncompleted}, m.prj.items[lastFinishedIdx:]...)...)
				m.cursor = lastFinishedIdx + 1 // cursor-space
			}
		}

		m.detail = nil
		m.persist()
		return m, nil
	}

	// Route to active modal; always consumes input when present.
	if m.currentModal != nil {
		var cmd tea.Cmd
		m.currentModal, cmd = modalUpdate(m.currentModal, msg)
		return m, cmd
	}

	if m.detail != nil {
		var cmd tea.Cmd
		*m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}

	// @region planner:input -- PLANNER INPUT HANDLING (edit/delete/normal modes)

	switch m.mode {
	case editingTitle:
		idx := m.itemIndex()
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "esc":
				m.mode = normal
				m.input.Blur()
				m.prj.items[idx].title = m.preEditTitle
				if m.isNewItem {
					m.prj.items = append(m.prj.items[:idx], m.prj.items[idx+1:]...)
					if idx >= len(m.prj.items) && m.cursor > 1 {
						m.cursor--
					}
				}
				return m, nil
			case "enter":
				m.prj.items[idx].title = m.input.Value()
				m.mode = normal
				m.input.Blur()
				m.persist()
				return m, nil
			}
		}

		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.prj.items[idx].title = m.input.Value()
		return m, cmd

	case editingProjectName:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "esc":
				m.mode = normal
				m.input.Blur()
				return m, nil
			case "enter":
				m.prj.name = m.input.Value()
				m.mode = normal
				m.input.Blur()
				m.persist()
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd

	case confirmingDeletion:
		idx := m.itemIndex()
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "y":
				m.prj.items = append(m.prj.items[:idx], m.prj.items[idx+1:]...)
				if m.cursor > len(m.prj.items) {
					m.cursor = max(1, len(m.prj.items))
				}
				if len(m.prj.items) == 0 {
					m.cursor = 0
				}
				m.mode = normal
				m.persist()
				return m, nil
			case "n", "esc":
				m.mode = normal
				return m, nil
			}
		}

	case normal:
		maxCursor := len(m.prj.items) // 0=meta, 1..N=items
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch keypress := msg.String(); keypress {
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < maxCursor {
					m.cursor++
				}
			case "a":
				return m, m.insertItemAt(len(m.prj.items))
			case "o":
				idx := m.itemIndex() + 1 // after current; if on meta, inserts at 0
				if m.onMeta() {
					idx = 0
				}
				return m, m.insertItemAt(idx)
			case "O":
				idx := m.itemIndex() // before current
				if m.onMeta() {
					idx = 0
				}
				return m, m.insertItemAt(idx)
			case "e":
				if m.onMeta() {
					m.mode = editingProjectName
					m.input.SetValue(m.prj.name)
					m.input.CursorEnd()
					m.input.Focus()
					return m, textinput.Blink
				}
				idx := m.itemIndex()
				m.preEditTitle = m.prj.items[idx].title
				m.isNewItem = false
				m.mode = editingTitle
				m.input.SetValue(m.prj.items[idx].title)
				m.input.CursorEnd()
				m.input.Focus()
				return m, textinput.Blink
			case "d":
				if !m.onMeta() && len(m.prj.items) > 0 {
					m.mode = confirmingDeletion
				}
			case "?":
				m.currentModal = newPlannerHelpModal(m.prj.timeline)
				return m, nil
			case "s":
				m.currentModal = newSettingsModal(&m.prj)
				return m, nil
			case "t":
				if !m.onMeta() {
					m.openTargetModal(m.itemIndex())
				}
				return m, nil
			case "T":
				m.currentModal = newTargetSummaryModal(&m.prj)
				return m, nil
			case "shift+up", "K":
				idx := m.itemIndex()
				if !m.onMeta() && idx > 0 {
					m.prj.items[idx], m.prj.items[idx-1] = m.prj.items[idx-1], m.prj.items[idx]
					m.cursor--
					m.persist()
				}
			case "shift+down", "J":
				idx := m.itemIndex()
				if !m.onMeta() && idx < len(m.prj.items)-1 {
					m.prj.items[idx], m.prj.items[idx+1] = m.prj.items[idx+1], m.prj.items[idx]
					m.cursor++
					m.persist()
				}
			case "enter", "right", "l":
				m.gotoDetail()
			case "shift+left", "H":
				m.resizeItem(-1)
			case "shift+right", "L":
				m.resizeItem(1)
			case "ctrl+c", "q":
				return m, tea.Quit
			}
		}
	}

	return m, nil
}

// @region planner:planner -- PLANNER COMPONENT

func (m plannerViewModel) plannerView() string {
	selectedStyle := lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
	normalStyle := lipgloss.NewStyle().Foreground(textColor)
	fadeStyle := lipgloss.NewStyle().Foreground(fadeColor)
	deleteStyle := lipgloss.NewStyle().Foreground(warningColor).Bold(true)
	nowYear, nowWeek := now().ISOWeek()

	// Use the project start date as the base Monday. startMonday is the single
	// anchor for the week axis, shared with itemStartDate and the velocity
	// layout, so a start date carrying a time of day cannot shift one and not
	// the others.
	startDate := m.prj.startDate
	monday := m.prj.startMonday()

	// Generate the lines for the whole project first.
	lines := []string{"", ""}
	cursorRow := 0

	row := 0     // Row for cursor
	weekRow := 0 // Row for date calc
	useTimeline := m.prj.timeline == timelineWeeks
	useVelocity := m.prj.timeline == timelineVelocity

	// Velocity mode lays the whole project out in one pass up front: a row's
	// week depends on every milestone before it, pinned dates included.
	var velRows [][]velocityRow
	if useVelocity {
		velRows = m.prj.velocityRows()
	}

	// Meta item: project title + start date
	panelWidth := cfg.ww/2 - 4 // account for padding; narrow mode uses full width
	if cfg.ww < minSideBySideWidth {
		panelWidth = cfg.ww - 4
	}
	{
		if m.onMeta() {
			cursorRow = len(lines)
		}

		titleText := strings.ToUpper(m.prj.name)
		if m.mode == editingProjectName {
			lines = append(lines, m.input.View())
		} else if titleText != "" {
			pad := max(0, (panelWidth-len(titleText))/2)
			lines = append(lines, strings.Repeat(" ", pad)+primaryStyle.Render(titleText))
			lines = append(lines, strings.Repeat(" ", pad)+primaryStyle.Render(strings.Repeat("=", len(titleText))))
		} else if m.isHoveringMeta() {
			lines = append(lines, dimStyle.Render("e to set project name"))
		}

		if useVelocity {
			vl := projectVelocityLine(&m.prj)
			pad := max(0, (panelWidth-len(vl))/2)
			lines = append(lines, strings.Repeat(" ", pad)+textStyle.Render(vl))
		}

		// Decorative in None mode. Velocity mode hangs its whole week axis on
		// this date.
		label := "Began " + fmtShortDate(startDate)
		pad := max(0, (panelWidth-len(label))/2)
		lines = append(lines, strings.Repeat(" ", pad)+dimStyle.Render(label))

		// The header's last line is the slot composePlannerView turns into a
		// rule. The meta hint shares it: hovering meta pins the list to its
		// top, so the two can never want the slot at once.
		if m.isHoveringMeta() {
			lines = append(lines, dimStyle.Render("s: project settings"))
		} else {
			lines = append(lines, "")
		}
	}
	itemsStart := len(lines) // line index where items begin

	if len(m.prj.items) == 0 {
		lines = append(lines, dimStyle.Render("There are no items in this plan. Press 'a' to add one."))
		return strings.Join(lines, "\n") + "\n"
	}

	for i, it := range m.prj.items {
		if i == m.itemIndex() {
			cursorRow = row + itemsStart
		}

		isCurrent := m.prj.isCurrent(i)
		itemStart := monday.AddDate(0, 0, weekRow*7)
		renderWeeks := it.actualDuration(itemStart)
		if useVelocity {
			// One row per point, finished or not: the estimate is the shape.
			renderWeeks = len(velRows[i])
		} else if !useTimeline {
			// Planned duration only; dates never stretch or shrink an item.
			// Finished items collapse to their title row.
			renderWeeks = it.duration
			if !it.finished.IsZero() {
				renderWeeks = 1
			}
		}

		for w := range renderWeeks {

			// TODO: Add start of week day to config.ini
			rowStart := monday.AddDate(0, 0, weekRow*7)
			wsYear, week := rowStart.ISOWeek()

			// If item is finished, stop after the week it was completed
			sameWeekFinish := false
			if useTimeline && !it.finished.IsZero() && rowStart.After(it.finished) {
				if w == 0 {
					// Multiple milestones finished in the same week:
					// render a single collapsed row instead of skipping.
					sameWeekFinish = true
				} else {
					break
				}
			}

			// TODO: Add EU-style dates to config.ini
			date := fmt.Sprintf("%d.%d", int(rowStart.Month()), rowStart.Day())

			var leftSide string
			rightStyle := normalStyle
			leftStyle := fadeStyle
			if i == m.itemIndex() {
				rightStyle = selectedStyle
				leftStyle = normalStyle
			}

			if useVelocity {
				leftSide = velocityDateColumn(velRows[i][w])
				if vr := velRows[i][w]; vr.show && !vr.unknown {
					switch {
					case vr.newYear:
						leftStyle = doneStyle
					case vr.current:
						leftStyle = highlightedStyle
					}
				}
			} else if !useTimeline {
				leftSide = ""
			} else if sameWeekFinish {
				leftSide = fmt.Sprintf("--+ %7s", "")
			} else if week == 1 {
				// Show the 4-digit year in green; pad to keep width == 11.
				leftSide = fmt.Sprintf("%d %-5s ", wsYear, date)
				leftStyle = doneStyle
			} else {
				leftSide = fmt.Sprintf("W%-3d %-5s ", week, date)
				if wsYear == nowYear && week == nowWeek {
					leftStyle = highlightedStyle
				}
			}

			var rightSide string

			// ✓ done, ⬤ current, ◯ pending, ⚠ overdue
			overdue := useTimeline && isCurrent && w >= it.duration
			symbol := "◯"
			if it.isFinished() {
				symbol = "✓"
				rightStyle = rightStyle.Italic(true)
			} else if isCurrent {
				symbol = "⬤"
			}

			// Top row of the miletone section = (w == 0)
			if w == 0 {
				if m.mode == editingTitle && i == m.itemIndex() {
					// If editing, render the title edit view
					rightSide = rightStyle.Render("-") + m.input.View()
				} else if m.mode == confirmingDeletion && i == m.itemIndex() {
					// If deleting, render the delete prompt
					rightSide = rightStyle.Render(symbol+"  ") + deleteStyle.Render("Delete? y/n")
				} else if m.detail != nil && &m.prj.items[i] == m.detail.item {
					// If open in detail view: long arrow pointing at the detail panel instead of the title
					arrowLen := max(2, panelWidth-len(leftSide)-3)
					arrow := strings.Repeat("-", arrowLen-1) + ">"
					rightSide = rightStyle.Render(symbol + "  " + arrow)
				} else {

					// @region planner:row

					// Render the date string if one exists (aka if this item is done or predicted)
					dateStr := ""
					if ds := it.dateString(); ds != "" {
						dateStr = " " + dimStyle.Render(ds)
					}

					// Count subtasks
					subtaskStr := ""
					ts := it.getTaskStatus()
					if ts.total > 0 {
						if it.isFinished() {
							subtaskStr = " " + dimStyle.Render("["+strconv.Itoa(ts.total)+"]")
						} else if isCurrent {
							subtaskStr = " " + taskStatusStyle.Render("["+strconv.Itoa(ts.done)+"/"+strconv.Itoa(ts.total)+"]")
						} else {
							subtaskStr = " " + taskStatusStyle.Render("["+strconv.Itoa(ts.total)+"]")
						}
					}

					// Add the title
					head := rightStyle.Render(symbol + "  " + it.title)
					tail := subtaskStr + dateStr
					rightSide = head + targetSegment(&it, lipgloss.Width(leftSide)+lipgloss.Width(head)+lipgloss.Width(tail), panelWidth) + tail
				}
			} else if overdue {
				rightSide = rightStyle.Render("⚠")
			} else {
				rightSide = rightStyle.Render("⚬")
			}
			line := leftStyle.Render(leftSide) + rightSide

			lines = append(lines, line)
			row++
			if !sameWeekFinish {
				weekRow++
			}
		}
	}

	// The projection is the bottom half of the floating chrome. Its leading
	// blank is the slot the lower rule takes when rows run past the fold.
	var footer []string
	if useVelocity {
		label := "Projected Completion Date: ?"
		if d, ok := m.prj.projectedCompletion(); ok {
			label = "Projected Completion Date: " + fmtFullDate(d)
		}
		footer = []string{"", dimStyle.Render(label)}
	}

	return composePlannerView(lines, footer, itemsStart, cursorRow, panelWidth)
}

// floats the project chrome: the meta block holds the top of the column and the
// velocity projection holds the bottom, while the milestone rows scroll between
// them. Each block ends (header) or starts (footer) with a reserved line that
// becomes a rule only on an edge where rows are cut off, so engaging a rule
// never shifts the rows by a line. A project that fits the window is returned
// whole, and so is one whose scroll region would be too short to read.
func composePlannerView(lines, footer []string, itemsStart, cursorRow, panelWidth int) string {
	all := append(append([]string{}, lines...), footer...)

	viewHeight := cfg.wh
	if viewHeight <= 0 || len(all) <= viewHeight {
		return strings.Join(all, "\n") + "\n"
	}

	header := lines[:itemsStart]
	body := lines[itemsStart:]
	scrollHeight := viewHeight - len(header) - len(footer)

	// Too little room between the chrome to be worth pinning: window the whole
	// column, as the planner did before the chrome floated.
	if scrollHeight < minScrollRegion {
		start := max(cursorRow-viewHeight/2, 0)
		end := start + viewHeight
		if end > len(all) {
			end = len(all)
			start = end - viewHeight
		}
		return strings.Join(all[start:end], "\n") + "\n"
	}

	// Centre the cursor in the scroll region. The meta row sits in the pinned
	// header, so hovering it shows the list from its top.
	offset := 0
	if cursorRow >= itemsStart {
		offset = max(cursorRow-itemsStart-scrollHeight/2, 0)
	}
	offset = max(0, min(offset, len(body)-scrollHeight))

	out := append([]string{}, header...)
	if offset > 0 {
		out[len(out)-1] = plannerRule(panelWidth)
	}
	out = append(out, body[offset:offset+scrollHeight]...)
	if len(footer) > 0 {
		f := append([]string{}, footer...)
		if offset+scrollHeight < len(body) {
			f[0] = plannerRule(panelWidth)
		}
		out = append(out, f...)
	}

	return strings.Join(out, "\n") + "\n"
}

// the divider between the pinned chrome and the scrolling milestone rows.
func plannerRule(width int) string {
	return dimStyle.Render(strings.Repeat("─", max(1, width)))
}

// @region planner:view -- PANEL VIEW() (inc side by side vs full layout)

func (m plannerViewModel) View() string {
	plannerStr := m.plannerView()

	if cfg.ww >= minSideBySideWidth {
		// Panel mode: always show both panels
		plannerWidth := cfg.ww / 2
		detailWidth := cfg.ww - plannerWidth
		plannerCol := lipgloss.NewStyle().Width(plannerWidth).Height(cfg.wh).PaddingLeft(2).Render(plannerStr)

		var detailCol string
		if m.detail != nil {
			detailCol = m.detail.View(detailWidth, cfg.wh)
		} else {
			var it *milestone
			pv, pvOK, _ := m.prj.projectVelocity()
			ctx := detailContext{timeline: m.prj.timeline, pointVelocity: pv, pointVelocityOK: pvOK}
			if !m.onMeta() {
				idx := m.itemIndex()
				it = &m.prj.items[idx]
				ctx = m.detailContextFor(idx)
			}
			detailCol = detailViewInactive(it, detailWidth, cfg.wh, ctx)
		}

		combined := lipgloss.JoinHorizontal(lipgloss.Top, plannerCol, detailCol)
		return saveErrorView(modalView(m.currentModal, combined), m.saveErr)
	}

	// Narrow mode: swap views
	if m.detail != nil {
		detailStr := m.detail.View(cfg.ww, cfg.wh)
		return saveErrorView(modalView(m.currentModal, detailStr), m.saveErr)
	}

	paddedPlanner := lipgloss.NewStyle().PaddingLeft(2).Render(plannerStr)
	return saveErrorView(modalView(m.currentModal, paddedPlanner), m.saveErr)
}

// the target marker that sits between a milestone's title and its task count.
// A row too narrow for the date gives it up and keeps the bare glyph. The
// glyph goes only when the row fits without it and would wrap with it: the
// panel wraps anything wider than itself, so a row already past that edge
// wraps either way and may as well carry the marker.
func targetSegment(it *milestone, usedWidth, panelWidth int) string {
	if it.target.IsZero() {
		return ""
	}
	full := " " + targetGlyph + fmtTargetDate(it.target)
	if usedWidth+lipgloss.Width(full) <= panelWidth {
		return targetStyle.Render(full)
	}
	bare := " " + targetGlyph
	if usedWidth <= panelWidth && usedWidth+lipgloss.Width(bare) > panelWidth {
		return ""
	}
	return targetStyle.Render(bare)
}

// @region planner:velocity -- VELOCITY DATE COLUMN + CHROME

// the project-wide pace, inverted into weeks-per-point when the project moves
// slower than a point a week, where "0.4 points per week" reads worse than
// "2.5 weeks per point".
func projectVelocityLine(p *project) string {
	v, ok, err := p.projectVelocity()
	if err != nil || !ok {
		return "Project Velocity: ?"
	}
	if v >= 1 {
		return fmt.Sprintf("Project Velocity: %.1f points per week", v)
	}
	return fmt.Sprintf("Project Velocity: %.1f weeks per point", 1/v)
}

// one row's date column, always 11 columns wide to match timeline mode. A row
// whose week repeats the row above is blank; a row reaching past its own week
// gets a "+". The first row of a new year shows the year instead of the week,
// as timeline mode does, and takes the whole slot, so it gives up its "+"
// rather than push the row out of line once a year.
func velocityDateColumn(r velocityRow) string {
	const width = 11
	switch {
	case !r.show:
		return strings.Repeat(" ", width)
	case r.unknown:
		return fmt.Sprintf("%-4s %-5s ", "?", "?")
	}
	year, week := r.start.ISOWeek()
	token := strconv.Itoa(year)
	if !r.newYear {
		token = fmt.Sprintf("W%d", week)
		if r.multi {
			token += "+"
		}
	}
	date := fmt.Sprintf("%d.%d", int(r.start.Month()), r.start.Day())
	return fmt.Sprintf("%-4s %-5s ", token, date)
}
