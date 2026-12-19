package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// Jun 1 2026 is a Monday, so a project starting there needs no shifting back
// and week offsets line up with the fixtures' intent.
const velStart = "Jun 1 2026"

func velProject(t *testing.T, items ...milestone) *project {
	t.Helper()
	return &project{
		name:      "V",
		startDate: mustDate(t, velStart),
		timeline:  timelineVelocity,
		items:     items,
	}
}

func TestFloorToLadder(t *testing.T) {
	tests := []struct{ in, want int }{
		{-3, 1}, {0, 1}, {1, 1}, {2, 2}, {3, 3}, {4, 3},
		{5, 5}, {6, 5}, {7, 5}, {8, 8}, {12, 8}, {13, 13}, {20, 13},
	}
	for _, tt := range tests {
		if got := floorToLadder(tt.in); got != tt.want {
			t.Errorf("floorToLadder(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestLadderSteps(t *testing.T) {
	tests := []struct{ in, up, down int }{
		{1, 2, 1}, {2, 3, 1}, {3, 5, 2}, {5, 8, 3},
		{8, 13, 5}, {13, 13, 8}, {7, 8, 5}, {20, 13, 13}, {0, 1, 1},
	}
	for _, tt := range tests {
		if got := ladderUp(tt.in); got != tt.up {
			t.Errorf("ladderUp(%d) = %d, want %d", tt.in, got, tt.up)
		}
		if got := ladderDown(tt.in); got != tt.down {
			t.Errorf("ladderDown(%d) = %d, want %d", tt.in, got, tt.down)
		}
	}
}

func TestApplyPointLadder(t *testing.T) {
	p := velProject(t,
		milestone{title: "a", duration: 6},
		milestone{title: "b", duration: 20, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "c", duration: 3},
	)
	if !p.hasOffLadderEstimates() {
		t.Fatal("6 and 20 are off the ladder")
	}
	p.applyPointLadder()
	for i, want := range []int{5, 13, 3} {
		if got := p.items[i].duration; got != want {
			t.Errorf("item %d duration = %d, want %d", i, got, want)
		}
	}
	if p.hasOffLadderEstimates() {
		t.Error("still off ladder after applying")
	}
}

// A hand-edited file carrying an off-ladder estimate must not leave the file
// and the screen disagreeing.
func TestLoadFloorsVelocityEstimates(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/ROADMAP.md"
	body := "```\nProject Name: V\nProject Start: Jun 1 2026\nTimeline: Velocity\n```\n\n# alpha (7)\n\n# beta (2)\n"
	if err := writeFile(path, body); err != nil {
		t.Fatal(err)
	}
	p, err := loadProject(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.timeline != timelineVelocity {
		t.Fatalf("timeline = %v, want Velocity", p.timeline)
	}
	if p.items[0].duration != 5 {
		t.Errorf("alpha duration = %d, want 5", p.items[0].duration)
	}
	if p.items[1].duration != 2 {
		t.Errorf("beta duration = %d, want 2", p.items[1].duration)
	}
}

// Weeks mode keeps whatever the file says; the ladder is velocity mode's rule.
func TestLoadLeavesWeeksEstimatesAlone(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/ROADMAP.md"
	if err := writeFile(path, "# alpha (7)\n"); err != nil {
		t.Fatal(err)
	}
	p, err := loadProject(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.items[0].duration != 7 {
		t.Errorf("duration = %d, want 7 untouched", p.items[0].duration)
	}
}

func TestTimelineModeRoundTrip(t *testing.T) {
	for _, mode := range []timelineMode{timelineWeeks, timelineNone, timelineVelocity} {
		if got := parseTimelineMode(mode.String()); got != mode {
			t.Errorf("round trip of %v gave %v", mode, got)
		}
	}
	if got := parseTimelineMode("velocity"); got != timelineVelocity {
		t.Errorf("lowercase velocity parsed as %v", got)
	}
	if got := parseTimelineMode("nonsense"); got != timelineWeeks {
		t.Errorf("unknown mode parsed as %v, want Weeks", got)
	}
}

func TestProjectVelocityErrorsOutsideVelocityMode(t *testing.T) {
	p := &project{timeline: timelineWeeks}
	if _, _, err := p.projectVelocity(); err == nil {
		t.Error("want an error in weeks mode")
	}
	p.timeline = timelineNone
	if _, _, err := p.projectVelocity(); err == nil {
		t.Error("want an error in none mode")
	}
}

func TestProjectVelocity(t *testing.T) {
	tests := []struct {
		name  string
		at    string
		items []milestone
		want  float64
		ok    bool
	}{
		{
			name:  "nothing finished",
			at:    "Jun 8 2026",
			items: []milestone{{duration: 3}},
			ok:    false,
		},
		{
			// week 1 of 1: 2 points in one week.
			name:  "one milestone in the first week",
			at:    "Jun 1 2026",
			items: []milestone{{duration: 2, finished: mustDate(t, "Jun 3 2026")}},
			want:  2,
			ok:    true,
		},
		{
			// weeks 1..4, 5 points landed.
			name: "several milestones",
			at:   "Jun 22 2026",
			items: []milestone{
				{duration: 2, finished: mustDate(t, "Jun 3 2026")},
				{duration: 3, finished: mustDate(t, "Jun 17 2026")},
				{duration: 8},
			},
			want: 5.0 / 4.0,
			ok:   true,
		},
		{
			// same completions, four more idle weeks: the figure decays.
			name: "decay while nothing lands",
			at:   "Jul 20 2026",
			items: []milestone{
				{duration: 2, finished: mustDate(t, "Jun 3 2026")},
				{duration: 3, finished: mustDate(t, "Jun 17 2026")},
			},
			want: 5.0 / 8.0,
			ok:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer stubNow(t, mustDate(t, tt.at))()
			p := velProject(t, tt.items...)
			got, ok, err := p.projectVelocity()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if ok && math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("velocity = %v, want %v", got, tt.want)
			}
		})
	}
}

// collapses the layout into one "W<week><+?>" token per row, or "" for a row
// whose column is blank, so a whole project reads as a short slice.
func rowTokens(t *testing.T, p *project) []string {
	t.Helper()
	var out []string
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			switch {
			case !r.show:
				out = append(out, "")
			case r.unknown:
				out = append(out, "?")
			default:
				_, w := r.start.ISOWeek()
				tok := "W" + itoa(w)
				if r.multi {
					tok += "+"
				}
				out = append(out, tok)
			}
		}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func eqTokens(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
}

// The spec's worked case A: more than one point lands per week, so the week
// repeats and the repeats are left blank.
func TestVelocityRowsMoreThanOnePointPerWeek(t *testing.T) {
	// 4 points finished in week 1, so velocity is 4/wk and wpp is 0.25.
	defer stubNow(t, mustDate(t, "Jun 1 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 1, finished: mustDate(t, "Jun 1 2026")},
		milestone{title: "two", duration: 2},
		milestone{title: "three", duration: 3},
	)
	// Finished milestone pinned to week 1. The current milestone is stretched so
	// the next starts no earlier than next week, which puts "three" in week 24.
	got := rowTokens(t, p)
	if got[0] != "W23" {
		t.Errorf("finished row = %q, want W23", got[0])
	}
	if len(got) != 6 {
		t.Fatalf("want 6 rows (1+2+3), got %d: %v", len(got), got)
	}
}

// The spec's worked case B: a finished milestone pinned to four weeks for two
// points spreads at two weeks a point, and each row carries a "+".
func TestVelocityRowsPinnedToActualTime(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 6 2026"))()
	p := velProject(t,
		// 2 points, finished inside week 1: one week for two points.
		milestone{title: "a", duration: 2, finished: mustDate(t, "Jun 5 2026")},
		// 2 points, finished four weeks later.
		milestone{title: "b", duration: 2, finished: mustDate(t, "Jun 29 2026")},
	)
	// a: weeks 23..23, wpp 0.5 -> W23, blank
	// b: weeks 24..27, wpp 2.0 -> W24+, W26+
	eqTokens(t, rowTokens(t, p), []string{"W23", "", "W24+", "W26+"})
}

// Several milestones can land in one week; that is the point of the mode. The
// later ones take zero weeks and their rows collapse into blanks.
func TestVelocityRowsSeveralFinishedInOneWeek(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "a", duration: 1, finished: mustDate(t, "Jun 2 2026")},
		milestone{title: "b", duration: 1, finished: mustDate(t, "Jun 3 2026")},
		milestone{title: "c", duration: 1, finished: mustDate(t, "Jun 4 2026")},
	)
	eqTokens(t, rowTokens(t, p), []string{"W23", "", ""})
}

// A hand-edited file can date a milestone before the one above it. The axis
// must not run backwards.
func TestVelocityLayoutNeverRunsBackwards(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 6 2026"))()
	p := velProject(t,
		milestone{title: "late", duration: 1, finished: mustDate(t, "Jun 29 2026")},
		milestone{title: "early", duration: 1, finished: mustDate(t, "Jun 1 2026")},
		milestone{title: "open", duration: 2},
	)
	spans, ok := p.velocityLayout()
	if !ok {
		t.Fatal("velocity should be known")
	}
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].start-1e-9 {
			t.Errorf("span %d starts at %v, before %v", i, spans[i].start, spans[i-1].start)
		}
		if spans[i].wpp < 0 {
			t.Errorf("span %d has negative wpp %v", i, spans[i].wpp)
		}
	}
}

// The current milestone is stretched when it has overrun, so the one after it
// never starts in the past.
func TestVelocityLayoutStretchesOverrunCurrent(t *testing.T) {
	// 4 points landed in week 1, so wpp is 0.25. Four idle weeks follow.
	defer stubNow(t, mustDate(t, "Jun 29 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 4, finished: mustDate(t, "Jun 1 2026")},
		milestone{title: "current", duration: 1},
		milestone{title: "next", duration: 1},
	)
	spans, ok := p.velocityLayout()
	if !ok {
		t.Fatal("velocity should be known")
	}
	nowWeek := float64(daysBetween(p.startMonday(), weekStart(now())) / 7)
	if spans[2].start < nowWeek+1-1e-9 {
		t.Errorf("next milestone starts at week %v, want at least %v", spans[2].start, nowWeek+1)
	}
}

// Before anything finishes there is no pace, so only the project's own first
// row carries a real week.
func TestVelocityRowsUnknownVelocity(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t,
		milestone{title: "a", duration: 2},
		milestone{title: "b", duration: 3},
	)
	eqTokens(t, rowTokens(t, p), []string{"W23", "", "?", "", ""})
}

func TestProjectedCompletion(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()

	// Unknown velocity: no projection.
	open := velProject(t, milestone{title: "a", duration: 2})
	if _, ok := open.projectedCompletion(); ok {
		t.Error("want no projection before anything finishes")
	}

	// 2 points in weeks 1-2, so velocity is 1/wk. The open 3-pointer is the
	// current milestone and runs from week 2 at one week a point.
	p := velProject(t,
		milestone{title: "a", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "b", duration: 3},
	)
	got, ok := p.projectedCompletion()
	if !ok {
		t.Fatal("want a projection")
	}
	// A span's end is exclusive, so the projection is the day before it.
	spans, _ := p.velocityLayout()
	want := p.startMonday().AddDate(0, 0, int(math.Round(spans[1].end()*7))-1)
	if !got.Equal(want) {
		t.Errorf("projection = %v, want %v (the last day of the last span)", got, want)
	}
	if got.Before(mustDate(t, velStart)) {
		t.Errorf("projection %v precedes the project start", got)
	}

	// It must land inside the final row the planner drew, never past it.
	rows := p.velocityRows()
	lastShown := p.startMonday()
	for _, milestoneRows := range rows {
		for _, r := range milestoneRows {
			if r.show && !r.unknown {
				lastShown = r.start
			}
		}
	}
	if got.Before(lastShown) {
		t.Errorf("projection %v precedes the last row drawn, %v", got, lastShown)
	}
}

func TestVelocityDateColumnWidth(t *testing.T) {
	monday := mustDate(t, velStart)
	tests := []velocityRow{
		{show: false},
		{show: true, unknown: true},
		{show: true, start: monday},
		{show: true, start: monday, multi: true},
	}
	for _, r := range tests {
		if got := len(velocityDateColumn(r)); got != 11 {
			t.Errorf("%+v rendered %d columns, want 11: %q", r, got, velocityDateColumn(r))
		}
	}
}

func TestVelocityDateColumnContents(t *testing.T) {
	monday := mustDate(t, velStart) // Mon Jun 1 2026, ISO week 23
	if got := velocityDateColumn(velocityRow{show: true, start: monday}); got != "W23  6.1   " {
		t.Errorf("plain week = %q", got)
	}
	if got := velocityDateColumn(velocityRow{show: true, start: monday, multi: true}); got != "W23+ 6.1   " {
		t.Errorf("multi week = %q", got)
	}
	if got := velocityDateColumn(velocityRow{show: true, unknown: true}); got != "?    ?     " {
		t.Errorf("unknown = %q", got)
	}
	// A new year shows the year, as timeline mode does.
	jan := time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC)
	if got := velocityDateColumn(velocityRow{show: true, start: jan, newYear: true}); got != "2027 1.4   " {
		t.Errorf("new year = %q", got)
	}
}

func TestProjectVelocityLine(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()

	unknown := velProject(t, milestone{duration: 2})
	if got := projectVelocityLine(unknown); got != "Project Velocity: ?" {
		t.Errorf("unknown = %q", got)
	}

	// 3 points over two weeks: 1.5 a week.
	fast := velProject(t, milestone{duration: 3, finished: mustDate(t, "Jun 8 2026")})
	if got := projectVelocityLine(fast); got != "Project Velocity: 1.5 points per week" {
		t.Errorf("fast = %q", got)
	}

	// 1 point over four weeks: 0.25 a week, which reads better inverted.
	defer stubNow(t, mustDate(t, "Jun 22 2026"))()
	slow := velProject(t, milestone{duration: 1, finished: mustDate(t, "Jun 8 2026")})
	if got := projectVelocityLine(slow); got != "Project Velocity: 4.0 weeks per point" {
		t.Errorf("slow = %q", got)
	}

	// Exactly one point a week stays in points-per-week.
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	even := velProject(t, milestone{duration: 2, finished: mustDate(t, "Jun 8 2026")})
	if got := projectVelocityLine(even); got != "Project Velocity: 1.0 points per week" {
		t.Errorf("even = %q", got)
	}

	// Outside velocity mode the measure has no meaning.
	weeks := &project{timeline: timelineWeeks, startDate: mustDate(t, velStart)}
	if got := projectVelocityLine(weeks); got != "Project Velocity: ?" {
		t.Errorf("weeks mode = %q", got)
	}
}

// A project with no "Project Start" line gets now(), carrying a local time of
// day. The axis must land on the same weeks as one started at UTC midnight.
func TestVelocityLayoutIgnoresStartTimeOfDay(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 27 2026"))()

	build := func(start time.Time) *project {
		return &project{
			startDate: start,
			timeline:  timelineVelocity,
			items: []milestone{
				{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
				{title: "open", duration: 3},
			},
		}
	}
	midnight := build(mustDate(t, velStart))
	afternoon := build(time.Date(2026, time.June, 1, 15, 0, 0, 0,
		time.FixedZone("PST", -8*60*60)))

	if !midnight.startMonday().Equal(afternoon.startMonday()) {
		t.Fatalf("start Mondays differ: %v vs %v",
			midnight.startMonday(), afternoon.startMonday())
	}

	ms, _ := midnight.velocityLayout()
	as, ok := afternoon.velocityLayout()
	if !ok {
		t.Fatal("velocity should be known")
	}
	for i := range ms {
		if ms[i].start != as[i].start {
			t.Errorf("span %d starts at %v with a time of day, want %v",
				i, as[i].start, ms[i].start)
		}
	}

	md, _ := midnight.projectedCompletion()
	ad, _ := afternoon.projectedCompletion()
	if !md.Equal(ad) {
		t.Errorf("projection = %v with a time of day, want %v", ad, md)
	}
}

// The detail pane's -/_ keys can walk a finished milestone's date back past
// the one above it. The rendered column must still run forwards.
func TestVelocityRowsNeverRenderBackwards(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 6 2026"))()
	p := velProject(t,
		milestone{title: "late", duration: 2, finished: mustDate(t, "Jun 29 2026")},
		milestone{title: "early", duration: 1, finished: mustDate(t, "Jun 1 2026")},
		milestone{title: "open", duration: 2},
	)

	prev := -1
	for mi, rows := range p.velocityRows() {
		for ri, r := range rows {
			if !r.show {
				continue
			}
			week := daysBetween(p.startMonday(), r.start) / 7
			if week < prev {
				t.Errorf("milestone %d row %d renders week %d after week %d",
					mi, ri, week, prev)
			}
			prev = week
		}
	}
}

// ISO week 1 and a multi-week row together must not run the column long.
func TestVelocityDateColumnYearAndMultiStaysAligned(t *testing.T) {
	jan := time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC) // ISO week 1
	got := velocityDateColumn(velocityRow{show: true, start: jan, multi: true, newYear: true})
	if len(got) != 11 {
		t.Errorf("year plus multi rendered %d columns, want 11: %q", len(got), got)
	}
	if got != "2027 1.4   " {
		t.Errorf("year plus multi = %q, want the year to take the slot", got)
	}
}

// A finished milestone sitting below the stretched current one: its rows run
// far past its start, so clamping against that start is not enough.
func TestVelocityRowsFinishedBelowStretchedCurrent(t *testing.T) {
	defer stubNow(t, mustDate(t, "Aug 10 2026"))()
	p := velProject(t,
		milestone{title: "first", duration: 1, finished: mustDate(t, "Jun 1 2026")},
		milestone{title: "open", duration: 3},
		milestone{title: "stray", duration: 1, finished: mustDate(t, "Jun 22 2026")},
	)
	assertRowsMoveForwards(t, p)
}

// The current week must always be marked somewhere, however slow the pace: the
// current milestone is stretched to cover today, so one of its rows owns it.
func TestVelocityRowsMarkCurrentWeekAtAnyPace(t *testing.T) {
	defer stubNow(t, mustDate(t, "Oct 5 2026"))()
	// 1 point in 19 weeks: weeks get skipped wholesale between rows.
	p := velProject(t,
		milestone{title: "done", duration: 1, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "open", duration: 3},
		milestone{title: "later", duration: 2},
	)
	found := false
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if r.current {
				found = true
			}
		}
	}
	if !found {
		t.Error("no row covers today, so nothing is highlighted")
	}
}

// The current marker belongs to the row whose span covers today, not to a row
// whose week merely equals it.
func TestVelocityRowCurrentIsSpanCovering(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 15 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "open", duration: 2},
	)
	nowWeek := daysBetween(p.startMonday(), weekStart(now())) / 7
	for mi, rows := range p.velocityRows() {
		for ri, r := range rows {
			week := daysBetween(p.startMonday(), r.start) / 7
			if r.current && week > nowWeek {
				t.Errorf("milestone %d row %d starts at week %d, past today's %d",
					mi, ri, week, nowWeek)
			}
		}
	}
}

// Every ordering of finished and unfinished milestones must leave the column
// running forwards.
func assertRowsMoveForwards(t *testing.T, p *project) {
	t.Helper()
	prev := -1
	for mi, rows := range p.velocityRows() {
		for ri, r := range rows {
			if !r.show || r.unknown {
				continue
			}
			week := daysBetween(p.startMonday(), r.start) / 7
			if week < prev {
				t.Errorf("milestone %d row %d renders week %d after week %d",
					mi, ri, week, prev)
			}
			prev = week
		}
	}
}

// The axis anchor is shared, so the planner's rows and itemStartDate cannot
// disagree about where week zero is.
func TestPlannerAndItemStartShareOneAnchor(t *testing.T) {
	afternoon := time.Date(2026, time.June, 1, 15, 0, 0, 0,
		time.FixedZone("PST", -8*60*60))
	for _, mode := range []timelineMode{timelineWeeks, timelineNone, timelineVelocity} {
		p := &project{
			startDate: afternoon,
			timeline:  mode,
			items:     []milestone{{title: "a", duration: 2}},
		}
		if got := p.itemStartDate(0); !got.Equal(p.startMonday()) {
			t.Errorf("%v: itemStartDate = %v, want the shared anchor %v",
				mode, got, p.startMonday())
		}
		if got := p.startMonday(); got.Weekday() != time.Monday {
			t.Errorf("%v: anchor %v is not a Monday", mode, got)
		}
	}
}

// A multi-week row can step straight over ISO week 1, landing on W2 or W3. The
// year still has to be announced, or the column silently rolls over.
func TestVelocityRowsFlagYearChangeWithoutWeekOne(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 22 2026"))()
	// 1 point landed in four weeks, so a point costs four weeks and every row
	// jumps a month. Week 1 is never landed on.
	p := velProject(t,
		milestone{title: "done", duration: 1, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "long", duration: 13},
	)

	var years []int
	sawWeekOne := false
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if !r.show {
				continue
			}
			year, isoWeek := r.start.ISOWeek()
			if isoWeek == 1 {
				sawWeekOne = true
			}
			if r.newYear {
				years = append(years, year)
			}
		}
	}
	if sawWeekOne {
		t.Skip("this fixture is meant to skip ISO week 1")
	}
	if len(years) == 0 {
		t.Fatal("the project crosses a year boundary but no row announces it")
	}
	for i := 1; i < len(years); i++ {
		if years[i] <= years[i-1] {
			t.Errorf("year markers out of order: %v", years)
		}
	}

	// And the marker row renders the year, not a week.
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if r.show && r.newYear {
				col := velocityDateColumn(r)
				if !strings.HasPrefix(col, "20") {
					t.Errorf("year row rendered %q, want the year", col)
				}
			}
		}
	}
}

// The first row of a project does not announce a year unless it really is the
// start of one.
func TestVelocityRowsFirstRowIsNotAYearChange(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 8 2026"))()
	p := velProject(t, milestone{title: "done", duration: 1, finished: mustDate(t, "Jun 1 2026")})
	if p.velocityRows()[0][0].newYear {
		t.Error("the project's first row claimed a year change")
	}
}

// A finished milestone dated below an open one makes span ends non-monotonic.
// Reorder keys reach this, so the projection must still clear every row.
func TestProjectedCompletionClearsEveryRow(t *testing.T) {
	defer stubNow(t, mustDate(t, "Mar 2 2026"))()
	p := &project{
		startDate: mustDate(t, "Jan 5 2026"),
		timeline:  timelineVelocity,
		items: []milestone{
			{title: "open", duration: 5},
			{title: "done", duration: 2, finished: mustDate(t, "Jan 12 2026")},
		},
	}
	got, ok := p.projectedCompletion()
	if !ok {
		t.Fatal("velocity should be known")
	}
	spans, _ := p.velocityLayout()
	if spans[1].end() >= spans[0].end() {
		t.Fatal("fixture no longer produces non-monotonic span ends")
	}
	// Work is not done until the furthest span ends, which here is the open
	// milestone above, not the last one in the list.
	furthest := 0.0
	for _, s := range spans {
		if s.end() > furthest {
			furthest = s.end()
		}
	}
	want := p.startMonday().AddDate(0, 0, int(math.Round(furthest*7))-1)
	if !got.Equal(want) {
		t.Errorf("projection = %v, want %v (the furthest span end)", got, want)
	}
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if r.show && !r.unknown && got.Before(r.start) {
				t.Errorf("projection %v precedes a drawn row at %v", got, r.start)
			}
		}
	}
}

// Elapsed time for a finished milestone must never come out negative, however
// the layout had to clamp its slot.
func TestFinishedMilestoneElapsedNeverNegative(t *testing.T) {
	defer stubNow(t, mustDate(t, "Mar 2 2026"))()
	p := &project{
		startDate: mustDate(t, "Jan 5 2026"),
		timeline:  timelineVelocity,
		items: []milestone{
			{title: "open", duration: 5},
			{title: "done", duration: 2, finished: mustDate(t, "Jan 12 2026")},
		},
	}
	start := p.itemStartDate(1)
	if start.After(weekStart(p.items[1].finished)) {
		t.Errorf("slot starts %v, past its own finish week %v",
			start, weekStart(p.items[1].finished))
	}
	if got := p.items[1].actualWeeks(start); got < 0 {
		t.Errorf("actualWeeks = %d, want nothing negative", got)
	}
}

// Before any pace exists the first row still has to behave like a date: it
// takes the current-week highlight and announces a new year.
func TestVelocityRowsUnknownKeepsRowFlags(t *testing.T) {
	// Jan 4 2027 is a Monday in ISO week 1.
	defer stubNow(t, time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC))()
	p := &project{
		startDate: time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC),
		timeline:  timelineVelocity,
		items:     []milestone{{title: "a", duration: 2}, {title: "b", duration: 1}},
	}
	first := p.velocityRows()[0][0]
	if !first.current {
		t.Error("the project starts this week, so its first row is current")
	}
	if !first.newYear {
		t.Error("the project starts in ISO week 1, so its first row shows the year")
	}
	if got := velocityDateColumn(first); got != "2027 1.4   " {
		t.Errorf("first row rendered %q, want the year", got)
	}
	// Later milestones still have no date to give.
	if second := p.velocityRows()[1][0]; !second.unknown || second.current || second.newYear {
		t.Errorf("later rows should stay unknown and unflagged: %+v", second)
	}
}

// "+" promises that weeks are skipped. Just above one point a week almost
// every row clips a sliver off the next week while the row below still lands
// on it, so marking those rows made "W24+" sit directly above "W25".
func TestVelocityRowsPlusOnlyWhenWeeksAreSkipped(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jun 29 2026"))()
	p := velProject(t,
		milestone{title: "done", duration: 7, finished: mustDate(t, "Jun 22 2026")},
		milestone{title: "open", duration: 8},
	)

	type shownRow struct {
		week  int
		multi bool
	}
	var shown []shownRow
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if r.show {
				shown = append(shown, shownRow{daysBetween(p.startMonday(), r.start) / 7, r.multi})
			}
		}
	}
	if len(shown) < 3 {
		t.Fatalf("fixture should print several weeks, got %v", shown)
	}
	for i := 0; i+1 < len(shown); i++ {
		gap := shown[i+1].week - shown[i].week
		if gap == 1 && shown[i].multi {
			t.Errorf("week %d is marked \"+\" but week %d follows it directly",
				shown[i].week, shown[i+1].week)
		}
		if gap > 1 && !shown[i].multi {
			t.Errorf("week %d skips to %d but carries no \"+\"",
				shown[i].week, shown[i+1].week)
		}
	}
}

// And the marker still appears where the spec's case B calls for it.
func TestVelocityRowsPlusSurvivesRealSkips(t *testing.T) {
	defer stubNow(t, mustDate(t, "Jul 6 2026"))()
	p := velProject(t,
		milestone{title: "a", duration: 2, finished: mustDate(t, "Jun 5 2026")},
		milestone{title: "b", duration: 2, finished: mustDate(t, "Jun 29 2026")},
	)
	eqTokens(t, rowTokens(t, p), []string{"W23", "", "W24+", "W26+"})
}

// Neighbouring spans share their boundary week, so at most one row may claim
// the current week.
func TestVelocityRowsExactlyOneCurrentRow(t *testing.T) {
	fixtures := []struct {
		name  string
		at    string
		items []milestone
	}{
		{"slow pace, weeks skipped", "Dec 18 2026", []milestone{
			{title: "done", duration: 8, finished: mustDate(t, "Jul 6 2026")},
			{title: "open", duration: 8},
			{title: "later", duration: 5},
		}},
		{"around one point a week", "Jun 29 2026", []milestone{
			{title: "done", duration: 7, finished: mustDate(t, "Jun 22 2026")},
			{title: "open", duration: 8},
		}},
		{"several points a week", "Jun 15 2026", []milestone{
			{title: "done", duration: 8, finished: mustDate(t, "Jun 1 2026")},
			{title: "open", duration: 5},
		}},
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			defer stubNow(t, mustDate(t, f.at))()
			p := velProject(t, f.items...)

			var marked []int
			for _, rows := range p.velocityRows() {
				for _, r := range rows {
					if r.current {
						if !r.show {
							t.Error("a blank row claimed the current week, so nothing highlights")
						}
						marked = append(marked, daysBetween(p.startMonday(), r.start)/7)
					}
				}
			}
			if len(marked) != 1 {
				t.Fatalf("%d rows claim the current week, want exactly 1: weeks %v",
					len(marked), marked)
			}

			// It must be the last row to have started on or before this week.
			nowWeek := daysBetween(p.startMonday(), weekStart(now())) / 7
			if marked[0] > nowWeek {
				t.Errorf("the current row starts at week %d, past today's %d", marked[0], nowWeek)
			}
			for _, rows := range p.velocityRows() {
				for _, r := range rows {
					if !r.show {
						continue
					}
					w := daysBetween(p.startMonday(), r.start) / 7
					if w <= nowWeek && w > marked[0] {
						t.Errorf("week %d started later than the marked %d but is not marked",
							w, marked[0])
					}
				}
			}
		})
	}
}

// Once every milestone is behind you, no row is today.
func TestVelocityRowsNoCurrentPastTheProject(t *testing.T) {
	defer stubNow(t, mustDate(t, "Dec 21 2026"))()
	p := velProject(t,
		milestone{title: "a", duration: 2, finished: mustDate(t, "Jun 8 2026")},
		milestone{title: "b", duration: 2, finished: mustDate(t, "Jun 22 2026")},
	)
	for _, rows := range p.velocityRows() {
		for _, r := range rows {
			if r.current {
				t.Errorf("row at %v claims today, but the project ended in June", r.start)
			}
		}
	}
}
