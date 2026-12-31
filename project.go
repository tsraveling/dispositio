package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// @region data:model -- MILESTONE/TASK/PROJECT TYPES

type project struct {
	filePath  string
	name      string
	startDate time.Time // zero value means unset
	items     []milestone
	timeline  timelineMode
}

type milestone struct {
	title       string
	duration    int // in weeks
	description string
	tasks       []task
	finished    time.Time
	target      time.Time // zero unless a target date is set
}

type task struct {
	title       string
	completed   bool
	completedOn time.Time // zero unless completed
	subtasks    []subtask
	open        bool // ui only
}

type subtask struct {
	title       string
	completed   bool
	completedOn time.Time // zero unless completed
}

type taskStatus struct {
	total int
	done  int
}

// how milestones map onto calendar time.
type timelineMode int

const (
	timelineWeeks    timelineMode = iota // default; not written to file
	timelineNone                         // durations kept, dates decorative
	timelineVelocity                     // durations are points; dates projected
	timelineModeCount
)

// @region data:methods -- METHODS BY TYPE

// SECTION: Task methods

// a task with no subtasks is trivially done.
func (t task) allSubtasksDone() bool {
	for _, st := range t.subtasks {
		if !st.completed {
			return false
		}
	}
	return true
}

func (t task) completedSubtasks() int {
	n := 0
	for _, st := range t.subtasks {
		if st.completed {
			n++
		}
	}
	return n
}

func (t task) incompleteSubtasks() int {
	return len(t.subtasks) - t.completedSubtasks()
}

// SECTION: Milestone methods

// e.g. "(3.14)" for a completed item, "" if not finished.
func (i *milestone) dateString() string {
	if i.finished.IsZero() {
		return ""
	}
	return fmt.Sprintf("(%d.%d)", int(i.finished.Month()), i.finished.Day())
}

func (i *milestone) isFinished() bool {
	return !i.finished.IsZero()
}

func (i *milestone) getTaskStatus() taskStatus {
	done := 0
	for _, t := range i.tasks {
		if t.completed {
			done += 1
		}
	}
	return taskStatus{total: len(i.tasks), done: done}
}

// weeks from itemStart to the item's end (finished date, or today if still in
// progress). Both ends are reduced to calendar dates, so the count turns over
// at local midnight.
//
// Whole elapsed spans, so the Monday that opens a week still counts as the
// week before. weeksInto counts the same stretch as the week you are in. See
// ANVIL.md: the two disagree every Monday.
func (i *milestone) actualWeeks(itemStart time.Time) int {
	end := i.finished
	if end.IsZero() {
		end = now()
	}
	days := daysBetween(civilDate(itemStart), civilDate(end))
	weeks := days / 7
	if days%7 > 0 {
		weeks++
	}
	return weeks
}

func (i *milestone) actualDuration(itemStart time.Time) int {
	return max(i.duration, i.actualWeeks(itemStart))
}

// weeks this item occupies on the timeline, matching the planner's
// row count. Completed items that finished early
// occupy fewer weeks than planned; in-progress overruns extend. The week
// containing the finished date is counted, so finishing on a Monday gives
// the rest of that week as margin before the next item begins.
func (i *milestone) weeksRendered(itemStart time.Time) int {
	if i.finished.IsZero() {
		return i.actualDuration(itemStart)
	}
	days := daysBetween(civilDate(itemStart), civilDate(i.finished))
	if days < 0 {
		return 1
	}
	weeks := days/7 + 1
	if ad := i.actualDuration(itemStart); weeks > ad {
		weeks = ad
	}
	return weeks
}

// SECTION: Project methods

// true if the item at idx is the first non-completed item — i.e. the
// one actively being worked on.
func (p *project) isCurrent(idx int) bool {
	for i, it := range p.items {
		if it.finished.IsZero() {
			return i == idx
		}
	}
	return false
}

// the Monday on which the given item (by index) begins.
// For completed items that ran past their planned duration, the actual weeks
// taken push subsequent items forward.
func (p *project) itemStartDate(idx int) time.Time {
	monday := p.startMonday()
	if p.timeline == timelineVelocity {
		spans, ok := p.velocityLayout()
		if !ok || idx < 0 || idx >= len(spans) {
			return monday
		}
		start := monday.AddDate(0, 0, int(spans[idx].start)*7)
		// The layout clamps a milestone dated out of order forward to keep the
		// column moving, which can push a finished one past its own finish.
		// Elapsed time would then come out negative.
		if fin := p.items[idx].finished; !fin.IsZero() && start.After(weekStart(fin)) {
			return weekStart(fin)
		}
		return start
	}
	weekRow := 0
	for i, it := range p.items {
		if i == idx {
			break
		}
		start := monday.AddDate(0, 0, weekRow*7)
		weekRow += it.weeksRendered(start)
	}
	return monday.AddDate(0, 0, weekRow*7)
}

func (p *project) save() error {
	return saveProject(*p)
}

// SECTION: TimelineMode methods

func (t timelineMode) String() string {
	switch t {
	case timelineNone:
		return "None"
	case timelineVelocity:
		return "Velocity"
	default:
		return "Weeks"
	}
}

// anything unrecognised is Weeks, the mode absent from the file.
func parseTimelineMode(s string) timelineMode {
	switch v := strings.TrimSpace(s); {
	case strings.EqualFold(v, "None"):
		return timelineNone
	case strings.EqualFold(v, "Velocity"):
		return timelineVelocity
	}
	return timelineWeeks
}

//SECTION: Date formats and task completion
// @region data:stamp -- DATE FORMATS + TASK COMPLETION STAMPS

const dateFormat = "Jan 2 2006"

const completionDateFormat = "01.02.06"

// Matches the ` [mm.dd.yy]` stamp at the end of a task line.
var completionDateRe = regexp.MustCompile(`\s*\[(\d{2}\.\d{2}\.\d{2})\]\s*$`)

func readDate(s string) (time.Time, error) {
	return time.Parse(dateFormat, s)
}

func writeDate(t time.Time) string {
	return t.Format(dateFormat)
}

// splits a trailing completion stamp off a title. Returns the title unchanged
// and a zero time when there is no stamp.
func splitCompletionDate(s string) (string, time.Time) {
	m := completionDateRe.FindStringSubmatch(s)
	if m == nil {
		return s, time.Time{}
	}
	t, err := time.Parse(completionDateFormat, m[1])
	if err != nil {
		return s, time.Time{}
	}
	return strings.TrimRight(s[:len(s)-len(m[0])], " \t"), t
}

func formatCompletionDate(t time.Time) string {
	return " [" + t.Format(completionDateFormat) + "]"
}

// the title as it is written to the file: stamped when the item is complete
// and carries a date.
func stampedTitle(title string, completed bool, on time.Time) string {
	if completed && !on.IsZero() {
		return title + formatCompletionDate(on)
	}
	return title
}

// @region data:parse -- MARKDOWN PARSE (load)

// Matches e.g. `abcd (1)` -> `(1)`
var durationRe = regexp.MustCompile(`\((\d+)\)\s*$`)

// extracts key-value pairs from a fenced code block.
// Returns the map and the number of lines consumed (0 if no block found).
func parseCodeBlock(lines []string) (map[string]string, int) {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "```" {
		return nil, 0
	}
	m := make(map[string]string)
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "```" {
			return m, i + 1
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	// Unterminated block — ignore it
	return nil, 0
}

func parseProject(content string, prj *project) {
	// A file edited on Windows arrives with CRLF. Left alone, the CR rides
	// along inside every title and gets written back mid-line.
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")

	// Leading code block holds project metadata
	if meta, consumed := parseCodeBlock(lines); consumed > 0 {
		if v, ok := meta["Project Name"]; ok {
			prj.name = v
		}
		if v, ok := meta["Project Start"]; ok {
			if t, err := readDate(v); err == nil {
				prj.startDate = t
			}
		}
		if v, ok := meta["Timeline"]; ok {
			prj.timeline = parseTimelineMode(v)
		}

		lines = lines[consumed:]
	}

	prj.items = parseItems(lines)
}

func parseItems(lines []string) []milestone {
	var items []milestone
	var cur *milestone

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		// H1 starts a new item
		if strings.HasPrefix(line, "# ") {
			if cur != nil {
				cur.description = strings.TrimSpace(cur.description)
				items = append(items, *cur)
			}

			title := strings.TrimPrefix(line, "# ")
			duration := 1
			if m := durationRe.FindStringSubmatch(title); m != nil {
				duration, _ = strconv.Atoi(m[1])
				title = strings.TrimSpace(title[:len(title)-len(m[0])])
			}

			cur = &milestone{title: title, duration: duration}

			// Check for item metadata code block (Finished date)
			if i+1 < len(lines) {
				if meta, consumed := parseCodeBlock(lines[i+1:]); consumed > 0 {
					if v, ok := meta["Finished"]; ok {
						if t, err := readDate(v); err == nil {
							cur.finished = t
						}
					}
					if v, ok := meta["Target"]; ok {
						if t, err := readDate(v); err == nil {
							cur.target = t
						}
					}
					i += consumed
				}
			}
			continue
		}

		if cur == nil {
			continue
		}

		// Skip blockquote lines immediately after title (before description/tasks);
		// these contain generated metadata like dates and weeks, used for reading
		// the file in e.g. Obsidian.
		if strings.HasPrefix(line, "> ") && cur.description == "" && len(cur.tasks) == 0 {
			continue
		}

		if strings.HasPrefix(line, "- [ ] ") || strings.HasPrefix(line, "- [x] ") {
			completed := strings.HasPrefix(line, "- [x] ")
			title := strings.TrimPrefix(line, "- [ ] ")
			if completed {
				title = strings.TrimPrefix(line, "- [x] ")
			}
			var doneOn time.Time
			if completed {
				title, doneOn = splitCompletionDate(title)
			}
			t := task{title: title, completed: completed, completedOn: doneOn}
			// Consume indented checklist lines as subtasks
			for i+1 < len(lines) {
				next := lines[i+1]
				indented := len(next) > 0 && (next[0] == ' ' || next[0] == '\t')
				trimmed := strings.TrimLeft(next, " \t")
				if indented && (strings.HasPrefix(trimmed, "- [ ] ") || strings.HasPrefix(trimmed, "- [x] ")) {
					subCompleted := strings.HasPrefix(trimmed, "- [x] ")
					subTitle := strings.TrimPrefix(trimmed, "- [ ] ")
					if subCompleted {
						subTitle = strings.TrimPrefix(trimmed, "- [x] ")
					}
					var subDoneOn time.Time
					if subCompleted {
						subTitle, subDoneOn = splitCompletionDate(subTitle)
					}
					t.subtasks = append(t.subtasks, subtask{title: subTitle, completed: subCompleted, completedOn: subDoneOn})
					i++
				} else {
					break
				}
			}
			cur.tasks = append(cur.tasks, t)
			continue
		}

		// Description text (only before tasks start)
		if len(cur.tasks) == 0 {
			if cur.description == "" && line == "" {
				continue // skip leading blank lines
			}
			if cur.description != "" {
				cur.description += "\n"
			}
			cur.description += line
		}
	}

	if cur != nil {
		cur.description = strings.TrimSpace(cur.description)
		items = append(items, *cur)
	}

	return items
}

func loadProject(fp string) (*project, error) {
	data, err := os.ReadFile(fp)
	if err != nil {
		return nil, err
	}

	prj := project{filePath: fp}
	parseProject(string(data), &prj)

	if prj.startDate.IsZero() {
		prj.startDate = now()
	}

	// Velocity mode reads duration as points, so the file and the screen would
	// otherwise disagree about a hand-edited off-ladder estimate.
	if prj.timeline == timelineVelocity {
		prj.applyPointLadder()
	}

	return &prj, nil
}

// @region data:save -- MARKDOWN SERIALIZE (save)

// serializes a map into a fenced code block string.
// Keys are written in the order provided.
func writeCodeBlock(keys []string, m map[string]string) string {
	var b strings.Builder
	b.WriteString("```\n")
	for _, k := range keys {
		if v, ok := m[k]; ok {
			b.WriteString(k + ": " + v + "\n")
		}
	}
	b.WriteString("```\n")
	return b.String()
}

// serializes a project to its markdown representation.
func renderProject(p project) string {
	var b strings.Builder

	if p.name != "" || !p.startDate.IsZero() || p.timeline != timelineWeeks {
		meta := make(map[string]string)
		var keys []string

		if p.name != "" {
			keys = append(keys, "Project Name")
			meta["Project Name"] = p.name
		}

		if !p.startDate.IsZero() {
			keys = append(keys, "Project Start")
			meta["Project Start"] = writeDate(p.startDate)
		}

		if p.timeline != timelineWeeks {
			keys = append(keys, "Timeline")
			meta["Timeline"] = p.timeline.String()
		}
		b.WriteString(writeCodeBlock(keys, meta))
		b.WriteString("\n")
	}

	for i, it := range p.items {
		if i > 0 {
			b.WriteString("\n")
		}

		if it.duration != 1 {
			b.WriteString("# " + it.title + " (" + strconv.Itoa(it.duration) + ")\n")
		} else {
			b.WriteString("# " + it.title + "\n")
		}

		if !it.finished.IsZero() || !it.target.IsZero() {
			meta := make(map[string]string)
			var keys []string
			if !it.finished.IsZero() {
				keys = append(keys, "Finished")
				meta["Finished"] = writeDate(it.finished)
			}
			if !it.target.IsZero() {
				keys = append(keys, "Target")
				meta["Target"] = writeDate(it.target)
			}
			b.WriteString(writeCodeBlock(keys, meta))
		}

		if it.description != "" {
			b.WriteString("\n" + it.description + "\n")
		}

		if len(it.tasks) > 0 {
			b.WriteString("\n")
			for _, t := range it.tasks {
				checkbox := "- [ ] "
				if t.completed {
					checkbox = "- [x] "
				}
				b.WriteString(checkbox + stampedTitle(t.title, t.completed, t.completedOn) + "\n")
				for _, st := range t.subtasks {
					subbox := "- [ ] "
					if st.completed {
						subbox = "- [x] "
					}
					b.WriteString("  " + subbox + stampedTitle(st.title, st.completed, st.completedOn) + "\n")
				}
			}
		}
	}

	return b.String()
}

func saveProject(p project) error {
	return os.WriteFile(p.filePath, []byte(renderProject(p)), 0644)
}
