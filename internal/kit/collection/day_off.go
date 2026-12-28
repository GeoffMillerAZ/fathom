// Copied from app-kit. Return a fix with: slipstock back app-kit

//go:build !appkitdev

package collection

const dayOn = false

type dayCollection struct{}

func (c *Collection[T]) dayID(_ int, id string) string { return id }
func (c *Collection[T]) dayTitle(title string) string  { return title }
