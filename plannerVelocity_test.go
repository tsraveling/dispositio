package main

import (
	"strconv"
	"strings"
	"testing"
)

func velPlanner(t *testing.T, p *project) plannerViewModel {
	t.Helper()
	withWidth(t, 100)
	cfg.updateWH(60)
	m, _ := makePlannerViewModel(p)
	return m
}

// The planner's chrome: the pace under the title, and the projection below the
// last milestone.
func TestPlannerVelocityChrome(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "open", duration: 3},
	)
	out := plain(velPlanner(t, p).plannerView())

	if !strings.Contains(out, "Project Velocity: 1.0 points per week") {
		t.Errorf("want the pace line in:\n%s", out)
	}
	if !strings.Contains(out, "Projected Completion Date: ") {
		t.Errorf("want the projection row in:\n%s", out)
	}
	if strings.Contains(out, "Projected Completion Date: ?") {
		t.Errorf("projection should be known here:\n%s", out)
	}
}

func TestPlannerVelocityChromeUnknown(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "open", duration: 3})
	out := plain(velPlanner(t, p).plannerView())

	if !strings.Contains(out, "Project Velocity: ?") {
		t.Errorf("want an unknown pace in:\n%s", out)
	}
	if !strings.Contains(out, "Projected Completion Date: ?") {
		t.Errorf("want an unknown projection in:\n%s", out)
	}
}

// Neither line belongs in the other two modes.
func TestPlannerChromeAbsentOutsideVelocityMode(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	for _, mode := range []timelineMode{timelineWeeks, timelineNone} {
		p := velProject(t, milestone{title: "open", duration: 3})
		p.timeline = mode
		out := plain(velPlanner(t, p).plannerView())
		if strings.Contains(out, "Project Velocity") {
			t.Errorf("%v mode shows a pace line:\n%s", mode, out)
		}
		if strings.Contains(out, "Projected Completion") {
			t.Errorf("%v mode shows a projection:\n%s", mode, out)
		}
	}
}

// Every milestone renders exactly its point estimate in rows, finished ones
// included, and no overdue glyph appears.
func TestPlannerVelocityRowCounts(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 29 2026"))()
	p := velProject(t,
		milestone{title: "alpha", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "beta", duration: 3},
		milestone{title: "gamma", duration: 1},
	)
	out := plain(velPlanner(t, p).plannerView())

	// 2 + 3 + 1 rows: three titles and three continuation markers.
	if got := strings.Count(out, "⚬"); got != 3 {
		t.Errorf("continuation rows = %d, want 3 in:\n%s", got, out)
	}
	if strings.Contains(out, "⚠") {
		t.Errorf("velocity mode must not flag overdue rows:\n%s", out)
	}
	for _, title := range []string{"alpha", "beta", "gamma"} {
		if !strings.Contains(out, title) {
			t.Errorf("milestone %q missing from:\n%s", title, out)
		}
	}
}

// Shift+L and Shift+H walk the ladder in velocity mode and count weeks
// elsewhere.
func TestPlannerResizeItemPerMode(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()

	vel := velProject(t, milestone{title: "a", duration: 3})
	vm := velPlanner(t, vel)
	vm.prj.filePath = t.TempDir() + "/ROADMAP.md"
	vm.cursor = 1
	vm.resizeItem(1)
	if got := vm.prj.items[0].duration; got != 5 {
		t.Errorf("after L in velocity mode: %d, want 5", got)
	}
	vm.resizeItem(-1)
	vm.resizeItem(-1)
	if got := vm.prj.items[0].duration; got != 2 {
		t.Errorf("after two H in velocity mode: %d, want 2", got)
	}
	for range 10 {
		vm.resizeItem(1)
	}
	if got := vm.prj.items[0].duration; got != 13 {
		t.Errorf("velocity resize should clamp at 13, got %d", got)
	}
	for range 10 {
		vm.resizeItem(-1)
	}
	if got := vm.prj.items[0].duration; got != 1 {
		t.Errorf("velocity resize should clamp at 1, got %d", got)
	}

	wk := velProject(t, milestone{title: "a", duration: 3})
	wk.timeline = timelineWeeks
	wm := velPlanner(t, wk)
	wm.prj.filePath = t.TempDir() + "/ROADMAP.md"
	wm.cursor = 1
	wm.resizeItem(1)
	if got := wm.prj.items[0].duration; got != 4 {
		t.Errorf("after L in weeks mode: %d, want 4", got)
	}
	for range 10 {
		wm.resizeItem(-1)
	}
	if got := wm.prj.items[0].duration; got != 1 {
		t.Errorf("weeks resize should clamp at 1, got %d", got)
	}
}

// The resize keys never touch the project meta row.
func TestPlannerResizeIgnoresMetaRow(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "a", duration: 3})
	m := velPlanner(t, p)
	m.cursor = 0
	m.resizeItem(1)
	if got := m.prj.items[0].duration; got != 3 {
		t.Errorf("duration changed from the meta row: %d", got)
	}
}

// Switching into velocity mode re-estimates onto the ladder; switching out
// leaves the numbers alone.
func TestSettingsSwitchAppliesLadder(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "a", duration: 6}, milestone{title: "b", duration: 20})
	p.timeline = timelineWeeks
	m := velPlanner(t, p)
	m.prj.filePath = t.TempDir() + "/ROADMAP.md"

	out, _ := m.Update(settingsSavedMsg{startDate: p.startDate, timeline: timelineVelocity})
	m = out.(plannerViewModel)
	if got := []int{m.prj.items[0].duration, m.prj.items[1].duration}; got[0] != 5 || got[1] != 13 {
		t.Errorf("durations after switch = %v, want [5 13]", got)
	}

	out, _ = m.Update(settingsSavedMsg{startDate: p.startDate, timeline: timelineWeeks})
	m = out.(plannerViewModel)
	if got := m.prj.items[0].duration; got != 5 {
		t.Errorf("switching out should not re-estimate: %d", got)
	}
}

// The warning only appears where it is true.
func TestSettingsLadderWarning(t *testing.T) {
	offLadder := &project{items: []milestone{{duration: 6}}}
	onLadder := &project{items: []milestone{{duration: 5}}}

	m := newSettingsModal(offLadder)
	if m.warnsAboutLadder() {
		t.Error("no warning before Velocity is selected")
	}
	m.timeline = timelineVelocity
	if !m.warnsAboutLadder() {
		t.Error("want a warning when switching an off-ladder project to Velocity")
	}
	if !strings.Contains(plain(m.View()), "1/2/3/5/8/13") {
		t.Errorf("warning missing from the modal:\n%s", plain(m.View()))
	}

	clean := newSettingsModal(onLadder)
	clean.timeline = timelineVelocity
	if clean.warnsAboutLadder() {
		t.Error("nothing would move, so no warning")
	}

	already := newSettingsModal(&project{timeline: timelineVelocity, items: []milestone{{duration: 6}}})
	already.timeline = timelineVelocity
	if already.warnsAboutLadder() {
		t.Error("already in velocity mode, so no warning")
	}
}

// The help modal names the resize key for the mode in play.
func TestPlannerHelpResizeWording(t *testing.T) {
	vel := plain(newPlannerHelpModal(timelineVelocity).View())
	if !strings.Contains(vel, "change size") {
		t.Errorf("want \"change size\" in velocity help:\n%s", vel)
	}
	if strings.Contains(vel, "change duration") {
		t.Errorf("velocity help should not say duration:\n%s", vel)
	}
	for _, mode := range []timelineMode{timelineWeeks, timelineNone} {
		out := plain(newPlannerHelpModal(mode).View())
		if !strings.Contains(out, "change duration") {
			t.Errorf("want \"change duration\" for %v:\n%s", mode, out)
		}
	}
}

// The resize keys reach resizeItem through the normal key path.
func TestPlannerResizeKeysRouted(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "a", duration: 3})
	m := velPlanner(t, p)
	m.prj.filePath = t.TempDir() + "/ROADMAP.md"
	m.cursor = 1

	out, _ := m.Update(keyRunes("L"))
	m = out.(plannerViewModel)
	if got := m.prj.items[0].duration; got != 5 {
		t.Errorf("after the L key: %d, want 5", got)
	}
	out, _ = m.Update(keyRunes("H"))
	m = out.(plannerViewModel)
	if got := m.prj.items[0].duration; got != 3 {
		t.Errorf("after the H key: %d, want 3", got)
	}
}

// Velocity mode survives a trip through the file and back.
func TestVelocityModeFileRoundTrip(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "alpha", duration: 5, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "beta", duration: 1},
	)
	rendered := renderProject(*p)
	if !strings.Contains(rendered, "Timeline: Velocity") {
		t.Fatalf("mode missing from the file:\n%s", rendered)
	}
	if !strings.Contains(rendered, "# alpha (5)") {
		t.Errorf("point estimate missing from the file:\n%s", rendered)
	}

	var back project
	parseProject(rendered, &back)
	if back.timeline != timelineVelocity {
		t.Errorf("mode = %v, want Velocity", back.timeline)
	}
	if back.items[0].duration != 5 || back.items[1].duration != 1 {
		t.Errorf("durations = %d, %d, want 5, 1", back.items[0].duration, back.items[1].duration)
	}
}

// @region plannerVelocity:floating -- PINNED PROJECTION

// a velocity project tall enough to overflow any test window
func tallVelProject(t *testing.T, n int) *project {
	t.Helper()
	items := make([]milestone, 0, n)
	for i := range n {
		items = append(items, milestone{title: "item " + strconv.Itoa(i), duration: 3})
	}
	return velProject(t, items...)
}

// the projection holds the bottom of the column, with a rule above it while
// rows run past the fold
func TestPlannerVelocityFloatingFooter(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	withWindow(t, 100, 24)
	m, _ := makePlannerViewModel(tallVelProject(t, 20))
	m.cursor = 1

	out := plain(m.plannerView())
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")

	if len(lines) != cfg.wh {
		t.Fatalf("view is %d lines, want %d:\n%s", len(lines), cfg.wh, out)
	}
	if !strings.Contains(lines[len(lines)-1], "Projected Completion Date: ") {
		t.Errorf("want the projection on the last line, got %q:\n%s", lines[len(lines)-1], out)
	}
	if !strings.Contains(lines[len(lines)-2], "─") {
		t.Errorf("want a rule above the projection, got %q:\n%s", lines[len(lines)-2], out)
	}
	if !strings.Contains(out, "Project Velocity: ") {
		t.Errorf("want the pinned pace line in:\n%s", out)
	}
	if got := countRuleLines(lines); got != 1 {
		t.Errorf("want only the lower rule at the top of the list, got %d:\n%s", got, out)
	}
}

// at the end of the list nothing is cut off below, so the footer's reserved
// line stays blank
func TestPlannerVelocityNoFooterRuleAtEnd(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	withWindow(t, 100, 24)
	m, _ := makePlannerViewModel(tallVelProject(t, 20))
	m.cursor = len(m.prj.items)

	out := plain(m.plannerView())
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")

	if len(lines) != cfg.wh {
		t.Fatalf("view is %d lines, want %d:\n%s", len(lines), cfg.wh, out)
	}
	if !strings.Contains(lines[len(lines)-1], "Projected Completion Date: ") {
		t.Errorf("want the projection on the last line, got %q:\n%s", lines[len(lines)-1], out)
	}
	if strings.TrimSpace(lines[len(lines)-2]) != "" {
		t.Errorf("want a blank slot above the projection, got %q:\n%s", lines[len(lines)-2], out)
	}
	if got := countRuleLines(lines); got != 1 {
		t.Errorf("want only the upper rule, got %d rule lines:\n%s", got, out)
	}
}

// how many of the view's lines are a chrome divider
func countRuleLines(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, "─") {
			n++
		}
	}
	return n
}

// a velocity project that fits keeps the projection flowing after the last row
func TestPlannerVelocityFooterFlowsWhenContentFits(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	withWindow(t, 100, 60)
	m, _ := makePlannerViewModel(velProject(t, milestone{title: "open", duration: 3}))

	out := plain(m.plannerView())
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")

	if strings.Contains(out, "─") {
		t.Errorf("want no rule when everything fits:\n%s", out)
	}
	if len(lines) >= cfg.wh {
		t.Errorf("view is %d lines, want fewer than %d", len(lines), cfg.wh)
	}
	if !strings.Contains(lines[len(lines)-1], "Projected Completion Date: ") {
		t.Errorf("want the projection last, got %q:\n%s", lines[len(lines)-1], out)
	}
}

// Below the minimum scroll region the chrome stops floating and the whole
// column windows, as it did before. The trimmed header only leaves that
// little room once the velocity footer takes its two lines as well.
func TestPlannerVelocityShortTerminalFallback(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	withWindow(t, 100, 10)
	m, _ := makePlannerViewModel(tallVelProject(t, 20))
	m.cursor = 15

	out := plain(m.plannerView())
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")

	if len(lines) != cfg.wh {
		t.Fatalf("view is %d lines, want %d:\n%s", len(lines), cfg.wh, out)
	}
	if countRuleLines(lines) != 0 {
		t.Errorf("want no rule in the fallback layout:\n%s", out)
	}
	if strings.Contains(out, "Began ") {
		t.Errorf("the header should scroll away in the fallback layout:\n%s", out)
	}
	if !strings.Contains(out, "item 15") {
		t.Errorf("want the cursor row in view:\n%s", out)
	}
}
