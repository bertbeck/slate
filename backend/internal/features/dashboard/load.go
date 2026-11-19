package dashboard

import "sort"

// median of the values; 0 for none.
func median(vals []int) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]int(nil), vals...)
	sort.Ints(s)
	n := len(s)
	if n%2 == 1 {
		return float64(s[n/2])
	}
	return float64(s[n/2-1]+s[n/2]) / 2
}

// overloaded reports whether open points are more than 1.5 times the team median (SPEC §3.9).
// With fewer than three people there is no meaningful median, so nobody is flagged.
func overloaded(points int, all []int) bool {
	if len(all) < 3 {
		return false
	}
	m := median(all)
	return m > 0 && float64(points) > 1.5*m
}
