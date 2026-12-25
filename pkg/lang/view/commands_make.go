package view

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

const maxMakeReads = 256

var (
	makeSpecial    = regexp.MustCompile(`^\.[A-Z_]+$`)
	makeSuffixPair = regexp.MustCompile(`^(\.[^./]+)(\.[^./]+)$`)
	makeAssignment = regexp.MustCompile(`^\s*(?:(?:override|export|private|unexport)\s+)*[^\s:=#]+\s*(?:::?:?=|[+?!]?=)`)
)

// makeSuffixes is GNU make's default suffix list.
var makeSuffixes = strings.Fields(".out .a .ln .o .c .cc .C .cpp .p .f .F .m .r .y .l .ym .yl .s .S .mod .sym .def .h " +
	".info .dvi .tex .texinfo .texi .txinfo .w .ch .web .sh .elc .el")

type makeRule struct {
	name, unknown, file string
	line                int
}

// makeTargets is one rule line, expanded after every file is read.
type makeTargets struct {
	file          string
	line, at      int
	conditional   bool
	targets, rest string
}

type makeWalk struct {
	source *commandSource
	entry  *CommandFile
	dir    string
	reads  int
	stack  []string
	rules  []makeRule
	lines  []makeTargets
	// at counts the logical lines read, in the order make reads them.
	at   int
	vars map[string]makeVariable
	// noExpand is set when a line may assign a variable that was not seen.
	noExpand bool
	phony    map[string]bool
	phonyGap bool
	// condPhony holds the names a .PHONY inside a condition lists.
	condPhony map[string]bool
	suffixes  map[string]bool
	suffixGap bool
}

func (w *makeWalk) gap(file string, line int, reason string) {
	w.entry.Gaps = append(w.entry.Gaps, CommandGap{File: file, Line: line, Reason: reason})
}

// readMakeCommands reads the rule targets of a Makefile and of the files it
// includes. It expands literal variables and evaluates no function or
// condition, and names a gap where one could add or remove a target.
func readMakeCommands(source *commandSource, entry *CommandFile, src []byte) []Command {
	walk := &makeWalk{source: source, entry: entry, dir: path.Dir(entry.Path), phony: map[string]bool{}, vars: map[string]makeVariable{}, condPhony: map[string]bool{}, suffixes: map[string]bool{}}
	for _, suffix := range makeSuffixes {
		walk.suffixes[suffix] = true
	}
	walk.file(entry.Path, src)
	walk.resolve()
	var out []Command
	seen := map[string]bool{}
	for _, rule := range walk.rules {
		command := Command{
			Tool: ToolMake, Name: rule.name, NameUnknown: rule.unknown, Entry: entry.Path,
			File: rule.file, Line: rule.line, Dir: walk.dir, Callable: true,
		}
		if rule.name != "" {
			if seen[rule.name] {
				continue
			}
			seen[rule.name] = true
		}
		pair := makeSuffixPair.FindStringSubmatch(rule.name)
		switch {
		case strings.Contains(rule.name, "%") || pair != nil && walk.suffixes[pair[1]] && walk.suffixes[pair[2]]:
			command.Kind, command.Callable = MakePattern, false
		case walk.phony[rule.name]:
			command.Kind = MakePhony
		case walk.condPhony[rule.name]:
			command.KindUnknown = "condition"
		case rule.unknown != "" || walk.phonyGap || pair != nil && walk.suffixGap:
			command.KindUnknown = "variable"
		default:
			command.Kind = MakeFile
		}
		out = append(out, command)
	}
	return out
}

// makeIndex is the first byte of set outside a variable reference, or -1.
func makeIndex(line, set string) int {
	depth := 0
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\':
			i++
		case c == '$' && i+1 < len(line) && (line[i+1] == '(' || line[i+1] == '{'):
			depth++
			i++
		case depth > 0 && (c == '(' || c == '{'):
			depth++
		case depth > 0 && (c == ')' || c == '}'):
			depth--
		case depth == 0 && strings.IndexByte(set, c) >= 0:
			return i
		}
	}
	return -1
}

// makeWords splits on space outside variable references.
func makeWords(text string) []string {
	var out []string
	for {
		text = strings.TrimLeft(text, " \t")
		if text == "" {
			return out
		}
		end := makeIndex(text, " \t")
		if end < 0 {
			return append(out, text)
		}
		out = append(out, text[:end])
		text = text[end:]
	}
}

func makeContinues(line string) bool {
	return (len(line)-len(strings.TrimRight(line, `\`)))%2 == 1
}

func (w *makeWalk) file(name string, src []byte) {
	w.stack = append(w.stack, name)
	defer func() { w.stack = w.stack[:len(w.stack)-1] }()
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	inRule, defines, conditions := false, 0, 0
	for i := 0; i < len(lines); i++ {
		text, number := lines[i], i+1
		recipe := inRule && strings.HasPrefix(text, "\t")
		for makeContinues(text) && i+1 < len(lines) {
			i++
			text = text[:len(text)-1] + " " + strings.TrimLeft(lines[i], " \t")
		}
		words := strings.Fields(text)
		w.at++
		// eval can assign any variable, also from a define or a value.
		if !recipe && (strings.Contains(text, "$(eval") || strings.Contains(text, "${eval")) {
			w.noExpand = true
		}
		if defines > 0 {
			if len(words) > 0 && words[0] == "endef" {
				defines--
			} else if len(words) > 0 && words[0] == "define" {
				defines++
			}
			continue
		}
		if recipe {
			continue
		}
		if at := makeIndex(text, "#"); at >= 0 {
			text = text[:at]
			words = strings.Fields(text)
		}
		if len(words) == 0 {
			continue
		}
		if computedAssignment(text) {
			// It can assign any variable, and it declares no rule.
			inRule = false
			w.gap(name, number, "generated-rules")
			continue
		}
		w.assign(text, conditions > 0)
		first := words[0]
		for len(words) > 1 && (first == "override" || first == "export" || first == "private") {
			words = words[1:]
			first = words[0]
		}
		switch first {
		case "define", "undefine":
			if len(words) > 1 {
				w.spoil(words[1])
			}
			if first == "undefine" {
				inRule = false
				continue
			}
			defines, inRule = 1, false
			continue
		case "ifeq", "ifneq", "ifdef", "ifndef":
			conditions++
			continue
		case "endif":
			conditions = max(0, conditions-1)
			continue
		case "else":
			continue
		case "include", "-include", "sinclude":
			inRule = false
			if conditions > 0 {
				w.gap(name, number, "conditional-include")
			}
			w.include(name, number, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), first)))
			continue
		case "export", "unexport", "override", "private", "vpath", "load", "-load":
			inRule = false
			continue
		}
		if makeAssignment.MatchString(text) {
			inRule = false
			if strings.HasPrefix(strings.TrimSpace(text), ".RECIPEPREFIX") {
				w.gap(name, number, "recipe-prefix")
			}
			if strings.Contains(text, "$(eval") {
				w.gap(name, number, "generated-rules")
			}
			continue
		}
		colon := makeIndex(text, ":;=")
		if colon < 0 || text[colon] != ':' {
			// A line that is only an expansion can write rules.
			if strings.HasPrefix(strings.TrimSpace(text), "$") &&
				!strings.HasPrefix(strings.TrimSpace(text), "$(info") && !strings.HasPrefix(strings.TrimSpace(text), "$(warning") &&
				!strings.HasPrefix(strings.TrimSpace(text), "$(error") {
				w.gap(name, number, "generated-rules")
			}
			continue
		}
		targets, rest := strings.TrimSuffix(strings.TrimSpace(text[:colon]), "&"), strings.TrimPrefix(text[colon+1:], ":")
		if at := makeIndex(rest, ";"); at >= 0 {
			rest = rest[:at]
		}
		inRule = true
		if makeAssignment.MatchString(rest) {
			continue // a target-specific variable declares no rule
		}
		w.lines = append(w.lines, makeTargets{file: name, line: number, at: w.at, conditional: conditions > 0, targets: targets, rest: rest})
	}
}

// resolve reads the targets of each rule line.
func (w *makeWalk) resolve() {
	for _, gap := range w.entry.Gaps {
		// An unread file or a generated line can assign a variable again.
		if strings.Contains(gap.Reason, "include") || gap.Reason == "generated-rules" || gap.Reason == "recipe-prefix" {
			w.noExpand = true
		}
	}
	for _, rule := range w.lines {
		w.targets(rule)
	}
}

func (w *makeWalk) targets(line makeTargets) {
	name, number, rest := line.file, line.line, line.rest
	for _, target := range w.expandWords(line.targets, line.at) {
		switch {
		case target == ".PHONY":
			if line.conditional {
				w.gap(name, number, "conditional-rule")
			}
			for _, phony := range w.expandWords(rest, line.at) {
				if strings.ContainsAny(phony, "$*?") {
					// Each expanded name is a target.
					w.phonyGap = true
					// A glob names only files that exist.
					if strings.Contains(phony, "$") {
						w.entry.openPhony = true
					} else {
						w.entry.phonyGlobs = append(w.entry.phonyGlobs, phony)
					}
					w.gap(name, number, "variable-phony")
					continue
				}
				phony = strings.TrimPrefix(phony, "./")
				if line.conditional {
					w.condPhony[phony] = true
				} else {
					w.phony[phony] = true
				}
				w.rules = append(w.rules, makeRule{name: phony, file: name, line: number})
			}
			continue
		case target == ".SUFFIXES":
			// An empty list clears the known suffixes.
			words := makeWords(rest)
			if len(words) == 0 {
				clear(w.suffixes)
			}
			for _, suffix := range words {
				w.suffixGap = w.suffixGap || strings.Contains(suffix, "$")
				w.suffixes[suffix] = true
			}
			continue
		case makeSpecial.MatchString(target):
			continue
		}
		if line.conditional {
			w.gap(name, number, "conditional-rule")
		}
		rule := makeRule{name: strings.TrimPrefix(target, "./"), file: name, line: number}
		switch {
		case target == "%":
			// It makes a target of any name another rule asks for.
			w.gap(name, number, "match-anything-rule")
		case strings.Contains(target, "$"):
			rule.name, rule.unknown = "", "variable"
			w.gap(name, number, "variable-name")
		case strings.ContainsAny(target, `*?[\`):
			rule.name, rule.unknown = "", "wildcard"
			w.gap(name, number, "wildcard-name")
		}
		w.rules = append(w.rules, rule)
	}
}

// include follows the files of one include line. make reads them from the
// directory it was started in.
func (w *makeWalk) include(from string, line int, written string) {
	for _, word := range makeWords(written) {
		if strings.Contains(word, "$") {
			w.gap(from, line, "include-variable")
			continue
		}
		target := path.Join(w.dir, word)
		if path.IsAbs(word) || target == ".." || strings.HasPrefix(target, "../") {
			w.gap(from, line, "include-outside-root")
			continue
		}
		targets := []string{target}
		if strings.ContainsAny(word, "*?[") {
			targets = targets[:0]
			for listed := range w.source.listed {
				if ok, err := path.Match(target, listed); ok && err == nil && fs.ValidPath(listed) {
					targets = append(targets, listed)
				}
			}
			slices.Sort(targets)
			if len(targets) == 0 {
				w.gap(from, line, "include-not-in-tree")
			}
		}
		for _, target := range targets {
			if slices.Contains(w.stack, target) || w.reads >= maxMakeReads {
				w.gap(from, line, "include-limit")
				continue
			}
			w.reads++
			src, reason := w.source.read(target)
			if reason != "" {
				w.gap(from, line, "include-"+reason)
				continue
			}
			w.file(target, src)
		}
	}
}
