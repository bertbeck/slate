package sprints

import (
	"time"
)

// Health states.
const (
	HealthNotStarted = "not_started"
	HealthNoWork     = "no_work"
	HealthAhead      = "ahead"
	HealthOnTrack    = "on_track"
	HealthBehind     = "behind"
	HealthAtRisk     = "at_risk"
	HealthClosed     = "closed"
)

func dayOnly(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Health compares progress (0..1) with elapsed time (0..1) for an active sprint.
func Health(state string, progress float64, start, end, today time.Time, totalWork int) string {
	switch state {
	case StatePlanned:
		return HealthNotStarted
	case StateClosed:
		return HealthClosed
	}
	if totalWork == 0 {
		return HealthNoWork
	}
	start, end, today = dayOnly(start), dayOnly(end), dayOnly(today)
	days := int(end.Sub(start).Hours()/24) + 1
	if days < 1 {
		days = 1
	}
	if today.After(end) {
		if progress >= 0.999 {
			return HealthAhead
		}
		return HealthAtRisk
	}
	elapsedDays := int(today.Sub(start).Hours()/24) + 1
	if elapsedDays < 0 {
		elapsedDays = 0
	}
	elapsed := float64(elapsedDays) / float64(days)
	if elapsed > 1 {
		elapsed = 1
	}
	diff := progress - elapsed
	switch {
	case diff >= 0.1:
		return HealthAhead
	case diff >= -0.05:
		return HealthOnTrack
	case diff >= -0.2:
		return HealthBehind
	default:
		return HealthAtRisk
	}
}

// BurnItem is the part of an item the burndown needs.
type BurnItem struct {
	Weight int // points, or 1 when the sprint is counted by items
	DoneAt *time.Time
}

// Burndown builds N+1 points (day 0 = start of sprint, day k = end of day k).
// Items done before the sprint began count as done at day 0. Future days have no Remaining.
func Burndown(start, end, today time.Time, work []BurnItem) []BurnPoint {
	start, end, today = dayOnly(start), dayOnly(end), dayOnly(today)
	n := int(end.Sub(start).Hours()/24) + 1
	if n < 1 {
		n = 1
	}
	total := 0
	for _, w := range work {
		total += w.Weight
	}
	out := make([]BurnPoint, 0, n+1)
	for k := 0; k <= n; k++ {
		var cutoff time.Time
		date := start
		if k == 0 {
			cutoff = start // done before the start of day 1
		} else {
			date = start.AddDate(0, 0, k-1)
			cutoff = date.AddDate(0, 0, 1) // end of that day
		}
		bp := BurnPoint{Day: k, Date: date.Format("2006-01-02"), Ideal: round1(float64(total) * float64(n-k) / float64(n))}
		visible := k == 0 || !date.After(today)
		if visible {
			done := 0
			for _, w := range work {
				if w.DoneAt != nil && w.DoneAt.Before(cutoff) {
					done += w.Weight
				}
			}
			rem := float64(total - done)
			bp.Remaining = &rem
		}
		out = append(out, bp)
	}
	return out
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

// AvgVelocity averages completed points over the given closed sprints (newest first, up to 3).
func AvgVelocity(completed []int) float64 {
	if len(completed) > 3 {
		completed = completed[:3]
	}
	if len(completed) == 0 {
		return 0
	}
	sum := 0
	for _, c := range completed {
		sum += c
	}
	return round1(float64(sum) / float64(len(completed)))
}
