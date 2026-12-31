package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// @region test:target:keys -- TARGET KEY HANDLING + MODAL ROUND TRIP

// a planner over a real file, so persistence through the target modal can be
// checked on disk rather than only in memory.
func targetPlanner(t *testing.T) (*plannerViewModel, string) {
	t.Helper()
	dir := t.TempDir()
	fp := filepath.Join(dir, "ROADMAP.md")
	p := &project{
		filePath:  fp,
		name:      "Venice",
		startDate: mustDate(t, "Jun 1 2026"),
		items: []milestone{
			{title: "first", duration: 2},
			{title: "second", duration: 1},
		},
	}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	m, _ := makePlannerViewModel(p)
	return &m, fp
}

func send(t *testing.T, m *plannerViewModel, msg tea.Msg) tea.Msg {
	t.Helper()
	next, cmd := m.Update(msg)
	*m = next.(plannerViewModel)
	if cmd == nil {
		return nil
	}
	return cmd()
}

func TestPlannerTargetKey(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	t.Run("t on a milestone opens the modal", func(t *testing.T) {
		m, _ := targetPlanner(t)
		m.cursor = 1
		send(t, m, keyRunes("t"))
		if m.currentModal == nil {
			t.Fatal("no modal opened")
		}
		if _, ok := m.currentModal.(*dateModal); !ok {
			t.Fatalf("modal = %T, want *dateModal", m.currentModal)
		}
		if m.targetIdx != 0 {
			t.Errorf("targetIdx = %d, want 0", m.targetIdx)
		}
	})

	t.Run("t on the meta row does nothing", func(t *testing.T) {
		m, _ := targetPlanner(t)
		m.cursor = 0
		send(t, m, keyRunes("t"))
		if m.currentModal != nil {
			t.Errorf("modal = %T, want none", m.currentModal)
		}
		if m.targetIdx != -1 {
			t.Errorf("targetIdx = %d, want -1", m.targetIdx)
		}
	})

	t.Run("T opens the summary", func(t *testing.T) {
		m, _ := targetPlanner(t)
		m.cursor = 1
		send(t, m, keyRunes("T"))
		if _, ok := m.currentModal.(*targetSummaryModal); !ok {
			t.Fatalf("modal = %T, want *targetSummaryModal", m.currentModal)
		}
	})

	t.Run("the modal opens on the milestone's own target", func(t *testing.T) {
		m, _ := targetPlanner(t)
		want := date(2026, time.September, 9)
		m.prj.items[1].target = want
		m.cursor = 2
		send(t, m, keyRunes("t"))
		dm := m.currentModal.(*dateModal)
		if got := dm.date(); !got.Equal(want) {
			t.Errorf("modal date = %v, want %v", got, want)
		}
	})
}

func TestPlannerTargetRoundTrip(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	t.Run("saving writes the target to disk", func(t *testing.T) {
		m, fp := targetPlanner(t)
		m.cursor = 2
		send(t, m, keyRunes("t"))
		chosen := date(2026, time.July, 4)
		send(t, m, dateChosenMsg{date: chosen})

		if got := m.prj.items[1].target; !got.Equal(chosen) {
			t.Errorf("target = %v, want %v", got, chosen)
		}
		if m.targetIdx != -1 {
			t.Errorf("targetIdx = %d, want -1 after the modal closes", m.targetIdx)
		}
		if m.saveErr != nil {
			t.Fatalf("save failed: %v", m.saveErr)
		}
		data, err := os.ReadFile(fp)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "Target: Jul 4 2026") {
			t.Errorf("file is missing the target:\n%s", data)
		}
	})

	t.Run("clearing removes it", func(t *testing.T) {
		m, fp := targetPlanner(t)
		m.prj.items[0].target = date(2026, time.July, 4)
		m.cursor = 1
		send(t, m, keyRunes("t"))
		send(t, m, dateChosenMsg{cleared: true})

		if !m.prj.items[0].target.IsZero() {
			t.Errorf("target = %v, want zero", m.prj.items[0].target)
		}
		data, err := os.ReadFile(fp)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "Target:") {
			t.Errorf("file still carries a target:\n%s", data)
		}
	})

	t.Run("a date arriving with no modal open changes nothing", func(t *testing.T) {
		m, _ := targetPlanner(t)
		send(t, m, dateChosenMsg{date: date(2026, time.July, 4)})
		for i := range m.prj.items {
			if !m.prj.items[i].target.IsZero() {
				t.Errorf("item %d picked up a target", i)
			}
		}
	})

	t.Run("the target lands on the milestone the modal was opened for", func(t *testing.T) {
		m, _ := targetPlanner(t)
		m.cursor = 2
		send(t, m, keyRunes("t"))
		m.cursor = 1 // the cursor moves while the modal is up
		chosen := date(2026, time.July, 4)
		send(t, m, dateChosenMsg{date: chosen})

		if !m.prj.items[1].target.Equal(chosen) {
			t.Errorf("second milestone target = %v, want %v", m.prj.items[1].target, chosen)
		}
		if !m.prj.items[0].target.IsZero() {
			t.Error("first milestone picked up the target")
		}
	})
}

func TestDetailTargetKeys(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	newDetail := func(t *testing.T) detailViewModel {
		t.Helper()
		it := milestone{title: "A", duration: 2}
		return makeDetailViewModel(&it, 60, detailContext{timeline: timelineWeeks})
	}

	t.Run("t emits detailTargetMsg", func(t *testing.T) {
		d := newDetail(t)
		_, cmd := d.Update(keyRunes("t"))
		if cmd == nil {
			t.Fatal("no command")
		}
		if _, ok := cmd().(detailTargetMsg); !ok {
			t.Errorf("msg = %#v, want detailTargetMsg", cmd())
		}
	})

	t.Run("T emits detailTargetSummaryMsg", func(t *testing.T) {
		d := newDetail(t)
		_, cmd := d.Update(keyRunes("T"))
		if cmd == nil {
			t.Fatal("no command")
		}
		if _, ok := cmd().(detailTargetSummaryMsg); !ok {
			t.Errorf("msg = %#v, want detailTargetSummaryMsg", cmd())
		}
	})

	t.Run("neither key fires while editing a task", func(t *testing.T) {
		d := newDetail(t)
		d.mode = detailEditingTask
		for _, k := range []string{"t", "T"} {
			_, cmd := d.Update(keyRunes(k))
			if cmd == nil {
				continue
			}
			switch cmd().(type) {
			case detailTargetMsg, detailTargetSummaryMsg:
				t.Errorf("%q fired in editing mode", k)
			}
		}
	})

	t.Run("neither key fires while confirming", func(t *testing.T) {
		d := newDetail(t)
		d.mode = detailConfirming
		d.confirm = newConfirm(confirmDeleteItem, "Delete?")
		for _, k := range []string{"t", "T"} {
			_, cmd := d.Update(keyRunes(k))
			if cmd == nil {
				continue
			}
			switch cmd().(type) {
			case detailTargetMsg, detailTargetSummaryMsg:
				t.Errorf("%q fired in confirming mode", k)
			}
		}
	})
}

func TestPlannerHandlesDetailTargetMessages(t *testing.T) {
	withWidth(t, 120)
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()

	m, _ := targetPlanner(t)
	m.cursor = 2
	m.gotoDetail()

	send(t, m, detailTargetMsg{})
	if _, ok := m.currentModal.(*dateModal); !ok {
		t.Fatalf("modal = %T, want *dateModal", m.currentModal)
	}
	if m.targetIdx != 1 {
		t.Errorf("targetIdx = %d, want 1", m.targetIdx)
	}

	chosen := date(2026, time.July, 4)
	send(t, m, dateChosenMsg{date: chosen})
	if !m.prj.items[1].target.Equal(chosen) {
		t.Errorf("target = %v, want %v", m.prj.items[1].target, chosen)
	}
	// The open pane must pick the new status up rather than keep a stale one.
	if m.detail == nil || m.detail.ctx.targetStatus == "" {
		t.Error("detail context was not refreshed with the new target status")
	}

	send(t, m, detailTargetSummaryMsg{})
	if _, ok := m.currentModal.(*targetSummaryModal); !ok {
		t.Fatalf("modal = %T, want *targetSummaryModal", m.currentModal)
	}
}

func TestHelpModalsListTargetKeys(t *testing.T) {
	for _, m := range []*helpModal{newPlannerHelpModal(timelineWeeks), newDetailHelpModal()} {
		v := plain(m.View())
		for _, want := range []string{"t / T", "set target / summary"} {
			if !strings.Contains(v, want) {
				t.Errorf("help is missing %q:\n%s", want, v)
			}
		}
	}
}

func TestHelpModalsStillFitACommonTerminal(t *testing.T) {
	// modalView crops the composite to cfg.wh without a word, taking the
	// border, the title and the hint before it takes a row. The planner help
	// has to stay inside the 24 rows a default terminal gives.
	const common = 24
	lines := len(strings.Split(newPlannerHelpModal(timelineWeeks).View(), "\n"))
	if lines > common {
		t.Errorf("the planner help renders %d lines, past a %d-row terminal", lines, common)
	}
}
