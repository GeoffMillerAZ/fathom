package deps

import (
	"go/build/constraint"
	"testing"
)

// The union rule is cmd/go's "any tag" evaluation: every tag but ignore is
// satisfied in either polarity, ignore never.
func TestGoUnionAnyTagRule(t *testing.T) {
	for expr, want := range map[string]bool{
		"//go:build linux":              true,
		"//go:build !linux":             true,
		"//go:build linux && !linux":    true,
		"//go:build ignore":             false,
		"//go:build !ignore":            true,
		"//go:build ignore || linux":    true,
		"//go:build ignore && linux":    false,
		"//go:build !(linux || ignore)": true,
		"//go:build !(ignore && linux)": true,
		"// +build ignore":              false,
		"// +build linux,!linux darwin": true,
		"//go:build go1.99 && !cgo":     true,
	} {
		x, err := constraint.Parse(expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if got := goAnyTag(x, true); got != want {
			t.Errorf("%s = %v, want %v", expr, got, want)
		}
	}
}

// The header is read as cmd/go/internal/imports reads it: a //go:build line
// in a doc comment counts, the last of several decides (correction e), and a
// plus-build line counts only in the comment block a blank line ends, and only
// where no //go:build line is present.
func TestGoUnionHeader(t *testing.T) {
	for name, tc := range map[string]struct {
		src             string
		admitted, names bool
	}{
		"doc comment go:build":           {"// Package p.\n//go:build ignore\npackage p\n", false, true},
		"last of several decides, admit": {"//go:build ignore\n\n// Doc.\n//go:build linux\npackage p\n", true, false},
		"last of several decides, deny":  {"//go:build linux\n\n// Doc.\n//go:build ignore\npackage p\n", false, true},
		"plus build before blank line":   {"// +build ignore\n\npackage p\n", false, true},
		"plus build in doc comment":      {"// +build ignore\npackage p\n", true, false},
		"go:build wins over plus build":  {"//go:build linux\n// +build ignore\n\npackage p\n", true, false},
		"after the package clause":       {"package p\n\n//go:build ignore\n", true, false},
		"unparsable go:build":            {"//go:build (linux\n\npackage p\n", false, false},
		"block comment hides go:build":   {"/*\n//go:build ignore\n*/\n\npackage p\n", true, false},
	} {
		admitted, names := goUnionAdmits([]byte(tc.src))
		if admitted != tc.admitted || names != tc.names {
			t.Errorf("%s: admitted %v names ignore %v, want %v %v", name, admitted, names, tc.admitted, tc.names)
		}
	}
}
