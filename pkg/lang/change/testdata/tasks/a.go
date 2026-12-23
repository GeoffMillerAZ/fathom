package tasks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var errEmpty = errors.New("empty")

// Upper is used by an external test.
func Upper(s string) string {
	return strings.ToUpper(s)
}

func double(n int) string {
	return strconv.Itoa(n * 2)
}

type Box struct{ n int }

func (b *Box) Add(d int) int {
	defer func() { _ = recover() }()
loop:
	for range d {
		b.n++
		continue loop
	}
	return b.n
}

func (b *Box) Name() string { return fmt.Sprint(b.n) }

type Other struct{}

func (Other) Name() string { return "" }

func Max[T int | float64](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func viaHelper() int { return 1 }

func benched() int { return 2 }

func shadowed() int { return 3 }

func unused() error { return errEmpty }
