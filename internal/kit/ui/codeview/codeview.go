// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package codeview shows a few lines of a program, a command or its output. Lines
// can be numbered as in their file and copied without the numbers. Long lines wrap,
// because the page is the only scroller.
//
// It knows the words of Go. Another language is shown whole, with fewer marks. It
// needs its CSS after the kit's tokens. The script adds the button that copies, and
// everything else works without it.
package codeview

import (
	_ "embed"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
)

var (
	//go:embed codeview.css
	css string
	//go:embed codeview.js
	script string
)

// CSS is the stylesheet. Load it after the kit's token stylesheet.
func CSS() string { return css }

// Script adds a button to code that was drawn with Options.Copy.
func Script() string { return script }

// Options says how to show the lines.
type Options struct {
	First int  // the number of the first line, or 0 for no numbers
	Copy  bool // offer to copy the lines
	Plain bool // text as it is, such as what a command prints
}

// Render draws the lines.
func Render(source string, o Options) string {
	var p markup.Page
	p.F(`<div class="akx"%s><pre`, markup.When(o.Copy, " data-akx-copy"))
	if o.First > 0 {
		p.F(` class="is-numbered" style="counter-reset:akx %d"`, o.First-1)
	}
	p.F(`><code>`)
	switch {
	case o.Plain:
		p.F(`%s`, source)
	default:
		for _, line := range Lines(source) {
			p.F("<span>%s\n</span>", markup.Raw(line))
		}
	}
	p.F(`</code></pre></div>`)
	return p.String()
}
