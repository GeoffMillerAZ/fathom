package shop

import (
	"fmt"
	"sort"
)

func price() int { return 3 }

func tax() int { return 2 }

func show() { fmt.Println(price()) }

// order sorts.
func order(a []int) { sort.Ints(a) }
