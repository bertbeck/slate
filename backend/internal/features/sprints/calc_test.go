package sprints

import (
	"testing"
	"time"
)

func d(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func TestHealth(t *testing.T) {
	start, end := d("2026-10-01"), d("2026-10-10") // 10 days
	cases := []struct {
		state    string
		progress float64
		today    string
		total    int
		want     string
	}{
		{StatePlanned, 0, "2026-10-01", 5, HealthNotStarted},
		{StateClosed, 1, "2026-10-12", 5, HealthClosed},
		{StateActive, 0, "2026-10-03", 0, HealthNoWork},
		{StateActive, 0.5, "2026-10-05", 8, HealthOnTrack}, // elapsed 0.5
		{StateActive, 0.7, "2026-10-05", 8, HealthAhead},   // +0.2
		{StateActive, 0.4, "2026-10-05", 8, HealthBehind},  // -0.1
		{StateActive, 0.1, "2026-10-05", 8, HealthAtRisk},  // -0.4
		{StateActive, 0.5, "2026-10-12", 8, HealthAtRisk},  // past the end, unfinished
		{StateActive, 1.0, "2026-10-12", 8, HealthAhead},   // past the end, finished
		{StateActive, 0, "2026-09-30", 8, HealthOnTrack},   // not begun: elapsed 0
	}
	for _, c := range cases {
		if got := Health(c.state, c.progress, start, end, d(c.today), c.total); got != c.want {
			t.Errorf("%s %.1f %s → %s, want %s", c.state, c.progress, c.today, got, c.want)
		}
	}
}

func TestBurndown(t *testing.T) {
	start, end := d("2026-10-01"), d("2026-10-04") // 4 days
	done := func(s string) *time.Time { t := d(s).Add(10 * time.Hour); return &t }
	work := []BurnItem{{Weight: 5, DoneAt: done("2026-10-02")}, {Weight: 3, DoneAt: done("2026-10-03")}, {Weight: 2}, {Weight: 1, DoneAt: done("2026-09-28")}}
	bp := Burndown(start, end, d("2026-10-03"), work)
	if len(bp) != 5 {
		t.Fatalf("want 5 points, got %d", len(bp))
	}
	// total 11; before start the 1-pointer was done → day0 remaining 10.
	want := []float64{10, 10, 5, 2}
	for i, w := range want {
		if bp[i].Remaining == nil || *bp[i].Remaining != w {
			t.Errorf("day %d remaining = %v, want %v", i, bp[i].Remaining, w)
		}
	}
	if bp[4].Remaining != nil {
		t.Errorf("future day should have no remaining")
	}
	if bp[0].Ideal != 11 || bp[4].Ideal != 0 || bp[2].Ideal != 5.5 {
		t.Errorf("ideal line wrong: %+v", bp)
	}
}

func TestAvgVelocity(t *testing.T) {
	if AvgVelocity(nil) != 0 || AvgVelocity([]int{10, 20, 30, 100}) != 20 || AvgVelocity([]int{7}) != 7 {
		t.Fatal("avg velocity wrong")
	}
}
