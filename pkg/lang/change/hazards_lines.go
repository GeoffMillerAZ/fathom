package change

import "slices"

// maxLineEdits bounds the line diff of one file.
const maxLineEdits = 4000

// changedLines marks the lines of old that a shortest line diff removes and the
// lines of now that it adds (Myers). ok is false past maxLineEdits.
func changedLines(old, now []string) (removed, added []bool, ok bool) {
	removed, added = make([]bool, len(old)), make([]bool, len(now))
	lo := 0
	for lo < len(old) && lo < len(now) && old[lo] == now[lo] {
		lo++
	}
	n, m := len(old), len(now)
	for n > lo && m > lo && old[n-1] == now[m-1] {
		n, m = n-1, m-1
	}
	a, b := old[lo:n], now[lo:m]
	// v[d+k] is the furthest x on diagonal k after d edits.
	var trace [][]int
	v := []int{0}
	edits := -1
	for d := 0; edits < 0; d++ {
		if d > maxLineEdits {
			return nil, nil, false
		}
		next := make([]int, 2*d+1)
		for k := -d; k <= d; k += 2 {
			x := 0
			if d > 0 {
				if k == -d || k != d && v[d-1+k-1] < v[d-1+k+1] {
					x = v[d-1+k+1]
				} else {
					x = v[d-1+k-1] + 1
				}
			}
			y := x - k
			for x < len(a) && y < len(b) && a[x] == b[y] {
				x, y = x+1, y+1
			}
			next[d+k] = x
			if x >= len(a) && y >= len(b) {
				edits = d
				break
			}
		}
		v = next
		trace = append(trace, next)
	}
	x, y := len(a), len(b)
	for _, prev := range slices.Backward(trace[:edits]) {
		d := (len(prev) + 1) / 2
		k := x - y
		if k == -d || k != d && prev[d-1+k-1] < prev[d-1+k+1] {
			px := prev[d-1+k+1]
			x, y = px, px-(k+1)
			added[lo+y] = true
		} else {
			px := prev[d-1+k-1]
			x, y = px, px-(k-1)
			removed[lo+x] = true
		}
	}
	return removed, added, true
}
