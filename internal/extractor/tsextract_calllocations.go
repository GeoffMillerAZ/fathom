package extractor

import (
	"regexp"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// These queries run only for standalone locations. The legacy tags matches
// still decide which edges exist, their spellings, and their owners.
const cInvocationQuery = `
(call_expression
  function: (call_expression) @callee
  arguments: (argument_list "(" @invoke))

(expression_statement
  (call_expression
    function: (call_expression
      function: (identifier)
      arguments: (argument_list
        . (comment)*
        (pointer_expression "*" argument: (identifier) @declarator)
        (comment)* .)) @callee))
`

const jsInvocationQuery = `
(call_expression
  function: (parenthesized_expression
    [(function_expression !name) (arrow_function)]) @callee
  arguments: (arguments "(" @invoke))
(call_expression function: (call_expression) @callee
  arguments: (arguments "(" @invoke))
`

const tsInvocationQuery = jsInvocationQuery + `(ERROR) @error`

// A recovery can splice a declaration, directive, or statement into a
// callee. Look for those boundaries inside actual parser ERROR nodes.
var recoveryBoundary = regexp.MustCompile(`(?m);[\t ]*(?:\\[\t ]*)?\r?\n|^[\t ]*#|\b(?:class|struct)[\t ]+\w+[\t ]*\{`)

// tsCallLocationQueries counts the call-location query runs in this process.
// The product path runs none (F52-R2); a test reads it.
var tsCallLocationQueries atomic.Int64

type tsCallRange struct{ start, end uint32 }

type tsCallLocations struct {
	invocations map[tsCallRange]tsengine.Node // outer opener or written C declarator
	errors      []tsengine.Node
	cpp         bool
}

func readTSCallLocations(p *tsengine.Parser, tree *tsengine.Tree, dialect string) (tsCallLocations, error) {
	var query string
	switch dialect {
	case "c":
		query = cInvocationQuery
	case "cpp":
		query = tsErrorQuery
	case "javascript":
		query = jsInvocationQuery
	case "typescript":
		query = tsInvocationQuery
	default:
		return tsCallLocations{}, nil
	}
	key := "call-locations:" + dialect // one query per dialect, never shared by key
	if dialect == "cpp" {
		key = "errors" // also used by the C++ preprocessor
	}
	q, ok := p.Cached(key).(*tsengine.Query)
	if !ok {
		var err error
		q, err = p.CompileQuery(query)
		if err != nil {
			return tsCallLocations{}, err
		}
		p.SetCached(key, q)
	}
	tsCallLocationQueries.Add(1)
	matches, err := q.Run(tree)
	if err != nil {
		return tsCallLocations{}, err
	}
	locations := tsCallLocations{cpp: dialect == "cpp"}
	declarators := make(map[tsCallRange]tsengine.Node)
	for _, m := range matches {
		if len(m.Captures) == 1 {
			locations.errors = append(locations.errors, m.Captures[0].Node)
			continue
		}
		if name, ok := tsCaptureOf(m, "declarator"); ok {
			callee, _ := tsCaptureOf(m, "callee")
			declarators[tsCallRange{callee.StartByte, callee.EndByte}] = name
			continue
		}
		callee, invoke := m.Captures[0].Node, m.Captures[1].Node
		if locations.invocations == nil {
			locations.invocations = make(map[tsCallRange]tsengine.Node)
		}
		locations.invocations[tsCallRange{callee.StartByte, callee.EndByte}] = invoke
	}
	// C parses some typedef-based pointer declarations as T(*name)(args).
	// A standalone statement of this shape may also be a call. Without
	// typedef resolution, use the written operand for that ambiguous shape.
	// Expression contexts such as a return still identify the outer call.
	for key, name := range declarators {
		if _, ok := locations.invocations[key]; ok {
			locations.invocations[key] = name
		}
	}
	sort.Slice(locations.errors, func(i, j int) bool { return locations.errors[i].StartByte < locations.errors[j].StartByte })
	return locations, nil
}

func (l tsCallLocations) crossesRecovery(callee tsengine.Node, src []byte) bool {
	// A recovered statement or declaration spans lines in these captures.
	if len(l.errors) == 0 || !strings.Contains(callee.Text(src), "\n") {
		return false
	}
	first := sort.Search(len(l.errors), func(i int) bool { return l.errors[i].StartByte >= callee.StartByte })
	for _, node := range l.errors[first:] {
		if node.StartByte >= callee.EndByte {
			break
		}
		if node.EndByte <= callee.EndByte && recoveryBoundary.MatchString(node.Text(src)) {
			return true
		}
	}
	return false
}

func (l tsCallLocations) position(m tsengine.Match, site tsengine.Node, original tsCallPosition, spelling string, src []byte) tsCallPosition {
	if l.cpp {
		if name, ok := tsCaptureOf(m, "name"); ok {
			// A query can capture a missing field_identifier as a zero-width
			// name, e.g. when .* is recovered as a member invocation.
			if name.StartByte == name.EndByte {
				return tsCallPosition{offset: original.offset}
			}
		}
		// An error in a receiver can still leave a real named callee.
		// Require boundaries retained in the spelling of the capture too.
		if first := strings.IndexAny(spelling, `;\`); first >= 0 && strings.ContainsAny(spelling[first+1:], ";{}") {
			for _, capture := range m.Captures {
				if (capture.Name == "name" || capture.Name == "call.receiver") && l.crossesRecovery(capture.Node, src) {
					return tsCallPosition{offset: original.offset}
				}
			}
		}
	}
	if invoke, ok := l.invocations[tsCallRange{site.StartByte, site.EndByte}]; ok {
		if l.crossesRecovery(site, src) {
			return tsCallPosition{offset: original.offset}
		}
		return tsCallPosition{invoke.StartByte, invoke.Line()}
	}
	return original
}
