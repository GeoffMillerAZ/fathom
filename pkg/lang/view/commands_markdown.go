package view

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// markdownCandidate reports a file that tells people or agents what to run.
func markdownCandidate(name string) bool {
	base := path.Base(name)
	return !installedPath(name) && (instructionName(name) || base == "README.md" || base == "CONTRIBUTING.md")
}

var (
	// anglePlaceholder is <name> or NAME=<x>. A space before > is a redirect.
	anglePlaceholder = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*=)?<[A-Za-z_](?:[^<>\n$]*[^<>\n$\s])?>`)
	// redirectPair is a match that is two redirects, as in <in 2>log or <in &>log.
	redirectPair = regexp.MustCompile(`[ \t]([0-9]+|&)>$`)
	// wordPlaceholder is a whole word [opt], ... or NAME=...
	wordPlaceholder = regexp.MustCompile(`(^|[ \t])((?:[A-Za-z_][A-Za-z0-9_]*=)?(?:\.\.\.|…)|\[[^\[\] \t\n][^\[\]\n]*\](?:\.\.\.|…)?)($|[ \t\n])`)
)

// readerDir is the folder a file's reader may stand in. An agent rule file
// belongs to the folder that holds .cursor or .github.
func readerDir(name string) string {
	dir := path.Dir(name)
	switch {
	case path.Ext(name) == ".mdc":
		return path.Dir(path.Dir(dir))
	case path.Base(name) == "copilot-instructions.md":
		return path.Dir(dir)
	}
	return dir
}

// maskPlaceholders replaces each placeholder with a variable and keeps the lines.
func maskPlaceholders(src string) string {
	out := anglePlaceholder.ReplaceAllStringFunc(src, func(match string) string {
		if redirectPair.MatchString(match) {
			return match
		}
		return computedPart
	})
	replacement := "${1}" + strings.ReplaceAll(computedPart, "$", "$$") + "${3}"
	// A second pass reads the neighbor of a replaced word.
	return wordPlaceholder.ReplaceAllString(wordPlaceholder.ReplaceAllString(out, replacement), replacement)
}

// markdownCommandCalls reads the calls in the shell fences and the whole-command
// code spans of one instruction file. A reader may stand at the root or in the
// file's folder.
func (r *callReader) markdownCommandCalls(name string, src []byte) {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	lineAt := func(offset int) int {
		line, found := slices.BinarySearch(starts, offset)
		if found {
			line++
		}
		return line
	}
	base := frontMatterEnd(src)
	body := src[base:]
	doc := goldmark.New().Parser().Parse(text.NewReader(body))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.FencedCodeBlock:
			var content []string
			var lines []int
			for i := range v.Lines().Len() {
				segment := v.Lines().At(i)
				content = append(content, strings.TrimRight(string(segment.Value(body)), "\r\n"))
				lines = append(lines, lineAt(base+segment.Start))
			}
			r.fence(name, strings.ToLower(string(v.Language(body))), content, lines)
		case *ast.CodeSpan:
			var span strings.Builder
			for c := v.FirstChild(); c != nil; c = c.NextSibling() {
				if leaf, ok := c.(*ast.Text); ok {
					span.Write(leaf.Segment.Value(body))
				}
			}
			r.span(name, span.String(), lineAt(base+inlineOffset(n)))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
}

func (r *callReader) fence(name, language string, content []string, lines []int) {
	switch language {
	case "sh", "bash", "shell", "zsh":
	case "console", "shell-session":
		content, lines = promptLines(content, lines)
	case "":
		if slices.ContainsFunc(content, func(line string) bool {
			words := strings.Fields(line)
			return len(words) > 0 && toolWord(words[0]) || strings.HasPrefix(strings.TrimSpace(line), "$ ")
		}) {
			r.gap(name, lines[0], "untagged-fence")
		}
		return
	default:
		return
	}
	if len(content) == 0 {
		return
	}
	script := maskPlaceholders(strings.Join(content, "\n"))
	r.scriptFromEither(scriptSite{file: name, source: CallInFence, text: script,
		line: func(at int) int { return lines[strings.Count(script[:at], "\n")] }}, readerDir(name))
}

// promptLines keeps the commands of a console block: each "$ " line and the
// lines a trailing backslash joins to it.
func promptLines(content []string, lines []int) ([]string, []int) {
	var out []string
	var at []int
	joined := false
	for i, line := range content {
		command, prompt := strings.CutPrefix(strings.TrimLeft(line, " \t"), "$ ")
		switch {
		case prompt:
		case joined:
			command = strings.TrimPrefix(line, "> ")
		default:
			continue
		}
		out, at = append(out, command), append(at, lines[i])
		joined = strings.HasSuffix(command, `\`)
	}
	return out, at
}

// span reads a code span that is one whole command of a tool with a name.
func (r *callReader) span(name, span string, line int) {
	span = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(span))
	words := strings.Fields(span)
	if len(words) < 2 || !toolWord(words[0]) {
		return
	}
	command := maskPlaceholders(span)
	nodes, invalid, reason := shellTree(r.ctx, command)
	if reason != "" {
		r.gap(name, line, reason)
		return
	}
	commands := 0
	for _, n := range nodes {
		if n.kind == "command" {
			commands++
		}
	}
	// The program's one child is the command, with nothing around it.
	if invalid || commands != 1 || len(nodes[0].children) != 1 || nodes[nodes[0].children[0]].kind != "command" {
		return
	}
	start := len(r.report.Calls)
	r.scriptFromEither(scriptSite{file: name, source: CallInSpan, text: command, line: func(int) int { return line }}, readerDir(name))
	named := slices.DeleteFunc(r.report.Calls[start:], func(c CommandCall) bool { return c.Name == "" && c.Reason != "computed-word" })
	r.report.Calls = r.report.Calls[:start+len(named)]
}
