// Package a is reached by an import of the consumer.
package a

import (
	"embed"
	_ "unsafe"

	"example.com/needs/lib/b"
)

//go:embed static/*.txt
var static embed.FS

//go:linkname e example.com/needs/lib/e.E
func e() int

// A answers through b.
func A() int { _ = static; return b.B() }
