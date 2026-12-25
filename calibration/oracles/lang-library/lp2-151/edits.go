package main

import (
	"regexp"
	"slices"
	"strings"
)

type edit struct {
	kind   string
	layout bool // meant to change layout or comments only
	apply  func(text string, seed int) (string, bool)
}

// inner picks one line that is neither the first nor the last and passes keep.
func inner(lines []string, seed int, keep func(string) bool) (int, bool) {
	var at []int
	for i := 1; i < len(lines)-1; i++ {
		if keep(lines[i]) {
			at = append(at, i)
		}
	}
	if len(at) == 0 {
		return 0, false
	}
	return at[seed%len(at)], true
}

func lineEdit(keep func(string) bool, change func(lines []string, i int) []string) func(string, int) (string, bool) {
	return func(text string, seed int) (string, bool) {
		lines := strings.Split(text, "\n")
		i, ok := inner(lines, seed, keep)
		if !ok {
			return "", false
		}
		return strings.Join(change(lines, i), "\n"), true
	}
}

// replace changes one match of pattern, chosen by the seed.
func replace(pattern string, change func(string) string) func(string, int) (string, bool) {
	re := regexp.MustCompile(pattern)
	return func(text string, seed int) (string, bool) {
		at := re.FindAllStringSubmatchIndex(text, -1)
		if len(at) == 0 {
			return "", false
		}
		m := at[seed%len(at)]
		if len(m) > 2 {
			m = m[2:]
		}
		return text[:m[0]] + change(text[m[0]:m[1]]) + text[m[1]:], true
	}
}

func to(s string) func(string) string { return func(string) string { return s } }

func filled(s string) bool { return strings.TrimSpace(s) != "" }

var heredocOpen = regexp.MustCompile(`<<-?[ \t]*\\?['"]?([A-Za-z_]\w*)`)

func heredocLine(text string, seed int) (string, bool) {
	lines := strings.Split(text, "\n")
	var body []int
	end := ""
	for i, line := range lines {
		switch {
		case end != "" && strings.TrimLeft(line, "\t") == end:
			end = ""
		case end != "":
			body = append(body, i)
		default:
			if m := heredocOpen.FindStringSubmatch(line); m != nil {
				end = m[1]
			}
		}
	}
	if len(body) == 0 {
		return "", false
	}
	i := body[seed%len(body)]
	switch seed / 7 % 3 {
	case 0:
		lines[i] = "  " + lines[i]
	case 1:
		lines[i] += " "
	default:
		lines[i] += " # x"
	}
	return strings.Join(lines, "\n"), true
}

var edits = []edit{
	{"reindent", true, func(text string, seed int) (string, bool) {
		lines := strings.Split(text, "\n")
		indent := []string{"", "\t", "      "}[seed%3]
		for i := 1; i < len(lines)-1; i++ {
			lines[i] = indent + strings.TrimLeft(lines[i], " \t")
		}
		return strings.Join(lines, "\n"), true
	}},
	{"spaces", true, replace(`\S( )[^ \n]`, to("   "))},
	{"blank-line", true, lineEdit(func(string) bool { return true }, func(l []string, i int) []string {
		return slices.Insert(l, i, "")
	})},
	{"join", true, lineEdit(filled, func(l []string, i int) []string {
		l[i] += "; " + strings.TrimLeft(l[i+1], " \t")
		return slices.Delete(l, i+1, i+2)
	})},
	{"split", true, replace(`(; )`, to("\n"))},
	{"continuation", true, replace(`\S( )[^ \n]`, to(" \\\n "))},
	{"comment-line", true, lineEdit(func(string) bool { return true }, func(l []string, i int) []string {
		return slices.Insert(l, i, "  # note \"x\" ${y} )")
	})},
	{"comment-tail", true, lineEdit(filled, func(l []string, i int) []string {
		l[i] += " # note 'x"
		return l
	})},
	{"comment-remove", true, lineEdit(func(s string) bool { return strings.HasPrefix(strings.TrimSpace(s), "#") },
		func(l []string, i int) []string { return slices.Delete(l, i, i+1) })},
	{"word", false, replace(`[A-Za-z_]{2,}`, func(s string) string { return s + "x" })},
	{"swap", false, lineEdit(filled, func(l []string, i int) []string {
		l[i], l[i+1] = l[i+1], l[i]
		return l
	})},
	{"quote-add", false, replace(`(?:^|[ =])(\$\{?\w+\}?)`, func(s string) string { return `"` + s + `"` })},
	{"quote-drop", false, replace(`"[^"\n]*"`, func(s string) string { return s[1 : len(s)-1] })},
	{"quote-kind", false, replace(`"[^"'\n]*"`, func(s string) string { return "'" + s[1:len(s)-1] + "'" })},
	{"quote-blank", false, replace(`["'][^"'\n ]*( )[^"'\n]*["']`, to("  "))},
	{"operator", false, replace(`&&|\|\||\||>>|>|;;|==|!=| -eq | -z | -n `, func(s string) string {
		return map[string]string{"&&": "||", "||": "&&", "|": "||", ">>": ">", ">": ">>", ";;": ";&",
			"==": "!=", "!=": "==", " -eq ": " -ne ", " -z ": " -n ", " -n ": " -z "}[s]
	})},
	{"separator", false, replace(`[^;\n]( )[^ \n]`, to("; "))},
	{"line-break", false, replace(`\S( )[^ \n]`, to("\n"))},
	{"heredoc", false, heredocLine},
}
