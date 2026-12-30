package main

import (
	"strings"
	"testing"
	"time"
)

// @region test:target -- TARGET PARSE/RENDER + DATE FORMATS

func TestParseItemsTarget(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		finished string // "" for zero
		target   string // "" for zero
	}{
		{
			"target only",
			"# Build it\n```\nTarget: Jul 4 2026\n```\n",
			"", "Jul 4 2026",
		},
		{
			"finished and target",
			"# Build it\n```\nFinished: Jun 1 2026\nTarget: Jul 4 2026\n```\n",
			"Jun 1 2026", "Jul 4 2026",
		},
		{
			"target before finished in the block",
			"# Build it\n```\nTarget: Jul 4 2026\nFinished: Jun 1 2026\n```\n",
			"Jun 1 2026", "Jul 4 2026",
		},
		{
			"malformed target is ignored",
			"# Build it\n```\nTarget: not a date\n```\n",
			"", "",
		},
		{
			"no block at all",
			"# Build it\n",
			"", "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := parseItems(strings.Split(tt.src, "\n"))
			if len(items) != 1 {
				t.Fatalf("got %d items, want 1", len(items))
			}
			got := items[0]
			if tt.target == "" {
				if !got.target.IsZero() {
					t.Errorf("target = %v, want zero", got.target)
				}
			} else if want := mustDate(t, tt.target); !got.target.Equal(want) {
				t.Errorf("target = %v, want %v", got.target, want)
			}
			if tt.finished == "" {
				if !got.finished.IsZero() {
					t.Errorf("finished = %v, want zero", got.finished)
				}
			} else if want := mustDate(t, tt.finished); !got.finished.Equal(want) {
				t.Errorf("finished = %v, want %v", got.finished, want)
			}
		})
	}
}

func TestRenderProjectTarget(t *testing.T) {
	tests := []struct {
		name string
		it   milestone
		want string
	}{
		{
			"neither field writes no block",
			milestone{title: "Build it", duration: 1},
			"# Build it\n",
		},
		{
			"target only",
			milestone{title: "Build it", duration: 1, target: mustDate(t, "Jul 4 2026")},
			"# Build it\n```\nTarget: Jul 4 2026\n```\n",
		},
		{
			"finished only",
			milestone{title: "Build it", duration: 1, finished: mustDate(t, "Jun 1 2026")},
			"# Build it\n```\nFinished: Jun 1 2026\n```\n",
		},
		{
			"finished is written before target",
			milestone{
				title: "Build it", duration: 1,
				finished: mustDate(t, "Jun 1 2026"),
				target:   mustDate(t, "Jul 4 2026"),
			},
			"# Build it\n```\nFinished: Jun 1 2026\nTarget: Jul 4 2026\n```\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := project{items: []milestone{tt.it}}
			if got := renderProject(p); got != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

func TestTargetRoundTrip(t *testing.T) {
	in := project{items: []milestone{
		{title: "A", duration: 2, target: mustDate(t, "Jul 4 2026")},
		{title: "B", duration: 1, finished: mustDate(t, "Jun 1 2026"), target: mustDate(t, "May 30 2026")},
		{title: "C", duration: 1},
	}}
	var out project
	parseProject(renderProject(in), &out)

	if len(out.items) != len(in.items) {
		t.Fatalf("got %d items, want %d", len(out.items), len(in.items))
	}
	for i := range in.items {
		if !out.items[i].target.Equal(in.items[i].target) {
			t.Errorf("item %d target = %v, want %v", i, out.items[i].target, in.items[i].target)
		}
		if !out.items[i].finished.Equal(in.items[i].finished) {
			t.Errorf("item %d finished = %v, want %v", i, out.items[i].finished, in.items[i].finished)
		}
	}
}

func TestFmtTargetDate(t *testing.T) {
	defer stubNow(t, time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC))()

	tests := []struct {
		name  string
		d     time.Time
		short string
		long  string
	}{
		{"this year", time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC), "10.30", "Oct 30"},
		{"next year", time.Date(2027, 10, 30, 0, 0, 0, 0, time.UTC), "10.30.27", "Oct 30, 2027"},
		{"last year", time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), "1.2.25", "Jan 2, 2025"},
		{"first day of this year", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "1.1", "Jan 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fmtTargetDate(tt.d); got != tt.short {
				t.Errorf("fmtTargetDate = %q, want %q", got, tt.short)
			}
			if got := fmtTargetLongDate(tt.d); got != tt.long {
				t.Errorf("fmtTargetLongDate = %q, want %q", got, tt.long)
			}
		})
	}
}
