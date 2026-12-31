package main

import (
	"fmt"
	"math"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// @region data:target -- TARGET STATUS CELL

var (
	targetAheadStyle  = lipgloss.NewStyle().Foreground(doneColor)
	targetBehindStyle = lipgloss.NewStyle().Foreground(errorColor)
)

// the pre-styled status cell for the milestone at idx, and whether it has a
// target at all. Styled here rather than at the call site because the summary
// modal and the detail pane both want the same cell, and only this function
// knows which half of the velocity pair is in trouble.
func (p *project) targetStatus(idx int) (string, bool) {
	if idx < 0 || idx >= len(p.items) {
		return "", false
	}
	it := &p.items[idx]
	if it.target.IsZero() {
		return "", false
	}

	// Once the work has landed, the projection has nothing left to say: every
	// mode reports how the finish compared with the target.
	if it.isFinished() {
		return dayDiffStatus(it.finished, it.target, true), true
	}

	switch p.timeline {
	case timelineWeeks:
		end, ok := p.projectedEnd(idx)
		if !ok {
			return textStyle.Render("On track"), true
		}
		return weeksOffStatus(end, it.target), true
	case timelineVelocity:
		// A target already reached falls back to plain days. Due today reads
		// late here rather than neutral, unlike the other modes: the points
		// are still open.
		d := daysUntil(it.target)
		switch {
		case d == 0:
			return targetBehindStyle.Render("Today"), true
		case d < 0:
			return dayDiffStatus(now(), it.target, false), true
		}
		return p.velocityPairStatus(idx, d), true
	default:
		return dayDiffStatus(now(), it.target, false), true
	}
}

// the day-count shape, shared by no-timeline mode, the velocity fallback and
// every finished milestone. from is the finish date, or today while the work
// is still open.
func dayDiffStatus(from, target time.Time, finished bool) string {
	days := daysBetween(civilDate(from), civilDate(target))
	text, style := dayDiffCell(days, finished)
	return style.Render(text)
}

// the day-count cell's words and its verdict, kept apart from rendering so a
// test can assert the verdict: lipgloss drops colour outside a terminal.
func dayDiffCell(days int, finished bool) (string, lipgloss.Style) {
	prefix := ""
	if finished {
		prefix = checkmark + " "
	}
	switch {
	case days > 0 && finished:
		return fmt.Sprintf("%s%dd early", prefix, days), targetAheadStyle
	case days > 0:
		return fmt.Sprintf("%dd", days), textStyle
	case days < 0:
		return fmt.Sprintf("%s%dd late", prefix, -days), targetBehindStyle
	case finished:
		return prefix + "On time", targetAheadStyle
	default:
		return "Today", textStyle
	}
}

// weeks between the milestone's projected last week and the target's week.
func weeksOffStatus(projectedEnd, target time.Time) string {
	delta := daysBetween(weekStart(target), weekStart(projectedEnd)) / 7
	text, style := weeksOffCell(delta)
	return style.Render(text)
}

// a positive delta means the projection lands past the target.
func weeksOffCell(delta int) (string, lipgloss.Style) {
	switch {
	case delta > 0:
		return fmt.Sprintf("%dw behind", delta), targetBehindStyle
	case delta < 0:
		return fmt.Sprintf("%dw ahead", -delta), targetAheadStyle
	default:
		return "On track", textStyle
	}
}

// whole days from today to target, negative once the target is past.
func daysUntil(target time.Time) int {
	return daysBetween(civilDate(now()), civilDate(target))
}

// open points between the current milestone and the one at idx, inclusive.
// Finished milestones inside that span contribute nothing: their points are
// already spent.
func (p *project) pointDistance(idx int) int {
	if idx < 0 || idx >= len(p.items) {
		return 0
	}
	total := 0
	for i := 0; i <= idx; i++ {
		if p.items[i].isFinished() {
			continue
		}
		total += max(1, p.items[i].duration)
	}
	return total
}

// the req/cur pair. Only the cur half carries a verdict; req is what the plan
// demands and is not itself good or bad.
// days must be the same reading that cleared the caller's guard: a second
// clock read could land past midnight and divide by zero.
func (p *project) velocityPairStatus(idx, days int) string {
	weeks := float64(days) / 7
	req := float64(p.pointDistance(idx)) / weeks

	cur, ok, err := p.projectVelocity()
	if err != nil || !ok {
		return textStyle.Render(fmt.Sprintf("req %.1fΔp | ", req)) + dimStyle.Render("cur ?Δp")
	}

	return textStyle.Render(fmt.Sprintf("req %.1fΔp | ", req)) +
		velocityBandStyle(cur, req).Render(fmt.Sprintf("cur %.1fΔp", cur))
}

// the verdict on the cur half of the pair, judged on the two numbers as the
// pair displays them. A raw difference of exactly 0.1 lands either side of the
// line depending on binary rounding.
func velocityBandStyle(cur, req float64) lipgloss.Style {
	switch d := math.Round(cur*10) - math.Round(req*10); {
	case d >= 1:
		return targetAheadStyle
	case d <= -1:
		return targetBehindStyle
	default:
		return textStyle
	}
}

// the last day the planner currently draws the milestone at idx reaching. An
// overrun stretches it past the estimate.
//
// False in no-timeline mode, which projects nothing, and in velocity mode
// before anything has finished and set a pace.
func (p *project) projectedEnd(idx int) (time.Time, bool) {
	if idx < 0 || idx >= len(p.items) {
		return time.Time{}, false
	}
	switch p.timeline {
	case timelineWeeks:
		start := p.itemStartDate(idx)
		it := &p.items[idx]
		// A finished milestone stops at the week it landed in, which is the
		// count the planner draws. An open one runs to the later of its
		// planned last week and the week it is actually in: actualDuration
		// counts whole elapsed spans, so on the Monday that opens a week it
		// reports the week before and the end would land in the past.
		weeks := it.weeksRendered(start)
		if !it.isFinished() {
			weeks = max(it.duration, weeksInto(start))
		}
		return start.AddDate(0, 0, weeks*7-1), true
	case timelineVelocity:
		spans, ok := p.velocityLayout()
		if !ok {
			return time.Time{}, false
		}
		// A span's end is exclusive, so the work lands the day before it, the
		// same convention projectedCompletion uses.
		days := max(0, int(math.Round(spans[idx].end()*7))-1)
		return p.startMonday().AddDate(0, 0, days), true
	}
	return time.Time{}, false
}

// the date the target modal opens on for the milestone at idx: its own target,
// else its projected last day, else a week out.
func (p *project) defaultTarget(idx int) time.Time {
	if idx >= 0 && idx < len(p.items) && !p.items[idx].target.IsZero() {
		return p.items[idx].target
	}
	if end, ok := p.projectedEnd(idx); ok {
		return end
	}
	return now().AddDate(0, 0, 7)
}
