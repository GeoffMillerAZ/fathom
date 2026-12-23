package view

import (
	"bytes"
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Suppression is one rule a comment silences. Tool is one of nolint, type-ignore, noqa, eslint-disable,
// ts-ignore, ts-expect-error, checkov-skip, tfsec-ignore and trivy-ignore. Rule is empty when the marker names
// none, which silences all. RuleUnknown says why a written rule was not read. StartByte and EndByte cover the
// marker and its rules, never the reason text.
type Suppression struct {
	Tool          string `json:"tool"`
	Rule          string `json:"rule,omitempty"`
	RuleUnknown   string `json:"rule_unknown,omitempty"`
	Line          int    `json:"line"`
	StartByte     int    `json:"start_byte"`
	EndByte       int    `json:"end_byte"`
	ReasonPresent bool   `json:"reason_present"`
	// Expiry is the written YYYY-MM-DD date of a tfsec or trivy marker.
	Expiry string `json:"expiry,omitempty"`
}

// Suppressions is the markers of one file in source order. A file that was not read has a Reason and no items.
type Suppressions struct {
	Reason string        `json:"reason,omitempty"`
	Items  []Suppression `json:"suppressions"`
}

// SuppressionDialect is the dialect ReadSuppressions reads a file named name as, "" when it reads none. It is
// for a file the reader did not classify.
func SuppressionDialect(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".tf", ".tofu":
		return "terraform"
	}
	return ""
}

// suppressionWords is a byte test: a file that holds none of these holds no marker.
var suppressionWords = regexp.MustCompile(`(?i)nolint|noqa|type:\s*ignore|eslint-disable|@ts-|checkov:|bridgecrew:|tfsec:|trivy:`)

var (
	nolintMarker  = regexp.MustCompile(`^//[ \t]*nolint\b`)
	pythonMarker  = regexp.MustCompile(`#[ \t]*(type:[ \t]*ignore\b|(?i:(?:(?:flake8|ruff)[ \t]*:[ \t]*)?noqa)\b)`)
	eslintMarker  = regexp.MustCompile(`^/[/*][ \t\r\n]*eslint-disable(-next-line|-line)?(?:[ \t\r\n]|\*/|$)`)
	tsMarker      = regexp.MustCompile(`(?:^//+|^/\*+|\n[ \t]*\*?)[ \t]*(@ts-(?:ignore|expect-error))\b`)
	scanMarker    = regexp.MustCompile(`\b(checkov:skip=|bridgecrew:skip=|tfsec:ignore:|trivy:ignore:)`)
	noqaRules     = regexp.MustCompile(`^[ \t]*:[ \t]*[A-Z]+[0-9]+(?:[, \t]+[A-Z]+[0-9]+\b)*`)
	bracketRules  = regexp.MustCompile(`^[ \t]*\[[^\]\n]*\]`)
	nolintRules   = regexp.MustCompile(`^:[\w.-]+(?:[ \t]*,[ \t]*[\w.-]+)*`)
	scanRule      = regexp.MustCompile(`^(?:\*|[A-Za-z0-9_-]+)`)
	scanExpiry    = regexp.MustCompile(`^:exp:([0-9]{4}-[0-9]{2}-[0-9]{2})`)
	scanParameter = regexp.MustCompile(`^\[[^\]\n]*\]`)
	ruleShape     = regexp.MustCompile(`^@?[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*$`)
)

const (
	unreadableRule = "unreadable-rule"
	maxRuleLength  = 80
)

// ReadSuppressions reads the inline suppression markers of src, the bytes r was read from, inside comments
// only, for Go, Python, TypeScript, JavaScript and Terraform. It returns positions and rule names only.
// Provisional.
func ReadSuppressions(ctx context.Context, name string, src []byte, r lang.Result) Suppressions {
	out := Suppressions{Items: []Suppression{}}
	if r.Skipped != "" {
		out.Reason = r.Skipped
		return out
	}
	if !suppressionWords.Match(src) {
		return out
	}
	var comments [][2]int
	switch r.Dialect {
	case "go", "python", "typescript", "javascript":
		if r.Dialect == "javascript" {
			r.Dialect = "typescript"
		}
		lexical := ReadLexicalSpans(ctx, name, src, r)
		if out.Reason = lexical.Reason; out.Reason != "" {
			return out
		}
		for _, s := range lexical.Spans {
			if s.Class == LexicalComment {
				comments = append(comments, [2]int{s.Start, s.End})
			}
		}
	case "terraform":
		file, diags := hclsyntax.LexConfig(src, name, hcl.InitialPos)
		if _, parse := hclsyntax.ParseConfig(src, name, hcl.InitialPos); diags.HasErrors() || parse.HasErrors() {
			out.Reason = "syntax-error"
			return out
		}
		for _, t := range file {
			if t.Type == hclsyntax.TokenComment {
				comments = append(comments, [2]int{t.Range.Start.Byte, t.Range.End.Byte})
			}
		}
	default:
		out.Reason = "unadmitted-dialect"
		return out
	}
	line, seen := 1, 0
	for _, c := range comments {
		for _, s := range markers(r.Dialect, src[c[0]:c[1]]) {
			s.StartByte += c[0]
			s.EndByte += c[0]
			line += bytes.Count(src[seen:s.StartByte], []byte("\n"))
			seen, s.Line = s.StartByte, line
			out.Items = append(out.Items, s)
		}
	}
	return out
}

// markers reads one comment. Offsets are within it, in order.
func markers(dialect string, text []byte) []Suppression {
	switch dialect {
	case "go":
		return goMarkers(text)
	case "python":
		return pythonMarkers(text)
	case "terraform":
		return scanMarkers(text)
	}
	return scriptMarkers(text)
}

// rows is one Suppression per name of the list, or one for a marker that names none.
func rows(base Suppression, list string) []Suppression {
	var out []Suppression
	for name := range strings.SplitSeq(list, ",") {
		s := base
		switch name = strings.TrimSpace(name); {
		case name == "":
			continue
		case len(name) > maxRuleLength || !ruleShape.MatchString(name):
			s.RuleUnknown = unreadableRule
		default:
			s.Rule = name
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return []Suppression{base}
	}
	return out
}

// written reports whether rest holds any text beyond comment punctuation.
func written(rest []byte) bool {
	return len(bytes.Trim(bytes.TrimSuffix(bytes.TrimSpace(rest), []byte("*/")), " \t\r\n-:/#*")) > 0
}

func goMarkers(text []byte) []Suppression {
	m := nolintMarker.FindIndex(text)
	if m == nil {
		return nil
	}
	end := m[1]
	list := nolintRules.Find(text[end:])
	rest := text[end+len(list):]
	_, reason, found := bytes.Cut(rest, []byte("//"))
	base := Suppression{Tool: "nolint", EndByte: end + len(list), ReasonPresent: found && written(reason)}
	if len(list) == 0 && bytes.HasPrefix(rest, []byte(":")) {
		base.RuleUnknown = unreadableRule
	}
	return rows(base, strings.TrimPrefix(string(list), ":"))
}

func pythonMarkers(text []byte) []Suppression {
	var out []Suppression
	found := pythonMarker.FindAllSubmatchIndex(text, -1)
	for i, m := range found {
		tool, shape := "noqa", noqaRules
		if text[m[2]] == 't' {
			tool, shape = "type-ignore", bracketRules
		}
		list := shape.Find(text[m[1]:])
		end := m[1] + len(list)
		next := len(text)
		if i+1 < len(found) {
			next = found[i+1][0]
		}
		base := Suppression{Tool: tool, StartByte: m[0], EndByte: end, ReasonPresent: written(text[end:max(end, next)])}
		if len(list) == 0 && tool == "noqa" && bytes.HasPrefix(bytes.TrimLeft(text[end:], " \t"), []byte(":")) {
			base.RuleUnknown, base.ReasonPresent = unreadableRule, false
		}
		names := strings.Trim(string(list), " \t:[]")
		if tool == "noqa" {
			names = strings.Join(strings.FieldsFunc(names, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }), ",")
		}
		out = append(out, rows(base, names)...)
	}
	return out
}

func scriptMarkers(text []byte) []Suppression {
	if m := eslintMarker.FindSubmatchIndex(text); m != nil {
		start := bytes.Index(text, []byte("eslint-disable"))
		end := start + len("eslint-disable")
		if m[2] >= 0 {
			end = m[3]
		}
		body := bytes.TrimSuffix(text[end:], []byte("*/"))
		list, reason, found := bytes.Cut(body, []byte("--"))
		base := Suppression{Tool: "eslint-disable", StartByte: start, EndByte: end + len(bytes.TrimRight(list, " \t\r\n")),
			ReasonPresent: found && written(reason)}
		return rows(base, string(list))
	}
	m := tsMarker.FindSubmatchIndex(text)
	// TypeScript reads a block comment's directive from its last line only.
	if m == nil || bytes.HasPrefix(text, []byte("/*")) && bytes.ContainsRune(text[m[3]:], '\n') {
		return nil
	}
	return []Suppression{{Tool: string(text[m[2]+1 : m[3]]), StartByte: m[2], EndByte: m[3], ReasonPresent: written(text[m[3]:])}}
}

func scanMarkers(text []byte) []Suppression {
	var out []Suppression
	found := scanMarker.FindAllSubmatchIndex(text, -1)
	for i, m := range found {
		word := string(text[m[2]:m[3]])
		s := Suppression{Tool: "trivy-ignore", StartByte: m[0]}
		switch {
		case strings.HasPrefix(word, "tfsec"):
			s.Tool = "tfsec-ignore"
		case strings.HasSuffix(word, "skip="):
			s.Tool = "checkov-skip"
		}
		next := len(text)
		if i+1 < len(found) {
			next = found[i+1][0]
		}
		rest := text[m[1]:next]
		rule := scanRule.Find(rest)
		if len(rule) == 0 || len(rule) > maxRuleLength {
			s.RuleUnknown = unreadableRule
		} else {
			s.Rule = string(rule)
		}
		at := len(rule)
		if s.Tool != "checkov-skip" {
			at += len(scanParameter.Find(rest[at:]))
			if e := scanExpiry.FindSubmatch(rest[at:]); e != nil {
				s.Expiry = string(e[1])
				at += len(e[0])
			}
		}
		s.EndByte = m[1] + at
		tail := bytes.TrimRight(rest[at:], " \t\r\n")
		if i+1 < len(found) {
			tail = bytes.TrimRight(tail, "#/ \t")
		}
		s.ReasonPresent = written(tail)
		out = append(out, s)
	}
	return out
}
