// Copied from app-kit. Return a fix with: slipstock back app-kit

//go:build appkitdev

package collection

import (
	"fmt"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/probe"
)

const dayOn = probe.On

type dayCollection struct{ mode string }

// DevDay gives repeated sample records distinct web identities without changing the records.
func (c *Collection[T]) DevDay(mode string) *Collection[T] {
	copy := *c
	copy.day.mode = mode
	return &copy
}

func (c *Collection[T]) dayID(i int, id string) string {
	if c.day.mode == "many" {
		return fmt.Sprintf("%s-day-%05d", id, i+1)
	}
	return id
}

func (c *Collection[T]) dayTitle(title string) string {
	if c.day.mode == "long" {
		return title + " -- " + strings.Repeat("A deliberately long record title for checking layout at narrow and wide sizes. ", 5)
	}
	return title
}
