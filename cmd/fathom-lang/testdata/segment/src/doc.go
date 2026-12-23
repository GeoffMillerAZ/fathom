// Package docs is the fixture of the outline -skeleton golden.
package docs

// Greeter says hello.
// It has a method and a documented field.
type Greeter struct {
	// Name is who is greeted.
	Name string

	Count int // trailing comment, not a doc
}

// Hello greets by name.
func (g Greeter) Hello() string { return "hello " + g.Name }

// Detached is separated from its function by a blank line.

func Detached() {}

func Bare() {}
