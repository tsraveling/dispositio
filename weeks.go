package main

import "time"

// @region data:velocity -- WEEKLY COMPLETION COUNTS + VELOCITY

// top-level tasks in this milestone stamped with a date inside the week that
// contains ws. Subtasks never count.
func (i *milestone) tasksCompletedInWeek(ws time.Time) int {
	target := weekStart(ws)
	n := 0
	for _, t := range i.tasks {
		if t.completedOn.IsZero() {
			continue
		}
		if weekStart(t.completedOn).Equal(target) {
			n++
		}
	}
	return n
}

func (p *project) tasksCompletedInWeek(ws time.Time) int {
	n := 0
	for i := range p.items {
		n += p.items[i].tasksCompletedInWeek(ws)
	}
	return n
}

// average top-level tasks completed per week, measured from the week holding
// the project's earliest stamp through the current week. Weeks with no
// completions count against the average; weeks before the first stamp do not,
// so work finished before stamping existed is excluded rather than counted as
// idle. False when the project holds no stamps at all.
func (p *project) velocity() (float64, bool) {
	var earliest time.Time
	total := 0
	for _, it := range p.items {
		for _, t := range it.tasks {
			if t.completedOn.IsZero() {
				continue
			}
			total++
			if earliest.IsZero() || t.completedOn.Before(earliest) {
				earliest = t.completedOn
			}
		}
	}
	if total == 0 {
		return 0, false
	}
	weeks := daysBetween(weekStart(earliest), weekStart(now()))/7 + 1
	if weeks < 1 {
		weeks = 1
	}
	return float64(total) / float64(weeks), true
}
