package main

import (
	"errors"
	"math"
	"time"
)

// @region data:ladder -- FIBONACCI POINT LADDER

// the sizes a milestone estimate may take in velocity mode. Velocity mode
// reads milestone.duration as points, so an off-ladder value has no meaning
// there and is floored onto the ladder on load and on mode switch.
var pointLadder = [...]int{1, 2, 3, 5, 8, 13}

func ladderMin() int { return pointLadder[0] }
func ladderMax() int { return pointLadder[len(pointLadder)-1] }

// the largest ladder value not above n, clamped into the ladder's range.
func floorToLadder(n int) int {
	out := ladderMin()
	for _, v := range pointLadder {
		if v <= n {
			out = v
		}
	}
	return out
}

// the next ladder value above n, or the top of the ladder.
func ladderUp(n int) int {
	for _, v := range pointLadder {
		if v > n {
			return v
		}
	}
	return ladderMax()
}

// the next ladder value below n, or the bottom of the ladder.
func ladderDown(n int) int {
	for i := len(pointLadder) - 1; i >= 0; i-- {
		if pointLadder[i] < n {
			return pointLadder[i]
		}
	}
	return ladderMin()
}

// true when any estimate would move if the ladder were applied.
func (p *project) hasOffLadderEstimates() bool {
	for i := range p.items {
		if p.items[i].duration != floorToLadder(p.items[i].duration) {
			return true
		}
	}
	return false
}

func (p *project) applyPointLadder() {
	for i := range p.items {
		p.items[i].duration = floorToLadder(p.items[i].duration)
	}
}

// @region data:velocity -- POINT VELOCITY

var errNotVelocityMode = errors.New("project is not in velocity mode")

// average points completed per week, from the project start week through the
// current week. Only finished milestones contribute, so a milestone part-way
// through counts for nothing, and the denominator keeps growing while nothing
// lands: the figure decays during a slip, which is the signal.
//
// ok is false when no milestone has finished. The error is non-nil only when
// the project is not in velocity mode, where the question has no meaning.
func (p *project) projectVelocity() (float64, bool, error) {
	if p.timeline != timelineVelocity {
		return 0, false, errNotVelocityMode
	}
	points := 0
	for i := range p.items {
		if p.items[i].isFinished() {
			points += max(1, p.items[i].duration)
		}
	}
	if points == 0 {
		return 0, false, nil
	}
	weeks := daysBetween(weekStart(p.startDate), weekStart(now()))/7 + 1
	if weeks < 1 {
		weeks = 1
	}
	return float64(points) / float64(weeks), true, nil
}

// @region data:layout -- VELOCITY TIMELINE LAYOUT

// one milestone's slot on the week axis, measured in fractional weeks from the
// project start Monday. wpp is this milestone's own weeks-per-point rate,
// which only matches the project's where the milestone is still ahead.
type velocitySpan struct {
	start  float64
	wpp    float64
	points int
}

func (s velocitySpan) end() float64 { return s.start + float64(s.points)*s.wpp }

// the Monday the project's first week begins on, at UTC midnight.
//
// It has to go through weekStart like every other boundary here: a project
// with no "Project Start" line gets now() instead, carrying a local time of
// day, and comparing that against UTC-midnight Mondays shifts the whole axis
// by a week.
func (p *project) startMonday() time.Time {
	return weekStart(p.startDate)
}

// lays every milestone onto the week axis.
//
// Finished milestones are pinned to the calendar time they actually took, so a
// 2-point milestone that ran four weeks shows four weeks. The first unfinished
// milestone is stretched when it has overrun, so the one after it never starts
// in the past. Everything later runs at the project's measured pace.
//
// ok is false when velocity is unknown; the spans mean nothing in that case.
func (p *project) velocityLayout() ([]velocitySpan, bool) {
	v, known, err := p.projectVelocity()
	if err != nil || !known {
		return nil, false
	}
	globalWpp := 1 / v
	monday := p.startMonday()
	nowWeek := float64(daysBetween(monday, weekStart(now())) / 7)

	spans := make([]velocitySpan, len(p.items))
	offset := 0.0      // the next free week on the axis
	watermark := 0.0   // the last week any row so far has reached
	prevFinWeek := 0.0 // no milestone may be dated into an earlier week
	haveCurrent := false
	for i := range p.items {
		it := &p.items[i]
		points := max(1, it.duration)

		var start, span float64
		switch {
		case it.isFinished():
			// A finished milestone owns the week it landed in, so the next one
			// starts the week after. But several milestones may land in one
			// week, and the later ones must still show the week they finished
			// rather than the free week past it.
			// Dates can land out of order: the detail pane's -/_ keys walk a
			// finished milestone's date backwards past the one above it.
			finWeek := math.Max(prevFinWeek,
				float64(daysBetween(monday, weekStart(it.finished))/7))
			prevFinWeek = finWeek
			start = math.Min(offset, finWeek)
			span = math.Max(0, finWeek+1-start)
			offset = math.Max(offset, finWeek+1)
		case !haveCurrent:
			haveCurrent = true
			start = offset
			span = math.Max(float64(points)*globalWpp, nowWeek+1-offset)
			offset = start + span
		default:
			start = offset
			span = float64(points) * globalWpp
			offset = start + span
		}

		// A finished milestone can sit below an unfinished one, whose rows run
		// far past its own start. Clamping against the last week drawn, not
		// against the last span's start, is what keeps the column moving
		// forwards, and the "week unchanged" blanking depends on that.
		start = math.Max(start, watermark)

		wpp := span / float64(points)
		watermark = math.Floor(start + float64(points-1)*wpp)

		spans[i] = velocitySpan{start: start, wpp: wpp, points: points}
	}
	return spans, true
}

// one rendered row of the planner's date column in velocity mode.
type velocityRow struct {
	show    bool      // false leaves the column blank: the week did not change
	unknown bool      // no velocity yet, render "?" in both slots
	start   time.Time // Monday of the week shown
	multi   bool      // the row reaches past its own week, so it gets a "+"
	current bool      // today falls inside this row's span
	newYear bool      // first row of a new year, which takes the whole slot
}

// the date column for every row of every milestone, indexed [milestone][row].
// Every milestone renders exactly its point estimate in rows.
func (p *project) velocityRows() [][]velocityRow {
	monday := p.startMonday()
	out := make([][]velocityRow, len(p.items))

	spans, ok := p.velocityLayout()
	if !ok {
		// Nothing has finished, so there is no pace to project from. The real
		// week is known only where the project itself begins.
		for i := range p.items {
			rows := make([]velocityRow, max(1, p.items[i].duration))
			rows[0] = velocityRow{show: true, unknown: i != 0, start: monday}
			out[i] = rows
		}
		return out
	}

	nowWeek := daysBetween(monday, weekStart(now())) / 7
	prevWeek := -1
	prevYear := 0
	for i, s := range spans {
		rows := make([]velocityRow, s.points)
		for r := range s.points {
			week := int(math.Floor(s.start + float64(r)*s.wpp))
			// A hair under the row's end, so a row that stops exactly on a week
			// boundary is not credited with the week it never reaches into.
			last := max(week, int(math.Floor(s.start+float64(r+1)*s.wpp-1e-9)))
			rowStart := monday.AddDate(0, 0, week*7)

			// A row spanning several weeks can step straight over ISO week 1,
			// so the year change itself has to raise the flag, not week 1.
			year, isoWeek := rowStart.ISOWeek()
			newYear := isoWeek == 1 || (prevYear != 0 && year != prevYear)

			rows[r] = velocityRow{
				show:    week != prevWeek,
				start:   rowStart,
				multi:   last > week,
				current: week <= nowWeek && nowWeek <= last,
				newYear: newYear,
			}
			prevWeek, prevYear = week, year
		}
		out[i] = rows
	}
	return out
}

// the last day the final milestone's span covers. A span's end is exclusive,
// so the work is done the day before it, which keeps the date inside the last
// row the planner drew rather than a day past it.
func (p *project) projectedCompletion() (time.Time, bool) {
	spans, ok := p.velocityLayout()
	if !ok || len(spans) == 0 {
		return time.Time{}, false
	}
	days := max(0, int(math.Round(spans[len(spans)-1].end()*7))-1)
	return p.startMonday().AddDate(0, 0, days), true
}
