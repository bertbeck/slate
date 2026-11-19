package dashboard

import "testing"

func TestMedian(t *testing.T) {
	if median(nil) != 0 || median([]int{5}) != 5 || median([]int{1, 9, 3}) != 3 || median([]int{4, 2}) != 3 {
		t.Fatal("median is wrong")
	}
}

func TestOverloaded(t *testing.T) {
	all := []int{8, 8, 10, 20} // median 9, limit 13.5
	if !overloaded(20, all) || overloaded(10, all) || overloaded(13, all) {
		t.Fatal("overloaded rule is wrong")
	}
	if overloaded(40, []int{40, 1}) {
		t.Fatal("with fewer than three people nobody is flagged")
	}
}
