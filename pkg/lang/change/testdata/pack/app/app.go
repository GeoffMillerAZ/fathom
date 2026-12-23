// Package app serves orders.
package app

import (
	"example.test/pack/store"
)

// Limit is the most lines of one order.
const Limit = 100

// Request is one call.
type Request struct {
	ID    string
	Lines int
}

// Total counts the lines of a stored order.
func Total(db *store.DB, r Request) (int, error) {
	if r.Lines > Limit {
		return 0, errTooLong
	}
	order, err := db.Load(store.Key(r.ID))
	if err != nil {
		return 0, err
	}
	return count(order.Lines), nil
}

func count(lines []store.Line) int {
	n := 0
	for _, l := range lines {
		n += l.Quantity
	}
	return n
}
