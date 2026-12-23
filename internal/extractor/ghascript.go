package extractor

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const ghaScriptKey = "gha.script.expression"

// ghaUntrusted is GitHub's published list of contexts an outside person can
// write, as actionlint carries it. An asterisk stands for an array element.
var ghaUntrusted = []string{
	"github.event.comment.body",
	"github.event.commits.*.author.email",
	"github.event.commits.*.author.name",
	"github.event.commits.*.message",
	"github.event.discussion.body",
	"github.event.discussion.title",
	"github.event.head_commit.author.email",
	"github.event.head_commit.author.name",
	"github.event.head_commit.message",
	"github.event.issue.body",
	"github.event.issue.title",
	"github.event.pages.*.page_name",
	"github.event.pull_request.body",
	"github.event.pull_request.head.label",
	"github.event.pull_request.head.ref",
	"github.event.pull_request.head.repo.default_branch",
	"github.event.pull_request.title",
	"github.event.review.body",
	"github.event.review_comment.body",
	"github.head_ref",
}

// ghaWorkflowRunUntrusted are fields of a workflow_run event that the author of
// the triggering run writes. actionlint's list does not carry them.
var ghaWorkflowRunUntrusted = []string{
	"github.event.workflow_run.display_title",
	"github.event.workflow_run.head_branch",
	"github.event.workflow_run.head_commit.author.email",
	"github.event.workflow_run.head_commit.author.name",
	"github.event.workflow_run.head_commit.committer.email",
	"github.event.workflow_run.head_commit.committer.name",
	"github.event.workflow_run.head_commit.message",
	"github.event.workflow_run.head_repository.default_branch",
	"github.event.workflow_run.head_repository.description",
}

var ghaOutsideWritable = slices.Concat(ghaUntrusted, ghaWorkflowRunUntrusted)

// readGHAScriptExpressions classifies each expression pasted into a run script
// or a github-script input, for job steps and composite action steps. The fact
// carries the line and the class. No expression text leaves the reader.
func readGHAScriptExpressions(result *DocResult, doc *yaml.Node, src []byte, workflow, action string) {
	lines := bytes.SplitAfter(src, []byte("\n"))
	// An alias repeats its anchor's steps. The budget stops a document that
	// expands without end.
	budget := 100_000
	var steps func(owner string, nodes *yaml.Node)
	steps = func(owner string, nodes *yaml.Node) {
		if nodes = ghaFollow(nodes); nodes == nil || nodes.Kind != yaml.SequenceNode {
			return
		}
		for i, step := range nodes.Content {
			if budget--; budget < 0 {
				ghaUnknown(result, owner, ghaScriptKey, "expansion-limit", nodes.Line)
				return
			}
			step = ghaFollow(step)
			entity := owner + "[" + strconv.Itoa(i) + "]"
			readGHAScript(result, entity, ghaFollow(ghaField(step, "run")), lines)
			if use := ghaFollow(ghaField(step, "uses")); use != nil && strings.HasPrefix(strings.ToLower(use.Value), "actions/github-script@") {
				for key, value := range ghaMappings(ghaFollow(ghaField(step, "with"))) {
					if strings.EqualFold(key.Value, "script") {
						readGHAScript(result, entity, ghaFollow(value), lines)
					}
				}
			}
			steps(entity+"/parallel", ghaField(step, "parallel"))
		}
	}
	if workflow != "" {
		for key, job := range ghaMappings(ghaFollow(ghaField(doc, "jobs"))) {
			steps(key.Value+"/steps", ghaField(ghaFollow(job), "steps"))
		}
	}
	if action != "" {
		steps(action+"/steps", ghaField(ghaFollow(ghaField(doc, "runs")), "steps"))
	}
}

func readGHAScript(result *DocResult, entity string, script *yaml.Node, lines [][]byte) {
	if script == nil || script.Kind != yaml.ScalarNode {
		return
	}
	// The value folds and strips lines, so each line is found in the source.
	// The nth opening in the value is the nth one from where the scalar starts.
	row, offset := script.Line-1, 0
	if script.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		row++
	} else if row < len(lines) {
		for n := 1; n < script.Column && offset < len(lines[row]); n++ {
			_, size := utf8.DecodeRune(lines[row][offset:])
			offset += size
		}
	}
	for rest := script.Value; ; {
		_, body, found := strings.Cut(rest, "${{")
		if !found {
			return
		}
		line := 0
		for ; row < len(lines); row, offset = row+1, 0 {
			if at := bytes.Index(lines[row][offset:], []byte("${{")); at >= 0 {
				offset += at + 3
				line = row + 1
				break
			}
		}
		class, end := "unknown:unterminated", ghaExpressionEnd(body)
		rest = body
		if end >= 0 {
			class, rest = classifyGHAScriptExpression(body[:end]), body[end+2:]
			// An opening inside a string literal is not another expression.
			for range strings.Count(body[:end], "${{") {
				if row < len(lines) {
					if at := bytes.Index(lines[row][offset:], []byte("${{")); at >= 0 {
						offset += at + 3
					}
				}
			}
		}
		if line == 0 {
			// An escaped spelling has no literal opening to point at.
			line = script.Line
		}
		addGHAFact(result, entity, ghaScriptKey, class, line)
	}
}

// ghaScriptExpression walks one expression the way actionlint's untrusted
// input check does. A value is the set of list prefixes it may still name.
type ghaScriptExpression struct {
	ghaStepExpression
	untrusted []string
	indirect  bool
	unknown   string
	safe      int
}

type ghaScriptValue struct {
	prefixes []string
	path     string
	// filtered makes the next computed index pick among the filter's results,
	// as actionlint reads it. It lives no longer than its access chain.
	filtered bool
}

func classifyGHAScriptExpression(source string) string {
	if len(source) > 21000 {
		return "unknown:too-long"
	}
	tokens, ok := ghaStepTokens(source)
	e := &ghaScriptExpression{ghaStepExpression: ghaStepExpression{tokens: tokens}}
	var value ghaScriptValue
	if ok {
		value, ok = e.value(0)
	}
	if !ok || len(e.tokens) != 0 {
		return "unknown:parse"
	}
	e.consume(value)
	switch {
	case len(e.untrusted) > 0:
		slices.Sort(e.untrusted)
		return "untrusted:" + strings.Join(slices.Compact(e.untrusted), ",")
	case e.unknown != "":
		return "unknown:" + e.unknown
	case e.indirect:
		return "indirect"
	}
	return "trusted"
}

// consume records what a value pastes once nothing more is read from it.
func (e *ghaScriptExpression) consume(value ghaScriptValue) {
	if e.safe > 0 {
		return
	}
	if value.path == "github.event.inputs" || strings.HasPrefix(value.path, "github.event.inputs.") {
		e.indirect = true
	}
	found, parent := false, false
	for _, prefix := range value.prefixes {
		if slices.Contains(ghaOutsideWritable, prefix) {
			e.untrusted, found = append(e.untrusted, prefix), true
		} else {
			parent = true
		}
	}
	// The whole object carries the listed fields under it.
	if parent && !found {
		e.unknown = "untrusted-parent"
	}
}

func (e *ghaScriptExpression) value(depth int) (ghaScriptValue, bool) {
	value, ok := e.term(depth)
	for ok {
		switch e.peek() {
		case "&&", "||", "==", "!=", "<", "<=", ">", ">=":
			e.tokens = e.tokens[1:]
			e.consume(value)
			value, ok = e.term(depth)
			e.consume(value)
			value = ghaScriptValue{}
		default:
			return value, true
		}
	}
	return value, false
}

func (e *ghaScriptExpression) term(depth int) (ghaScriptValue, bool) {
	var value ghaScriptValue
	negated := false
	for e.take("!") {
		negated = true
		depth++
	}
	if depth >= 50 || e.peek() == "" {
		return value, false
	}
	if e.take("(") {
		inner, ok := e.value(depth + 1)
		if !ok || !e.take(")") {
			return value, false
		}
		value = inner
	} else {
		token := e.peek()
		e.tokens = e.tokens[1:]
		switch {
		case token == "true", token == "false", token == "null", token == "NaN", token == "Infinity":
		case token[0] == '\'', token[0] == '+', token[0] == '-', token[0] >= '0' && token[0] <= '9', len(token) > 1 && token[0] == '.':
		case !ghaIdentifier(token):
			return value, false
		case e.take("("):
			if !e.arguments(strings.ToLower(token), depth+1) {
				return value, false
			}
		default:
			switch name := strings.ToLower(token); name {
			case "github":
				value = ghaScriptValue{prefixes: []string{name}, path: name}
			case "env", "steps", "needs", "inputs", "matrix":
				e.indirect = e.indirect || e.safe == 0
			case "vars", "secrets", "job", "jobs", "runner", "strategy":
			default:
				e.unknown = "unknown-context"
			}
		}
	}
	for {
		switch {
		case e.take("."):
			name := e.peek()
			if !ghaIdentifier(name) && name != "*" {
				return value, false
			}
			e.tokens = e.tokens[1:]
			if name == "*" {
				value = ghaScriptFilter(value)
			} else {
				value = ghaScriptProperty(value, name)
			}
		case e.take("["):
			switch {
			case e.take("*"):
				value = ghaScriptFilter(value)
			case len(e.tokens) > 1 && e.tokens[0][0] == '\'' && e.tokens[1] == "]":
				value = ghaScriptProperty(value, strings.Trim(e.tokens[0], "'"))
				e.tokens = e.tokens[1:]
			default:
				number := e.peek() != "" && e.peek()[0] >= '0' && e.peek()[0] <= '9'
				index, ok := e.value(depth + 1)
				if !ok {
					return value, false
				}
				e.consume(index)
				value = e.element(value, number)
			}
			if !e.take("]") {
				return value, false
			}
		default:
			if negated {
				e.consume(value)
				value = ghaScriptValue{}
			}
			return value, true
		}
	}
}

func (e *ghaScriptExpression) arguments(name string, depth int) bool {
	safe := name == "contains" || name == "startswith" || name == "endswith"
	switch name {
	case "contains", "endswith", "startswith", "format", "join", "tojson", "fromjson", "hashfiles", "case",
		"always", "cancelled", "failure", "success":
	default:
		e.unknown = "unknown-function"
	}
	if safe {
		e.safe++
		defer func() { e.safe-- }()
	}
	if e.take(")") {
		return true
	}
	for {
		value, ok := e.value(depth)
		if !ok {
			return false
		}
		e.consume(value)
		if e.take(")") {
			return true
		}
		if !e.take(",") {
			return false
		}
	}
}

// ghaUntrustedChildren lists the prefixes one segment under prefix.
func ghaUntrustedChildren(prefix string) []string {
	var out []string
	for _, entry := range ghaOutsideWritable {
		if rest, ok := strings.CutPrefix(entry, prefix+"."); ok {
			name, _, _ := strings.Cut(rest, ".")
			if child := prefix + "." + name; !slices.Contains(out, child) {
				out = append(out, child)
			}
		}
	}
	return out
}

func ghaScriptProperty(value ghaScriptValue, name string) ghaScriptValue {
	name = strings.ToLower(name)
	out := ghaScriptValue{filtered: value.filtered}
	if value.path != "" {
		out.path = value.path + "." + name
	}
	for _, prefix := range value.prefixes {
		if child := prefix + "." + name; slices.Contains(ghaUntrustedChildren(prefix), child) {
			out.prefixes = append(out.prefixes, child)
		}
	}
	return out
}

func ghaScriptFilter(value ghaScriptValue) ghaScriptValue {
	out := ghaScriptValue{filtered: true}
	for _, prefix := range value.prefixes {
		children := ghaUntrustedChildren(prefix)
		if slices.Contains(children, prefix+".*") {
			children = []string{prefix + ".*"}
		}
		out.prefixes = append(out.prefixes, children...)
	}
	return out
}

// element reads a computed index. A key the reader cannot know may name any
// field of an object above a listed one.
func (e *ghaScriptExpression) element(value ghaScriptValue, number bool) ghaScriptValue {
	if value.filtered {
		value.filtered = false
		return value
	}
	var out ghaScriptValue
	for _, prefix := range value.prefixes {
		children := ghaUntrustedChildren(prefix)
		switch {
		case slices.Contains(children, prefix+".*"):
			out.prefixes = append(out.prefixes, prefix+".*")
		case len(children) > 0 && !number && e.safe == 0:
			e.unknown = "computed-index"
		}
	}
	return out
}
