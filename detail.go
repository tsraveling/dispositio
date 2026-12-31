package main

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// @region detail:model -- DETAIL VIEWMODEL + MODES

type detailCloseMsg struct{}
type detailHelpMsg struct{}
type detailTargetMsg struct{}
type detailTargetSummaryMsg struct{}
type detailSaveMsg struct{}
type detailItemCompletedMsg struct{}
type detailItemUncompletedMsg struct{}

type detailMode int

const (
	detailNormal detailMode = iota
	detailEditingDesc
	detailEditingTask
	detailConfirming
)

var (
	completionYes = []string{"Hell yes!", "Make it so!", "Forthwith!"}
	completionNo  = []string{"Nah.", "Maybe not.", "Not today, Satan."}
)

// everything the detail body needs about the milestone's place in the
// project: its slot on the timeline and the project-wide pace it is measured
// against.
type detailContext struct {
	itemStart  time.Time
	isCurrent  bool
	timeline   timelineMode
	velocity   float64
	velocityOK bool // false when the project holds no completion stamps

	// point velocity, a separate measure from the task velocity above and used
	// only to turn a milestone's point estimate into calendar weeks.
	pointVelocity   float64
	pointVelocityOK bool

	// the milestone's target status cell, already styled. Empty when the
	// milestone carries no target. Computed by the planner, which can see
	// across milestones; the pane only places it.
	targetStatus string
}

// the milestone's size translated into weeks at the project's measured pace.
// False outside velocity mode, and before anything has finished.
func (c detailContext) weekBudget(item *milestone) (float64, bool) {
	if c.timeline != timelineVelocity || !c.pointVelocityOK || c.pointVelocity <= 0 {
		return 0, false
	}
	return float64(max(1, item.duration)) / c.pointVelocity, true
}

// true when the pane can talk about calendar dates at all.
func (c detailContext) dated(item *milestone) bool {
	if c.timeline == timelineWeeks {
		return true
	}
	_, ok := c.weekBudget(item)
	return ok
}

// the milestone's estimate as it reads on the title row.
func estimateLabel(item *milestone, mode timelineMode) string {
	if mode == timelineVelocity {
		return fmt.Sprintf("%dp", item.duration)
	}
	return fmt.Sprintf("%dw", item.duration)
}

// the estimate line of the status block, worded for the mode.
func estimateLine(item *milestone, mode timelineMode) string {
	if mode != timelineVelocity {
		return fmt.Sprintf("Estimated: %dw", item.duration)
	}
	unit := "points"
	if item.duration == 1 {
		unit = "point"
	}
	return fmt.Sprintf("Estimated Size: %d %s", item.duration, unit)
}

// the elapsed-time line of the status block. Velocity mode calls it duration,
// because there is no week estimate for it to be the actual of.
func elapsedLine(weeks int, mode timelineMode) string {
	label := "Actual"
	if mode == timelineVelocity {
		label = "Duration"
	}
	if weeks < 1 {
		return label + ": <1w"
	}
	return fmt.Sprintf("%s: %dw", label, weeks)
}

// the milestone title, wrapped to leave room for its estimate flush right on
// the first line. The estimate stays visible however narrow the pane gets.
func titleBlock(item *milestone, mode timelineMode, contentWidth int) []string {
	est := estimateLabel(item, mode)
	estW := lipgloss.Width(est)
	wrapped := strings.Split(
		lipgloss.NewStyle().Width(max(4, contentWidth-estW-1)).Render(item.title), "\n")

	out := make([]string, 0, len(wrapped))
	for i, l := range wrapped {
		l = strings.TrimRight(l, " ")
		if i > 0 {
			out = append(out, titleStyle.Render(l))
			continue
		}
		gap := max(1, contentWidth-lipgloss.Width(l)-estW)
		out = append(out, titleStyle.Render(l)+strings.Repeat(" ", gap)+textStyle.Render(est))
	}
	return out
}

type detailViewModel struct {
	item             *milestone
	ctx              detailContext
	taskCursor       int // index into item.tasks
	subCursor        int // index into the task's subtasks, or -1 when on the task itself
	mode             detailMode
	confirm          confirm
	textarea         textarea.Model
	input            textinput.Model
	preEditTitle     string // original title for esc revert
	isNewTask        bool   // true when editing a freshly inserted task/subtask
	panelWidth       int
	completionYesIdx int
	completionNoIdx  int
}

func makeDetailViewModel(it *milestone, panelWidth int, ctx detailContext) detailViewModel {
	ta := textarea.New()
	ta.SetHeight(5)
	ta.ShowLineNumbers = true
	ta.Prompt = ""
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("alt+enter"))
	ta.Placeholder = "Description..."
	ta.SetWidth(max(10, panelWidth-6))

	ti := textinput.New()
	ti.Placeholder = "Task title..."
	ti.CharLimit = 0

	d := detailViewModel{item: it, ctx: ctx, taskCursor: 0, subCursor: -1, textarea: ta, input: ti, panelWidth: panelWidth}
	d.cursorToFirstUnchecked()
	return d
}

// Go to first uncompleted task, and its first uncompleted subtask.
func (d *detailViewModel) cursorToFirstUnchecked() {
	for ti := range d.item.tasks {
		if !d.item.tasks[ti].completed {
			d.taskCursor = ti
			d.subCursor = -1
			t := &d.item.tasks[ti]
			if len(t.subtasks) > 0 {
				t.open = true
				for si := range t.subtasks {
					if !t.subtasks[si].completed {
						d.subCursor = si
						break
					}
				}
			}
			return
		}
	}
}

// @region detail:cursor -- TASK/SUBTASK CURSOR NAV (flatRows)

func (d *detailViewModel) onTask() bool { return d.subCursor < 0 }

// navigable row: a task (sub == -1) or one of its subtasks.
type rowRef struct {
	task int
	sub  int
}

// all tasks + all subtasks on open tasks, in a flat list.
func (d *detailViewModel) flatRows() []rowRef {
	var rows []rowRef
	for ti := range d.item.tasks {
		rows = append(rows, rowRef{ti, -1})
		if d.item.tasks[ti].open {
			for si := range d.item.tasks[ti].subtasks {
				rows = append(rows, rowRef{ti, si})
			}
		}
	}
	return rows
}

// steps cursor through the flattened task/subtask list.
func (d *detailViewModel) moveCursor(delta int) {
	rows := d.flatRows()
	if len(rows) == 0 {
		d.taskCursor = 0
		d.subCursor = -1
		return
	}
	cur := 0
	for i, r := range rows {
		if r.task == d.taskCursor && r.sub == d.subCursor {
			cur = i
			break
		}
	}
	cur = max(0, min(cur+delta, len(rows)-1))
	d.taskCursor = rows[cur].task
	d.subCursor = rows[cur].sub
}

func (d *detailViewModel) curTitle() string {
	if d.subCursor >= 0 {
		return d.item.tasks[d.taskCursor].subtasks[d.subCursor].title
	}
	return d.item.tasks[d.taskCursor].title
}

func (d *detailViewModel) setCurTitle(s string) {
	if d.subCursor >= 0 {
		d.item.tasks[d.taskCursor].subtasks[d.subCursor].title = s
	} else {
		d.item.tasks[d.taskCursor].title = s
	}
}

// @region detail:mutate -- INSERT/DELETE/PROMOTE TASKS

func (d *detailViewModel) deleteCurrent() {
	if d.subCursor >= 0 {
		t := &d.item.tasks[d.taskCursor]
		si := d.subCursor
		t.subtasks = append(t.subtasks[:si], t.subtasks[si+1:]...)
		if d.subCursor >= len(t.subtasks) {
			d.subCursor = len(t.subtasks) - 1 // -1 falls back onto the task row
		}
	} else {
		idx := d.taskCursor
		d.item.tasks = append(d.item.tasks[:idx], d.item.tasks[idx+1:]...)
		if d.taskCursor >= len(d.item.tasks) && d.taskCursor > 0 {
			d.taskCursor--
		}
	}
}

func (d *detailViewModel) insertTaskAt(idx int) tea.Cmd {
	idx = max(0, min(idx, len(d.item.tasks)))
	d.item.tasks = append(d.item.tasks, task{})
	copy(d.item.tasks[idx+1:], d.item.tasks[idx:])
	d.item.tasks[idx] = task{}
	d.taskCursor = idx
	d.subCursor = -1
	d.startEditingNew()
	return textinput.Blink
}

func (d *detailViewModel) insertSubtaskAt(taskIdx, subIdx int) tea.Cmd {
	t := &d.item.tasks[taskIdx]
	t.open = true
	subIdx = max(0, min(subIdx, len(t.subtasks)))
	t.subtasks = append(t.subtasks, subtask{})
	copy(t.subtasks[subIdx+1:], t.subtasks[subIdx:])
	t.subtasks[subIdx] = subtask{}
	d.taskCursor = taskIdx
	d.subCursor = subIdx
	d.startEditingNew()
	return textinput.Blink
}

func (d *detailViewModel) startEditingNew() {
	d.preEditTitle = ""
	d.isNewTask = true
	d.mode = detailEditingTask
	d.input.SetValue("")
	d.input.Focus()
}

// today's date when an item has just been checked, zero when unchecked. A
// date, not an instant: the file stores only the date.
func stampFor(completed bool) time.Time {
	if completed {
		return civilDate(now())
	}
	return time.Time{}
}

func (d *detailViewModel) applyConfirm() tea.Cmd {
	switch d.confirm.kind {
	case confirmDeleteItem:
		d.deleteCurrent()
		return func() tea.Msg { return detailSaveMsg{} }
	case confirmToggleCompletion:
		if d.item.finished.IsZero() {
			d.item.finished = civilDate(now())
			return func() tea.Msg { return detailItemCompletedMsg{} }
		}
		d.item.finished = time.Time{}
		return func() tea.Msg { return detailItemUncompletedMsg{} }
	case confirmCompleteSubtasks:
		t := &d.item.tasks[d.taskCursor]
		t.completed = true
		t.completedOn = stampFor(true)
		for i := range t.subtasks {
			if !t.subtasks[i].completed {
				t.subtasks[i].completedOn = stampFor(true)
			}
			t.subtasks[i].completed = true
		}
		return func() tea.Msg { return detailSaveMsg{} }
	}
	return nil
}

// @region detail:input -- DETAIL UPDATE()

func (d detailViewModel) Update(msg tea.Msg) (detailViewModel, tea.Cmd) {

	switch d.mode {

	case detailEditingDesc:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "enter":
				d.item.description = d.textarea.Value()
				d.mode = detailNormal
				d.textarea.Blur()
				return d, func() tea.Msg { return detailSaveMsg{} }
			case "esc":
				d.mode = detailNormal
				d.textarea.Blur()
				return d, nil
			}
		}
		var cmd tea.Cmd
		d.textarea, cmd = d.textarea.Update(msg)
		return d, cmd

	case detailEditingTask:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "enter":
				d.setCurTitle(d.input.Value())
				d.mode = detailNormal
				d.input.Blur()
				return d, func() tea.Msg { return detailSaveMsg{} }
			case "esc":
				d.mode = detailNormal
				d.input.Blur()
				d.setCurTitle(d.preEditTitle)
				if d.isNewTask {
					d.deleteCurrent()
				}
				return d, nil
			}
		}
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(msg)
		return d, cmd

	case detailConfirming:
		switch d.confirm.handle(msg) {
		case confirmYes:
			cmd := d.applyConfirm()
			d.mode = detailNormal
			d.confirm = confirm{}
			return d, cmd
		case confirmNo:
			d.mode = detailNormal
			d.confirm = confirm{}
			return d, nil
		}
		return d, nil

	case detailNormal:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "q", "ctrl+c":
				return d, tea.Quit
			case "?":
				return d, func() tea.Msg { return detailHelpMsg{} }
			case "t":
				return d, func() tea.Msg { return detailTargetMsg{} }
			case "T":
				return d, func() tea.Msg { return detailTargetSummaryMsg{} }
			case "esc":
				return d, func() tea.Msg { return detailCloseMsg{} }
			case "left", "h":
				// On a subtask: close the parent task and return to it.
				// On a task: leave the detail panel.
				if !d.onTask() {
					d.item.tasks[d.taskCursor].open = false
					d.subCursor = -1
					return d, nil
				}
				return d, func() tea.Msg { return detailCloseMsg{} }
			case "right", "l":
				// On a task with subtasks: open it and drop onto the first subtask.
				if d.onTask() && len(d.item.tasks) > 0 && len(d.item.tasks[d.taskCursor].subtasks) > 0 {
					d.item.tasks[d.taskCursor].open = true
					d.subCursor = 0
				}
			case "enter":
				d.mode = detailEditingDesc
				d.textarea.SetValue(d.item.description)
				d.textarea.SetWidth(max(10, d.panelWidth-6))
				cmd := d.textarea.Focus()
				return d, cmd
			case "up", "k":
				d.moveCursor(-1)
			case "down", "j":
				d.moveCursor(1)
			case "shift+up", "K":
				if !d.onTask() {
					si := d.subCursor
					if si > 0 {
						subs := d.item.tasks[d.taskCursor].subtasks
						subs[si], subs[si-1] = subs[si-1], subs[si]
						d.subCursor--
						return d, func() tea.Msg { return detailSaveMsg{} }
					}
				} else {
					idx := d.taskCursor
					if idx > 0 {
						d.item.tasks[idx], d.item.tasks[idx-1] = d.item.tasks[idx-1], d.item.tasks[idx]
						d.taskCursor--
						return d, func() tea.Msg { return detailSaveMsg{} }
					}
				}
			case "shift+down", "J":
				if !d.onTask() {
					si := d.subCursor
					subs := d.item.tasks[d.taskCursor].subtasks
					if si < len(subs)-1 {
						subs[si], subs[si+1] = subs[si+1], subs[si]
						d.subCursor++
						return d, func() tea.Msg { return detailSaveMsg{} }
					}
				} else {
					idx := d.taskCursor
					if idx < len(d.item.tasks)-1 {
						d.item.tasks[idx], d.item.tasks[idx+1] = d.item.tasks[idx+1], d.item.tasks[idx]
						d.taskCursor++
						return d, func() tea.Msg { return detailSaveMsg{} }
					}
				}
			case "shift+left", "H":
				// Promote a subtask to a task immediately below its parent.
				if !d.onTask() {
					ti := d.taskCursor
					si := d.subCursor
					t := &d.item.tasks[ti]
					st := t.subtasks[si]
					t.subtasks = append(t.subtasks[:si], t.subtasks[si+1:]...)
					newTask := task{title: st.title, completed: st.completed, completedOn: st.completedOn}
					at := ti + 1
					d.item.tasks = append(d.item.tasks, task{})
					copy(d.item.tasks[at+1:], d.item.tasks[at:])
					d.item.tasks[at] = newTask
					d.taskCursor = at
					d.subCursor = -1
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			case "shift+right", "L":
				// Demote a childless task into a subtask of the task above it.
				if d.onTask() && len(d.item.tasks) > 0 {
					ti := d.taskCursor
					if ti == 0 || len(d.item.tasks[ti].subtasks) > 0 {
						break
					}
					cur := d.item.tasks[ti]
					above := &d.item.tasks[ti-1]
					above.open = true
					above.subtasks = append(above.subtasks, subtask{title: cur.title, completed: cur.completed, completedOn: cur.completedOn})
					d.item.tasks = append(d.item.tasks[:ti], d.item.tasks[ti+1:]...)
					d.taskCursor = ti - 1
					d.subCursor = len(d.item.tasks[ti-1].subtasks) - 1
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			case " ", "x":
				if len(d.item.tasks) == 0 {
					break
				}
				if !d.onTask() {
					st := &d.item.tasks[d.taskCursor].subtasks[d.subCursor]
					st.completed = !st.completed
					st.completedOn = stampFor(st.completed)
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
				t := &d.item.tasks[d.taskCursor]
				// Completing a task with unfinished subtasks asks first.
				if !t.completed && len(t.subtasks) > 0 && !t.allSubtasksDone() {
					prompt := fmt.Sprintf("Complete %d subtasks?", t.incompleteSubtasks())
					d.confirm = newConfirm(confirmCompleteSubtasks, prompt)
					d.mode = detailConfirming
					return d, nil
				}
				t.completed = !t.completed
				t.completedOn = stampFor(t.completed)
				return d, func() tea.Msg { return detailSaveMsg{} }
			case "e":
				if len(d.item.tasks) > 0 {
					d.preEditTitle = d.curTitle()
					d.isNewTask = false
					d.mode = detailEditingTask
					d.input.SetValue(d.curTitle())
					d.input.CursorEnd()
					d.input.Focus()
					return d, textinput.Blink
				}
			case "d":
				if len(d.item.tasks) > 0 {
					prompt := "Delete?"
					if d.onTask() {
						if n := len(d.item.tasks[d.taskCursor].subtasks); n > 0 {
							prompt = fmt.Sprintf("delete w/ %d children?", n)
						}
					}
					d.confirm = newConfirm(confirmDeleteItem, prompt)
					d.mode = detailConfirming
				}
			case "a":
				if !d.onTask() {
					return d, d.insertSubtaskAt(d.taskCursor, len(d.item.tasks[d.taskCursor].subtasks))
				}
				return d, d.insertTaskAt(len(d.item.tasks))
			case "A":
				if d.onTask() {
					return d, d.insertSubtaskAt(d.taskCursor, 0)
				}
			case "o":
				if !d.onTask() {
					return d, d.insertSubtaskAt(d.taskCursor, d.subCursor+1)
				}
				idx := d.taskCursor + 1
				if len(d.item.tasks) == 0 {
					idx = 0
				}
				return d, d.insertTaskAt(idx)
			case "O":
				if !d.onTask() {
					return d, d.insertSubtaskAt(d.taskCursor, d.subCursor)
				}
				idx := d.taskCursor
				if len(d.item.tasks) == 0 {
					idx = 0
				}
				return d, d.insertTaskAt(idx)
			case "c":
				d.confirm = newConfirm(confirmToggleCompletion, "")
				d.completionYesIdx = rand.Intn(len(completionYes))
				d.completionNoIdx = rand.Intn(len(completionNo))
				d.mode = detailConfirming
				return d, nil
			case "-":
				if !d.item.finished.IsZero() {
					d.item.finished = d.item.finished.AddDate(0, 0, -1)
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			case "=":
				if !d.item.finished.IsZero() {
					d.item.finished = d.item.finished.AddDate(0, 0, 1)
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			case "_":
				if !d.item.finished.IsZero() {
					d.item.finished = d.item.finished.AddDate(0, 0, -7)
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			case "+":
				if !d.item.finished.IsZero() {
					d.item.finished = d.item.finished.AddDate(0, 0, 7)
					return d, func() tea.Msg { return detailSaveMsg{} }
				}
			}
		}
	}

	return d, nil
}

// @region detail:body -- DETAIL BODY RENDERING (getBody)

func renderProgressBar(width int, ratio float64, active bool) string {
	opts := []progress.Option{progress.WithWidth(width)}
	if active {
		opts = append(opts, progress.WithScaledGradient("#7d3483", "#ff5fd7")) // darker purple -> primary (206)
	} else {
		opts = append(opts, progress.WithSolidFill("#767676")) // dim gray (243)
	}
	return progress.New(opts...).ViewAs(ratio)
}

// One logical row of the detail body. Continuation lines of a wrapped row are
// indented to sit under where text starts, past prefix.
type bodyLine struct {
	prefix string
	text   string
	indent int
}

func newBodyLine(prefix, text string) bodyLine {
	return bodyLine{prefix: prefix, text: text, indent: lipgloss.Width(prefix)}
}

// splits the row into display lines at the given content width.
func (b bodyLine) wrap(contentWidth int) []string {
	w := max(4, contentWidth-b.indent)
	lines := strings.Split(lipgloss.NewStyle().Width(w).Render(b.text), "\n")
	pad := strings.Repeat(" ", b.indent)
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if i == 0 {
			out = append(out, b.prefix+l)
			continue
		}
		out = append(out, pad+l)
	}
	return out
}

func getBody(item *milestone, dv *detailViewModel, width, height int, ctx detailContext) string {
	active := dv != nil
	// contentWidth mirrors detailStyle: Width(w-2) minus padding of 2 each side.
	contentWidth := max(10, width-6)
	titleLines := titleBlock(item, ctx.timeline, contentWidth)
	budget, hasBudget := ctx.weekBudget(item)
	useDates := ctx.dated(item)

	var desc string
	if active && dv.mode == detailEditingDesc {
		desc = dv.textarea.View()
	} else if len(item.description) == 0 {
		desc = dimStyle.Italic(true).Render("~ no description ~")
	} else {
		desc = fadeStyle.Render(item.description)
	}

	selectedStyle := lipgloss.NewStyle().Foreground(primaryColor).Bold(true)
	normalStyle := lipgloss.NewStyle().Foreground(textColor)
	confirmStyle := lipgloss.NewStyle().Foreground(warningColor).Bold(true)

	checkbox := func(completed, selected bool) string {
		box := "- [ ] "
		if completed {
			box = "- [x] "
		}
		switch {
		case selected:
			return selectedStyle.Render(box)
		case completed:
			return dimStyle.Render(box)
		default:
			return primaryStyle.Render(box)
		}
	}

	// renders the title, or the inline edit/confirm widget when the
	// cursor is on this row.
	titleCell := func(t string, completed, selected bool, ti, si int) string {
		if active && selected && dv.mode == detailConfirming &&
			(dv.confirm.kind == confirmDeleteItem || dv.confirm.kind == confirmCompleteSubtasks) {
			return confirmStyle.Render(dv.confirm.prompt + " y/n")
		}
		if active && dv.mode == detailEditingTask && dv.taskCursor == ti && dv.subCursor == si {
			return dv.input.View()
		}
		switch {
		case selected:
			return selectedStyle.Render(t)
		case completed:
			return dimStyle.Italic(true).Render(t)
		default:
			return normalStyle.Render(t)
		}
	}

	// The stamp hangs off the end of a row's title, but never when titleCell has
	// swapped that row out for the edit field or a confirm prompt. The
	// milestone-completion prompt renders elsewhere and leaves the row alone,
	// so it must not blank the stamp.
	stamp := func(on time.Time, ti, si int) string {
		if on.IsZero() {
			return ""
		}
		if active && dv.taskCursor == ti && dv.subCursor == si {
			switch {
			case dv.mode == detailEditingTask:
				return ""
			case dv.mode == detailConfirming &&
				(dv.confirm.kind == confirmDeleteItem || dv.confirm.kind == confirmCompleteSubtasks):
				return ""
			}
		}
		return dimStyle.Render(formatCompletionDate(on))
	}

	// Build the task list as discrete logical lines so the body can be
	// windowed around the cursor (see assembly + clipping below). cursorTaskLine
	// is the index, within taskLines, of the currently selected row.
	var taskLines []bodyLine
	cursorTaskLine := -1
	if len(item.tasks) == 0 {
		if active {
			taskLines = append(taskLines, bodyLine{text: dimStyle.Italic(true).Render("No tasks; a to add one")})
		}
	} else {
		for ti := range item.tasks {
			t := &item.tasks[ti]
			taskSelected := active && dv.taskCursor == ti && dv.subCursor == -1

			var prefix strings.Builder
			prefix.WriteString(checkbox(t.completed, taskSelected))

			if len(t.subtasks) > 0 {
				count := fmt.Sprintf("(%d/%d) ", t.completedSubtasks(), len(t.subtasks))
				if t.open {
					prefix.WriteString(primaryStyle.Render(count))
				} else {
					prefix.WriteString(dimStyle.Render(count))
				}
			}

			text := titleCell(t.title, t.completed, taskSelected, ti, -1) + stamp(t.completedOn, ti, -1)
			if taskSelected {
				cursorTaskLine = len(taskLines)
			}
			taskLines = append(taskLines, newBodyLine(prefix.String(), text))

			if t.open {
				for si := range t.subtasks {
					st := &t.subtasks[si]
					subSelected := active && dv.taskCursor == ti && dv.subCursor == si
					subPrefix := "  " + checkbox(st.completed, subSelected)
					subText := titleCell(st.title, st.completed, subSelected, ti, si) + stamp(st.completedOn, ti, si)
					if subSelected {
						cursorTaskLine = len(taskLines)
					}
					taskLines = append(taskLines, newBodyLine(subPrefix, subText))
				}
			}
		}
	}

	itemStatus := ""
	if active && dv.mode == detailConfirming && dv.confirm.kind == confirmToggleCompletion {
		if !item.finished.IsZero() {
			itemStatus = confirmStyle.Render("Unmark complete? y/n")
		} else {
			line1 := lipgloss.NewStyle().Foreground(doneColor).Render("Mark this item complete as of today?")
			line2 := confirmStyle.Render("y. " + completionYes[dv.completionYesIdx])
			line3 := dimStyle.Render("n. " + completionNo[dv.completionNoIdx])
			itemStatus = fmt.Sprintf("%s\n\n%s\n%s", line1, line2, line3)
		}
	} else if item.finished.IsZero() && !useDates {
		// No dates to give: None mode, or velocity mode before anything has
		// finished and set a pace. The estimate is all we know.
		itemStatus = dimStyle.Render(estimateLine(item, ctx.timeline))
		if active {
			itemStatus += "\n\n" + dimStyle.Render("~ hit c to mark this item complete. ~")
		}
	} else if item.finished.IsZero() {
		planned := float64(item.duration)
		if hasBudget {
			planned = budget
		}
		// A pace high enough to round a budget down to nothing would otherwise
		// put the due date the day before the milestone starts.
		endDate := ctx.itemStart.AddDate(0, 0, max(0, int(math.Round(planned*7))-1))
		left := daysUntil(endDate)
		endStyle := dimStyle
		if isPastDue(endDate) {
			endStyle = warningStyle
		}
		itemStatus = endStyle.Render("Due: " + fmtFullDate(endDate))
		if ctx.isCurrent {
			dU := fmt.Sprintf("%dd", left)
			if left == 0 {
				dU = "Today"
			} else if left < 0 {
				dU = fmt.Sprintf("%d past", -left)
			}
			itemStatus += dimStyle.Render(fmt.Sprintf(" (%s)", dU))
			aw := item.actualWeeks(ctx.itemStart)
			if float64(aw) > planned {
				overdueStyle := lipgloss.NewStyle().Foreground(errorColor)
				itemStatus += "\n" + dimStyle.Render(estimateLine(item, ctx.timeline))
				itemStatus += "\n" + overdueStyle.Render(elapsedLine(aw, ctx.timeline))
			}
		}
		if active {
			itemStatus += "\n\n" + dimStyle.Render("~ hit c to mark this item complete. ~")
		}
	} else {
		itemStatus = doneStyle.Render(checkmark + " Completed on " + item.finished.Format("Jan 2, 2006"))

		itemStatus += "\n" + dimStyle.Render(estimateLine(item, ctx.timeline))
		if useDates {
			itemStatus += "\n" + dimStyle.Render(elapsedLine(item.actualWeeks(ctx.itemStart), ctx.timeline))
		}
		if active {
			itemStatus += "\n\n" + dimStyle.Render("-+ change date, shift: by week")
		}
	}

	// Progress block: shown between the description and the task list when the
	// item has tasks and is not yet complete.
	var progressBlock string
	if len(item.tasks) > 0 && item.finished.IsZero() {
		done := 0
		for i := range item.tasks {
			if item.tasks[i].completed {
				done++
			}
		}
		bar := renderProgressBar(max(10, width-6), float64(done)/float64(len(item.tasks)), active)
		progressBlock = bar + "\n" + milestoneStatusLine(item, ctx, max(10, width-6))
	}

	// Assemble the body as a flat list of logical lines, tracking which line
	// holds the cursor. A blank string entry is a spacer (matches the old
	// "\n\n" separators).
	var logical []bodyLine
	cursorLogical := -1
	addBlock := func(s string) {
		for _, l := range strings.Split(s, "\n") {
			logical = append(logical, bodyLine{text: l})
		}
	}
	addSpacer := func() { logical = append(logical, bodyLine{}) }

	for _, l := range titleLines {
		logical = append(logical, bodyLine{text: l})
	}
	if tl := targetLine(item, ctx, contentWidth); tl != "" {
		logical = append(logical, bodyLine{text: tl})
	}
	addSpacer()
	addBlock(desc)
	if progressBlock != "" {
		addSpacer()
		addBlock(progressBlock)
	}
	addSpacer()
	taskStart := len(logical)
	logical = append(logical, taskLines...)
	if cursorTaskLine >= 0 {
		cursorLogical = taskStart + cursorTaskLine
	}
	addSpacer()
	addBlock(itemStatus)

	// Expand each logical line into the display lines it actually occupies once
	// wrapped at the panel's content width, so long/multiline rows are counted
	// correctly.
	var display []string
	cursorDisplay := -1
	for i, ll := range logical {
		if i == cursorLogical {
			cursorDisplay = len(display)
		}
		display = append(display, ll.wrap(contentWidth)...)
	}

	// Window the display lines so the cursor row stays visible and the content
	// never overflows the panel (which would push the header off-screen).
	// viewHeight matches detailStyle's Height(h-5).
	viewHeight := height - 5
	if viewHeight > 0 && len(display) > viewHeight {
		start := 0
		if cursorDisplay >= 0 {
			start = max(cursorDisplay-viewHeight/2, 0)
		}
		end := start + viewHeight
		if end > len(display) {
			end = len(display)
			start = max(0, end-viewHeight)
		}
		display = display[start:end]
	}

	return strings.Join(display, "\n")
}

// true once the due date is behind us. Both sides are reduced to calendar
// dates, so the day something falls due does not count as past.
func isPastDue(endDate time.Time) bool {
	return civilDate(now()).After(civilDate(endDate))
}

// the target row under the title: the date flush left, its status flush right.
// Empty when the milestone has no target, so no blank is reserved for one.
func targetLine(item *milestone, ctx detailContext, contentWidth int) string {
	if item.target.IsZero() {
		return ""
	}
	left := targetStyle.Render(targetGlyph + " " + fmtTargetLongDate(item.target))
	return threeColumn(left, "", ctx.targetStatus, contentWidth)
}

func (d *detailViewModel) View(w, h int) string {
	body := getBody(d.item, d, w, h, d.ctx)
	return detailStyle(w, h, true).Render(body)
}

func detailViewInactive(it *milestone, w, h int, ctx detailContext) string {
	if it == nil {
		return ""
	}
	body := getBody(it, nil, w, h, ctx)
	return detailStyle(w, h, false).Render(body)
}
