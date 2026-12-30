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
		// A target already reached has no weeks left to spread points over, so
		// the pair would divide by nothing. Fall back to plain days, and call
		// the day it falls due late rather than neutral: the points are still
		// open.
		switch d := daysBetween(now(), it.target); {
		case d == 0:
			return targetBehindStyle.Render("Today"), true
		case d < 0:
			return dayDiffStatus(now(), it.target, false), true
		}
		return p.velocityPairStatus(idx), true
	default:
		return dayDiffStatus(now(), it.target, false), true
	}
}

// the day-count shape, shared by no-timeline mode, the velocity fallback and
// every finished milestone. from is the finish date, or today while the work
// is still open.
func dayDiffStatus(from, target time.Time, finished bool) string {
	days := daysBetween(from, target)
	prefix := ""
	if finished {
		prefix = checkmark + " "
	}
	switch {
	case days > 0:
		if finished {
			return targetAheadStyle.Render(fmt.Sprintf("%s%dd early", prefix, days))
		}
		return textStyle.Render(fmt.Sprintf("%dd", days))
	case days < 0:
		return targetBehindStyle.Render(fmt.Sprintf("%s%dd late", prefix, -days))
	case finished:
		return targetAheadStyle.Render(prefix + "On time")
	default:
		return textStyle.Render("Today")
	}
}

// weeks between the milestone's projected last week and the target's week.
func weeksOffStatus(projectedEnd, target time.Time) string {
	delta := daysBetween(weekStart(target), weekStart(projectedEnd)) / 7
	switch {
	case delta > 0:
		return targetBehindStyle.Render(fmt.Sprintf("%dw behind", delta))
	case delta < 0:
		return targetAheadStyle.Render(fmt.Sprintf("%dw ahead", -delta))
	default:
		return textStyle.Render("On track")
	}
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
func (p *project) velocityPairStatus(idx int) string {
	weeks := float64(daysBetween(now(), p.items[idx].target)) / 7
	req := float64(p.pointDistance(idx)) / weeks

	cur, ok, err := p.projectVelocity()
	if err != nil || !ok {
		return textStyle.Render(fmt.Sprintf("req %.1fΔp | ", req)) + dimStyle.Render("cur ?Δp")
	}

	style := textStyle
	switch {
	case cur-req >= 0.1:
		style = targetAheadStyle
	case cur-req <= -0.1:
		style = targetBehindStyle
	}
	return textStyle.Render(fmt.Sprintf("req %.1fΔp | ", req)) +
		style.Render(fmt.Sprintf("cur %.1fΔp", cur))
}

// the last day the planner currently draws the milestone at idx reaching. It
// is the milestone's own overrun that stretches it, not just the estimate, so
// a milestone already running late projects past its planned end rather than
// holding a date it cannot make.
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
		return start.AddDate(0, 0, p.items[idx].actualDuration(start)*7-1), true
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
