package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// @region detail:status -- MILESTONE STATUS LINE

var textStyle = lipgloss.NewStyle().Foreground(textColor)

// rounds a/b up, treating a non-positive b as 1.
func ceilDiv(a, b int) int {
	if b < 1 {
		b = 1
	}
	if a < 0 {
		a = 0
	}
	return (a + b - 1) / b
}

// lays three segments across width: left flush, centre centred, right flush.
// Falls back to a four-space join when they will not fit with a gap between
// them, letting the panel wrap the result. An empty centre gives two columns.
func threeColumn(left, center, right string, width int) string {
	wl, wc, wr := lipgloss.Width(left), lipgloss.Width(center), lipgloss.Width(right)

	var present []string
	for _, s := range []string{left, center, right} {
		if s != "" {
			present = append(present, s)
		}
	}
	fallback := strings.Join(present, "    ")

	if center == "" {
		if gap := width - wl - wr; gap >= 1 && left != "" && right != "" {
			return left + strings.Repeat(" ", gap) + right
		}
		return fallback
	}

	start := (width - wc) / 2
	if start < wl+1 || start+wc > width-wr-1 {
		return fallback
	}
	return left + strings.Repeat(" ", start-wl) + center + strings.Repeat(" ", width-wr-start-wc) + right
}

// colour for the {c}/{d} pace numerals: green once the week's quota is met,
// then progressively louder as the week runs out without it.
func paceStyle(done, needed int) lipgloss.Style {
	if done >= needed {
		return lipgloss.NewStyle().Foreground(doneColor)
	}
	switch now().Weekday() {
	case time.Wednesday, time.Thursday:
		return warningStyle
	case time.Friday, time.Saturday, time.Sunday:
		return lipgloss.NewStyle().Foreground(errorColor)
	}
	if done == 0 {
		return dimStyle
	}
	return textStyle
}

func velocitySegment(ctx detailContext) string {
	if !ctx.velocityOK {
		return dimStyle.Render("Velocity: ") + dimStyle.Render("?")
	}
	return dimStyle.Render("Velocity: ") + textStyle.Render(fmt.Sprintf("%.1f/wk", ctx.velocity))
}

// top-level tasks this week has to close for the milestone to land on time.
// It is measured from what was open when the week began, not from what is open
// now: counting tasks still open would lower the target with every task closed,
// and the pair would read as met before the week's work actually was.
func weeklyQuota(item *milestone, weeksTotal, week, doneThisWeek int) int {
	status := item.getTaskStatus()
	return ceilDiv(status.total-status.done+doneThisWeek, max(1, weeksTotal-week+1))
}

// weeks elapsed since the milestone began, counting its first week as 1.
func weeksInto(itemStart time.Time) int {
	return daysBetween(weekStart(itemStart), weekStart(now()))/7 + 1
}

// the pacing line under the progress bar. Three shapes: a milestone under way,
// one still ahead, and no-timeline mode where only counts are meaningful.
func milestoneStatusLine(item *milestone, ctx detailContext, width int) string {
	vel := velocitySegment(ctx)
	doneThisWeek := item.tasksCompletedInWeek(now())
	budget, hasBudget := ctx.weekBudget(item)

	// The week budget a milestone is paced against: its duration in weeks
	// mode, or its points converted at the project's pace in velocity mode.
	planned := float64(item.duration)
	if hasBudget {
		planned = budget
	}

	if !ctx.dated(item) {
		c := textStyle
		if doneThisWeek == 0 {
			c = dimStyle
		}
		left := dimStyle.Render("Tasks done: ") + c.Render(strconv.Itoa(doneThisWeek))
		return threeColumn(left, "", vel, width)
	}

	// Still ahead: no week to be in, so show what the plan will demand. Compare
	// by week, not by instant: itemStart is a UTC-midnight Monday and now() is
	// local, so a raw After() would flip for a few hours either side of the
	// boundary.
	if weekStart(ctx.itemStart).After(weekStart(now())) {
		status := item.getTaskStatus()
		// Both halves pace the same work: tasks still open. Dividing the total
		// instead would promise a rate that does not reach the count beside it.
		remaining := status.total - status.done
		left := dimStyle.Render(fmt.Sprintf("%d in %d weeks", remaining, item.duration))
		center := dimStyle.Render(fmt.Sprintf("~%d/week", ceilDiv(remaining, item.duration)))
		if hasBudget {
			left = dimStyle.Render(fmt.Sprintf("%d in %.1f weeks", remaining, budget))
			center = dimStyle.Render(fmt.Sprintf("~%.1f/week", float64(remaining)/budget))
		}
		return threeColumn(left, center, vel, width)
	}

	week := weeksInto(ctx.itemStart)
	weekText := fmt.Sprintf("Week %d/%d", week, item.duration)
	if hasBudget {
		weekText = fmt.Sprintf("Week %d/%.1f", week, budget)
	}
	left := dimStyle.Render(weekText)
	if float64(week) > planned {
		left = lipgloss.NewStyle().Foreground(errorColor).Render(weekText)
	}

	needed := weeklyQuota(item, int(math.Ceil(planned)), week, doneThisWeek)
	pace := fmt.Sprintf("%d/%d", doneThisWeek, needed)
	center := dimStyle.Render("Tasks done: ") + paceStyle(doneThisWeek, needed).Render(pace)

	return threeColumn(left, center, vel, width)
}
