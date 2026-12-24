package shop

import (
	"fmt"
	"os"
	"sort"
)

func price() int { return 3 }

func tax() int { return 4 }

func show() { fmt.Println(price()) }

func quit() { os.Exit(1) }

// order sorts.
func order(a []int) { sort.Ints(a) }
