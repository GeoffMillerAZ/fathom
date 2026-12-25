package view

import (
	"regexp"
	"strings"
)

const (
	maxMakeExpansions = 64
	maxMakeExpanded   = 4096
)

var (
	makeVariableLine  = regexp.MustCompile(`^\s*((?:(?:override|export|private|unexport)\s+)*)([^\s:=#]+?)\s*(:::=|::=|:=|[+?!]=|=)[ \t]*(.*)$`)
	makeNotAssignment = regexp.MustCompile(`^\s*(?:(?:override|export|else)\s+)*(?:ifn?(?:eq|def)|define)\b`)
	makeVariableName  = regexp.MustCompile(`^[^\s$(){}:=#,]+$`)
)

// makeVariable is a variable the files assign. It expands only when literal.
type makeVariable struct {
	value     string
	at        int
	recursive bool
	literal   bool
}

// spoil marks a variable whose value is not known.
func (w *makeWalk) spoil(name string) {
	if strings.Contains(name, "$") {
		w.noExpand = true
		return
	}
	w.vars[name] = makeVariable{}
}

// computedAssignment reports an assignment whose name holds a reference and a
// space, which makeVariableLine does not match.
func computedAssignment(text string) bool {
	at := makeIndex(text, "=:;#")
	return at >= 0 && strings.Contains(text[:at], "$") && !makeNotAssignment.MatchString(text) &&
		!makeVariableLine.MatchString(text) &&
		(text[at] == '=' || strings.HasPrefix(strings.TrimLeft(text[at:], ":"), "="))
}

// assign records the variable a line assigns. A second assignment, a condition,
// override or another operator than =, := and ::= leaves it unknown.
func (w *makeWalk) assign(text string, conditional bool) {
	found := makeVariableLine.FindStringSubmatch(text)
	if found == nil {
		return
	}
	modifiers, name, operator, value := found[1], found[2], found[3], found[4]
	_, again := w.vars[name]
	if again || conditional || strings.Contains(modifiers, "override") || strings.Contains(name, "$") ||
		operator != "=" && operator != ":=" && operator != "::=" {
		w.spoil(name)
		return
	}
	// make keeps the space before a comment as part of the value.
	if at := makeIndex(value, "#"); at >= 0 {
		value = value[:at]
	}
	w.vars[name] = makeVariable{value: value, at: w.at, recursive: operator == "=", literal: true}
}

// expand replaces $(V) and ${V} as they read on the line at. It fails on
// anything else.
func (w *makeWalk) expand(text string, at int, budget *int) (string, bool) {
	var out strings.Builder
	for {
		start := strings.IndexByte(text, '$')
		if start < 0 {
			out.WriteString(text)
			return out.String(), out.Len() <= maxMakeExpanded
		}
		out.WriteString(text[:start])
		text = text[start+1:]
		closer := ""
		switch {
		case strings.HasPrefix(text, "("):
			closer = ")"
		case strings.HasPrefix(text, "{"):
			closer = "}"
		default:
			return "", false
		}
		name, rest, closed := strings.Cut(text[1:], closer)
		variable := w.vars[name]
		*budget--
		if !closed || !makeVariableName.MatchString(name) || name == "CURDIR" || name == "MAKEFILE_LIST" ||
			!variable.literal || variable.at >= at || *budget < 0 || strings.ContainsAny(variable.value, `\:;=#`) {
			return "", false
		}
		// A recursive value reads its references where it is used.
		when := variable.at
		if variable.recursive {
			when = at
		}
		value, ok := w.expand(variable.value, when, budget)
		if !ok || out.Len()+len(value) > maxMakeExpanded {
			return "", false
		}
		out.WriteString(value)
		text = rest
	}
}

// expandWords splits text and expands each word. A value with spaces makes
// several words, and a word that does not expand stays as written.
func (w *makeWalk) expandWords(text string, at int) []string {
	var out []string
	for _, word := range makeWords(text) {
		budget := maxMakeExpansions
		if value, ok := w.expand(word, at, &budget); ok && !w.noExpand && strings.Contains(word, "$") {
			out = append(out, strings.Fields(value)...)
			continue
		}
		out = append(out, word)
	}
	return out
}
