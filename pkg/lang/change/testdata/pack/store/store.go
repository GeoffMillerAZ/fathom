// Package store keeps orders.
package store

import "errors"

// Key names one order.
type Key string

// Line is one line of an order.
type Line struct {
	Quantity int
}

// Order is what a key names.
type Order struct {
	Lines []Line
}

// DB holds orders.
type DB struct {
	orders map[Key]Order
}

// Load returns the order of a key.
func (d *DB) Load(k Key) (Order, error) {
	o, ok := d.orders[k]
	if !ok {
		return Order{}, errors.New("missing")
	}
	return o, nil
}

// Unused is named by nothing.
func Unused() {}
