package view

import (
	"bytes"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reasons a GitHub Actions expression may read a name its text does not write.
const (
	reasonSecretsInherit = "secrets-inherit"
	reasonUnclosed       = "unclosed-expression"
	reasonUnplaced       = "unplaced"
)

// actionsContexts are the expression contexts of a workflow, lowercased.
var actionsContexts = map[string]bool{
	"env": true, "github": true, "inputs": true, "job": true, "jobs": true, "matrix": true,
	"needs": true, "runner": true, "secrets": true, "steps": true, "strategy": true, "vars": true,
}

// actionsName splits a searched name when it is a context path such as secrets.X or needs.J.outputs.O.
func actionsName(name string) []string {
	parts := strings.Split(strings.ToLower(name), ".")
	if len(parts) < 2 || !actionsContexts[parts[0]] || slices.Contains(parts, "") {
		return nil
	}
	return parts
}

// actionsFile says whether a tree path is a workflow or an action manifest.
func actionsFile(name string) bool {
	ext := path.Ext(name)
	if ext != ".yml" && ext != ".yaml" {
		return false
	}
	return strings.TrimSuffix(path.Base(name), ext) == "action" || strings.HasSuffix("/"+path.Dir(name), "/.github/workflows")
}

// actionsRead is the state of one file's read.
type actionsRead struct {
	src    []byte
	lines  []int
	name   []string
	index  lang.SourceIndex
	out    *OccurrenceResult
	spell  string
	starts []int // the offset of every node, sorted: a scalar ends before the next one
	end    int   // the search of the text in hand stops here
	misses int   // texts of the scalar in hand that the source does not hold as one run
	at     struct{ line, column, offset int }
}

// maxActionsMisses stops the search for text a scalar does not hold, so a file cannot make every search a long one.
const maxActionsMisses = 16

func (r *actionsRead) collect(n *yaml.Node, starts []int) []int {
	if n.Kind != yaml.DocumentNode {
		starts = append(starts, r.offset(n))
	}
	for _, child := range n.Content {
		starts = r.collect(child, starts)
	}
	return starts
}

// find returns the offset of text before the end of the scalar in hand, counted from from, or -1.
func (r *actionsRead) find(from int, text string) int {
	if r.misses > maxActionsMisses || from > r.end {
		return -1
	}
	// A folded expression is longer in the source than decoded, by its indentation.
	at := bytes.Index(r.src[from:min(r.end, from+4*len(text)+4096)], []byte(text))
	if at < 0 {
		r.misses++
	}
	return at
}

// readActionsOccurrences reads one whole workflow or action file or gives the reason it is a skip. A name matches
// without case, as expressions read their contexts.
func readActionsOccurrences(src []byte, name string) (*OccurrenceResult, string) {
	if !utf8.Valid(src) {
		return nil, "unreadable"
	}
	r := &actionsRead{
		src: src, lines: []int{0}, name: actionsName(name), index: lang.NewSourceIndex(src),
		out: &OccurrenceResult{Ranges: []lang.SourceRange{}}, spell: strings.ToLower(name),
	}
	for i, c := range string(src) {
		// The line breaks yaml.v3 counts.
		if c == '\n' || c == 0x85 || c == 0x2028 || c == 0x2029 || (c == '\r' && (i+1 == len(src) || src[i+1] != '\n')) {
			r.lines = append(r.lines, i+utf8.RuneLen(c))
		}
	}
	decoder := yaml.NewDecoder(bytes.NewReader(src))
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		if err := decoder.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, "syntax-errors"
		}
		docs = append(docs, &doc)
	}
	for _, doc := range docs {
		r.starts = r.collect(doc, r.starts)
	}
	slices.Sort(r.starts)
	for _, doc := range docs {
		r.node(doc, nil)
	}
	slices.SortStableFunc(r.out.Ranges, func(a, b lang.SourceRange) int { return a.StartByte - b.StartByte })
	slices.SortStableFunc(r.out.Unknown, func(a, b OccurrenceUnknown) int { return a.Range.StartByte - b.Range.StartByte })
	return r.out, ""
}

// node walks a document. keys holds the mapping keys from the root, with "-" for a sequence entry.
func (r *actionsRead) node(n *yaml.Node, keys []string) {
	for _, comment := range []string{n.HeadComment, n.LineComment, n.FootComment} {
		r.out.CommentMatches += referenceCount(strings.ToLower(comment), r.spell)
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, child := range n.Content {
			r.node(child, keys)
		}
	case yaml.SequenceNode:
		for _, child := range n.Content {
			r.node(child, append(keys, "-"))
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			r.node(n.Content[i], append(keys, "\x00key"))
			r.node(n.Content[i+1], append(keys, n.Content[i].Value))
		}
	case yaml.ScalarNode:
		r.scalar(n, keys)
	case yaml.AliasNode:
		// An if or a needs written as an alias means here what its anchor holds, which this place does not write.
		if target := n.Alias; target != nil && (actionsCondition(keys) || actionsNeeds(keys)) {
			values := []*yaml.Node{target}
			if target.Kind == yaml.SequenceNode {
				values = target.Content
			}
			for _, value := range values {
				if value.Kind == yaml.ScalarNode {
					used := *value
					used.Line, used.Column, used.Style, used.HeadComment, used.LineComment, used.FootComment = n.Line, n.Column, 0, "", "", ""
					r.scalar(&used, keys)
				}
			}
		}
	}
}

func (r *actionsRead) offset(n *yaml.Node) int {
	if n.Line < 1 || n.Line > len(r.lines) {
		return 0
	}
	at, column := r.lines[n.Line-1], 1
	if r.at.line == n.Line && r.at.column <= n.Column {
		at, column = r.at.offset, r.at.column
	}
	for ; column < n.Column && at < len(r.src); column++ {
		_, size := utf8.DecodeRune(r.src[at:])
		at += size
	}
	r.at.line, r.at.column, r.at.offset = n.Line, column, at
	return at
}

// job says whether keys name the member of a job.
func actionsJobKey(keys []string, member string) bool {
	return len(keys) == 3 && keys[0] == "jobs" && keys[2] == member
}

// actionsNeeds says whether keys name the needs of a job or one of its entries.
func actionsNeeds(keys []string) bool {
	return actionsJobKey(keys, "needs") || (len(keys) == 4 && keys[0] == "jobs" && keys[2] == "needs" && keys[3] == "-")
}

// condition says whether a scalar is the if of a job or a step, which is an expression without ${{ }}.
func actionsCondition(keys []string) bool {
	n := len(keys)
	if n == 2 && keys[0] == "runs" && (keys[1] == "pre-if" || keys[1] == "post-if") {
		return true
	}
	return actionsJobKey(keys, "if") || (n >= 3 && keys[n-1] == "if" && keys[n-2] == "-" && keys[n-3] == "steps")
}

func (r *actionsRead) scalar(n *yaml.Node, keys []string) {
	from := r.offset(n)
	r.end, r.misses = len(r.src), 0
	if next, _ := slices.BinarySearch(r.starts, from+1); next < len(r.starts) {
		r.end = r.starts[next]
	}
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		if nl := bytes.IndexByte(r.src[from:], '\n'); nl >= 0 {
			from += nl + 1 // the header line holds only the indicator and a comment
		}
	}
	// What depends on a job: its name in another job's needs.
	if actionsNeeds(keys) && len(r.name) == 2 && r.name[0] == "needs" && strings.ToLower(n.Value) == r.name[1] {
		r.found(&from, n.Value, "")
	}
	if actionsJobKey(keys, "secrets") && n.Value == "inherit" && r.name[0] == "secrets" {
		r.found(&from, n.Value, reasonSecretsInherit)
	}
	value := n.Value
	var text strings.Builder
	if actionsCondition(keys) && !strings.Contains(value, "${{") {
		r.expression(value, &from)
		return
	}
	for {
		open := strings.Index(value, "${{")
		if open < 0 {
			break
		}
		text.WriteString(value[:open])
		text.WriteByte(' ')
		value = value[open+3:]
		if at := r.find(from, "${{"); at >= 0 {
			from += at + 3
		}
		end := actionsClose(value)
		if end < 0 {
			here := from
			r.found(&here, "", reasonUnclosed)
			return
		}
		r.expression(value[:end], &from)
		value = value[end+2:]
	}
	text.WriteString(value)
	r.out.StringMatches += referenceCount(strings.ToLower(text.String()), r.spell)
}

// actionsClose returns the offset of the }} that ends an expression, outside its quoted strings, or -1.
func actionsClose(s string) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\'':
			quoted = !quoted
		case !quoted && strings.HasPrefix(s[i:], "}}"):
			return i
		}
	}
	return -1
}

// pass moves *from past the next place text is written, if the source holds it.
func (r *actionsRead) pass(from *int, text string) {
	if at := r.find(*from, text); at >= 0 {
		*from += at + len(text)
	}
}

// found records the next place text is written from *from, as a read or as an unknown with its reason. Text that
// the source does not hold as one run is an unknown at *from.
func (r *actionsRead) found(from *int, text, reason string) {
	start, end := *from, *from
	if at := r.find(*from, text); at >= 0 {
		start, end = *from+at, *from+at+len(text)
		*from = end
	} else if at := r.find(*from, strings.ReplaceAll(text, "'", "''")); at >= 0 && strings.Contains(text, "'") {
		start, end = *from+at, *from+at+len(text)+strings.Count(text, "'")
		*from = end
	} else {
		reason = reasonUnplaced
	}
	span, _ := r.index.Range(start, end)
	if reason == "" {
		r.out.Ranges = append(r.out.Ranges, span)
		return
	}
	r.out.Unknown = append(r.out.Unknown, OccurrenceUnknown{Range: span, Reason: reason})
}

func actionsWord(b byte) bool {
	return b == '_' || b == '-' || (b|0x20 >= 'a' && b|0x20 <= 'z') || (b >= '0' && b <= '9')
}

// expression judges every context chain of one expression against the searched name.
func (r *actionsRead) expression(x string, from *int) {
	skipString := func(i int) int {
		for i++; i < len(x); i++ {
			if x[i] == '\'' {
				return i + 1
			}
		}
		return len(x)
	}
	space := func(i int) int {
		for i < len(x) && strings.IndexByte(" \t\r\n", x[i]) >= 0 {
			i++
		}
		return i
	}
	for i := 0; i < len(x); {
		switch {
		case x[i] == '\'':
			end := skipString(i)
			r.out.StringMatches += referenceCount(strings.ToLower(x[i:end]), r.spell)
			r.pass(from, x[i:end])
			i = end
			continue
		case !actionsWord(x[i]):
			i++
			continue
		}
		start := i
		for i < len(x) && actionsWord(x[i]) {
			i++
		}
		root := strings.ToLower(x[start:i])
		before := start
		for before > 0 && strings.IndexByte(" \t\r\n", x[before-1]) >= 0 {
			before--
		}
		if !actionsContexts[root] || (before > 0 && x[before-1] == '.') || strings.HasPrefix(x[space(i):], "(") {
			r.pass(from, x[start:i])
			continue
		}
		parts, ends, computed := []string{root}, []int{i}, false
	chain:
		for ; i < len(x); ends = append(ends, i) {
			at := space(i)
			if at >= len(x) || (x[at] != '.' && x[at] != '[') {
				break
			}
			switch i = at; {
			case x[i] == '.' && space(i+1) < len(x) && x[space(i+1)] == '*':
				parts, i = append(parts, "*"), space(i+1)+1
			case x[i] == '.':
				first := space(i + 1)
				j := first
				for j < len(x) && actionsWord(x[j]) {
					j++
				}
				parts, i = append(parts, strings.ToLower(x[first:j])), j
			case x[i] == '[' && i+1 < len(x) && x[i+1] == '\'':
				end := skipString(i + 1)
				if end >= len(x) || x[end] != ']' {
					computed = true
					break chain
				}
				parts, i = append(parts, strings.ToLower(x[i+2:end-1])), end+1
			case x[i] == '[':
				computed = true // the key is read by the loop outside, as a chain of its own
				break chain
			default:
				break chain
			}
		}
		// A called workflow reads its own jobs as jobs.J, and a dispatched one its inputs as github.event.inputs.
		skip := 0
		if r.name[0] == "inputs" && len(parts) > 2 && parts[0] == "github" && parts[1] == "event" && parts[2] == "inputs" {
			skip = 2
		}
		n := 0
		for n+skip < len(parts) && n < len(r.name) && (parts[n+skip] == r.name[n] || parts[n+skip] == "*" ||
			(n == 0 && r.name[0] == "needs" && parts[0] == "jobs")) {
			n++
		}
		holds := n+skip == len(parts) ||
			(r.name[0] == "inputs" && parts[0] == "github" && (len(parts) == 1 || (len(parts) == 2 && parts[1] == "event")))
		switch text := x[start:i]; {
		case n == len(r.name):
			r.found(from, x[start:ends[n+skip-1]], "")
			r.pass(from, x[ends[n+skip-1]:i])
		case holds && computed:
			r.found(from, text, reasonComputedAccess)
		case holds:
			r.found(from, text, reasonWholeValue)
		default:
			r.pass(from, text)
		}
	}
}
