package deps

import (
	"bytes"
	"context"
	"go/build/constraint"
	"strings"
)

type goBuildHeader struct {
	lines   []int
	exprs   []constraint.Expr
	invalid bool
}

// configuredGoHeader separates the leading comment region from the initial
// //-only region whose last blank line ends the legacy constraint section.
// Record physical line numbers for the reader's existing directive emissions.
func configuredGoHeader(source []byte) goBuildHeader {
	var modern, legacy []string
	var modernLines, legacyLines []int
	var legacyEnd int
	var inBlock, pastLegacy, binaryOnly bool
	source = bytes.TrimPrefix(source, []byte{0xef, 0xbb, 0xbf})
lines:
	for index, raw := range bytes.Split(source, []byte{'\n'}) {
		line := bytes.TrimSpace(raw)
		if len(line) == 0 && !pastLegacy {
			legacyEnd = len(legacy)
			continue
		}
		if !bytes.HasPrefix(line, []byte("//")) {
			pastLegacy = true
		}
		if !inBlock {
			text := string(line)
			switch {
			case constraint.IsGoBuild(text):
				modern = append(modern, text)
				modernLines = append(modernLines, index+1)
			case !pastLegacy && constraint.IsPlusBuild(text):
				legacy = append(legacy, text)
				legacyLines = append(legacyLines, index+1)
			case text == "//go:binary-only-package":
				binaryOnly = true
			}
		}
		for len(line) != 0 {
			if inBlock {
				end := bytes.Index(line, []byte("*/"))
				if end < 0 {
					continue lines
				}
				inBlock = false
				line = bytes.TrimSpace(line[end+2:])
				continue
			}
			if bytes.HasPrefix(line, []byte("//")) {
				continue lines
			}
			if !bytes.HasPrefix(line, []byte("/*")) {
				break lines
			}
			inBlock = true
			line = bytes.TrimSpace(line[2:])
		}
	}
	h := goBuildHeader{invalid: binaryOnly || len(modern) > 1}
	h.lines = append(modernLines, legacyLines[:legacyEnd]...)
	if h.invalid {
		return h
	}
	selected := legacy[:legacyEnd]
	if len(modern) == 1 {
		selected = modern
	}
	for _, line := range selected {
		expr, err := constraint.Parse(line)
		if err != nil {
			h.invalid = true
			return h
		}
		h.exprs = append(h.exprs, expr)
	}
	return h
}

// evaluateConstraint returns a verdict under the current assignment and, if
// the expression varies, one unresolved tag that can still affect it.
func (target goBuildTarget) evaluateConstraint(expr constraint.Expr, assigned map[string]goBuildSelection) (goBuildSelection, string) {
	switch node := expr.(type) {
	case *constraint.TagExpr:
		if strings.Contains(node.Tag, ".") {
			if verdict, ok := assigned[node.Tag]; ok {
				return verdict, ""
			}
			return goBuildUndecided, node.Tag
		}
		if target.tag(node.Tag) {
			return goBuildIn, ""
		}
		return goBuildOut, ""
	case *constraint.NotExpr:
		verdict, tag := target.evaluateConstraint(node.X, assigned)
		switch verdict {
		case goBuildIn:
			return goBuildOut, ""
		case goBuildOut:
			return goBuildIn, ""
		}
		return verdict, tag
	case *constraint.AndExpr:
		left, leftTag := target.evaluateConstraint(node.X, assigned)
		if left == goBuildOut {
			return goBuildOut, ""
		}
		right, rightTag := target.evaluateConstraint(node.Y, assigned)
		if right == goBuildOut {
			return goBuildOut, ""
		}
		if left == goBuildUndecided {
			return left, leftTag
		}
		return right, rightTag
	case *constraint.OrExpr:
		left, leftTag := target.evaluateConstraint(node.X, assigned)
		if left == goBuildIn {
			return goBuildIn, ""
		}
		right, rightTag := target.evaluateConstraint(node.Y, assigned)
		if right == goBuildIn {
			return goBuildIn, ""
		}
		if left == goBuildUndecided {
			return left, leftTag
		}
		return right, rightTag
	}
	return goBuildUndecided, ""
}

// selection returns a definite answer only when every assignment of dotted
// tags gives that answer for the entire header.
func (h goBuildHeader) selection(ctx context.Context, target goBuildTarget) goBuildSelection {
	if h.invalid {
		return goBuildUndecided
	}
	assigned := make(map[string]goBuildSelection)
	var decide func() goBuildSelection
	decide = func() goBuildSelection {
		if ctx.Err() != nil {
			return goBuildUndecided
		}
		var varying string
		for _, expr := range h.exprs {
			verdict, tag := target.evaluateConstraint(expr, assigned)
			if verdict == goBuildOut {
				return goBuildOut
			}
			if verdict == goBuildUndecided {
				if tag == "" {
					return goBuildUndecided
				}
				if varying == "" {
					varying = tag
				}
			}
		}
		if varying == "" {
			return goBuildIn
		}

		// The same assignment applies to every occurrence of this tag.
		assigned[varying] = goBuildOut
		defer delete(assigned, varying)
		without := decide()
		if without == goBuildUndecided {
			return without
		}
		assigned[varying] = goBuildIn
		if without == decide() {
			return without
		}
		return goBuildUndecided
	}
	return decide()
}
