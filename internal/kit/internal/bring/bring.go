// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package bring is the script with which a list, a chart and a live page put a part of a page in
// the place of the one that stands there.
//
// Whoever replaced something says so with the event ak:page on the document. Its detail has the page
// that the part came from, and asked, which is whether somebody pressed something. A part with a script
// of its own prepares what is new when it hears it.
package bring

import (
	_ "embed"
	"strings"
)

//go:embed bring.js
var script string

// Before puts the script in front of one that needs it.
func Before(own string) string { return script + "\n;\n" + own }

// Without takes the script out of a file that a page loads after one that has it.
func Without(file string) string { return strings.ReplaceAll(file, script, "") }
