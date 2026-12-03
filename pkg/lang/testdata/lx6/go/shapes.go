// Package shapes is the fixture of the LX-6 Go doc span reading.
// It is the package doc: there is no package symbol, so it binds nothing.
package shapes

// Plain is a plain block above a function.
func Plain() {}

// Gap is separated from its function by a blank line.

func Gap() {}

/*
Licensed under nothing in particular.
*/

// NoGapAfterLicense follows a license header that has a gap above it.
func NoGapAfterLicense() {}

/*
Block is a multi-line
block comment above a function.
*/
func Block() {}

// Directive carries a go directive line, which go/ast counts as doc.
//
//go:noinline
func Directive() {}

// Trailing has a same-line comment on the declaration line.
func Trailing() {} // not a doc of anything

func Below() {}

// WithDoc is the doc of the function after Below.
func WithDoc() {}

func SameLine() {} // trailing comment, below a function with no doc

// OneLine has two fields on adjacent lines.
type OneLine struct {
	P int
	Q int
}

/* BeforeOnLine ends on the declaration line. */
func BeforeOnLine() {}

// Recv is a method with a doc.
func (r Recv) Method() {}

// Recv is a struct with field docs and trailing comments.
type Recv struct {
	// Field has a doc above.
	Field int

	Plain2 int // trailing comment is not a doc

	// A and B share one spec doc.
	A, B string

	// Embedded is an embedded field with a doc.
	Embedded
}

type Embedded struct{}

// Single is a single spec without parentheses: GenDecl.Doc is its doc.
type Single int

type (
	// InGroup has its own spec doc.
	InGroup int

	// AlsoInGroup has its own spec doc.
	AlsoInGroup struct{}

	NoDocInGroup int
)

// Group doc of a parenthesized group, which does not bind to its specs.
type (
	GroupDocOnly int
)

// Consts is the doc of the whole const group.
const (
	// One has its own doc.
	One = 1
	Two = 2 // trailing
)

// Single const without parentheses.
const Solo = 3

// Pair shares its spec doc across both names.
var Pair, Other int

// Iface is an interface with method docs.
type Iface interface {
	// Do is documented.
	Do()

	Undocumented()
}

// Alias is an alias declaration.
type Alias = Recv

// //////
// Decor is a block under a banner of slashes.
func Decor() {}

// EmptyFirst starts with an empty comment line.
func EmptyFirst() {}

func Last() {}

// Dangling comment at the end of the file binds to nothing.
