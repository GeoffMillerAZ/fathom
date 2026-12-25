package view

import (
	"cmp"
	"context"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The status of one called name.
const (
	ShellCallDefined    = "defined"
	ShellCallNotSourced = "not-sourced"
	ShellCallOutside    = "outside"
	ShellCallUnknown    = "unknown"
)

// ShellCall is one name a shell file calls. TargetFile and TargetLine place
// the function for defined and not-sourced. Reason says why it is unknown.
type ShellCall struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	TargetFile string `json:"target_file,omitempty"`
	TargetLine int    `json:"target_line,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// ShellCallsReport lists the calls of a tree's shell files. Gaps names the
// shell files that were not read whole.
type ShellCallsReport struct {
	Calls   []ShellCall  `json:"calls"`
	Gaps    []CommandGap `json:"gaps"`
	Skipped []TreeSkip   `json:"skipped"`
}

// shellCommandName is a word that can name a function or a program. A word
// with an expansion, a path, a pattern or a space does not match.
var shellCommandName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:+@,-]*$`)

var shellUnquote = strings.NewReplacer(`"`, "", `'`, "", `\`, "")

// shellBuiltins is what bash lists for `compgen -b -k`, less the punctuation
// that shellCommandName already refuses.
var shellBuiltins = func() map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields(`alias bg bind break builtin caller cd command compgen complete compopt
		continue declare dirs disown echo enable eval exec exit export false fc fg getopts hash help history jobs
		kill let local logout mapfile popd printf pushd pwd read readarray readonly return set shift shopt source
		suspend test times trap true type typeset ulimit umask unalias unset wait
		if then else elif fi case esac for select while until do done in function time coproc`) {
		out[name] = true
	}
	return out
}()

type shellCalled struct {
	name string
	line int
}

// shellFile is what one shell file declares and calls.
type shellFile struct {
	result lang.Result
	traps  []shellCalled
	shell  bool
}

// ReadShellCalls says for each name a shell file calls whether the file or a
// file it sources declares it. It reads .sh and .bash files and sh or bash
// scripts in the script folders. It runs nothing.
func ReadShellCalls(ctx context.Context, fsys fs.FS, opts TreeOptions) ShellCallsReport {
	if ctx == nil {
		ctx = context.Background()
	}
	skipFile := func(name string) string {
		if shellCandidate(name) {
			return ""
		}
		return notCommandFile
	}
	scanned := scanTree(ctx, fsys, opts, skipFile, func() (treeReader[shellFile], func(), error) {
		read, closeReader, err := openLanguageReader(opts.Read)
		if err != nil {
			return nil, nil, err
		}
		return func(ctx context.Context, file lang.File) (*shellFile, string) {
			name := file.Path
			if path.Ext(name) == "" {
				if s := interpreterName(shebang(file.Src)); s != "sh" && s != "bash" {
					return &shellFile{}, ""
				}
				file.Path += ".sh"
			}
			result, reason := read(ctx, file)
			if result == nil || reason != "" && !result.Incomplete {
				return nil, cmp.Or(reason, "unreadable")
			}
			return &shellFile{result: *result, traps: trapCalls(ctx, string(file.Src)), shell: true}, ""
		}, closeReader, nil
	})
	report := ShellCallsReport{Calls: []ShellCall{}, Gaps: []CommandGap{}, Skipped: []TreeSkip{}}
	for _, skip := range scanned.skipped {
		if skip.Reason != notCommandFile {
			report.Skipped = append(report.Skipped, skip)
			report.Gaps = append(report.Gaps, CommandGap{File: skip.Path, Reason: skip.Reason})
		}
	}
	shellCallNames(scanned.files, &report)
	slices.SortFunc(report.Gaps, func(a, b CommandGap) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Reason, b.Reason))
	})
	report.Gaps = slices.Compact(report.Gaps)
	return report
}

func shellCallNames(entries []treeFile[shellFile], report *ShellCallsReport) {
	var files []FileResult
	byPath := make(map[string][]FileResult, len(entries))
	read := map[string]*shellFile{}
	for _, entry := range entries {
		file := FileResult{Path: entry.path}
		if entry.result != nil && entry.result.shell {
			file.Result = entry.result.result
			read[entry.path] = entry.result
		} else if entry.reason != notCommandFile {
			file.Err = entry.reason
		}
		files = append(files, file)
		byPath[entry.path] = append(byPath[entry.path], file)
	}

	names := make([]string, 0, len(read))
	for name := range read {
		names = append(names, name)
	}
	slices.Sort(names)

	// declared holds the last line of each function a file declares.
	declared := map[string]map[string]int{}
	elsewhere := map[string]ShellCall{}
	calls := map[string][]shellCalled{}
	blind := map[string][]string{}
	sources := map[string][]string{}
	for _, name := range names {
		file := read[name]
		declared[name] = map[string]int{}
		for _, symbol := range file.result.Symbols {
			if symbol.Kind != "BashFunction" {
				continue
			}
			declared[name][symbol.Name] = max(declared[name][symbol.Name], symbol.Line)
		}
		for function, line := range declared[name] {
			if _, ok := elsewhere[function]; !ok {
				elsewhere[function] = ShellCall{TargetFile: name, TargetLine: line}
			}
		}
		called := slices.Clone(file.traps)
		for _, ref := range file.result.References {
			if ref.Edge != "call" {
				continue
			}
			for _, line := range ref.Lines {
				called = append(called, shellCalled{shellUnquote.Replace(ref.To), line})
			}
		}
		if slices.ContainsFunc(called, func(c shellCalled) bool { return c.name == "eval" }) {
			blind[name] = append(blind[name], "eval")
		}
		calls[name] = called
		// A source in a trap action is not followed.
		if slices.ContainsFunc(file.traps, func(c shellCalled) bool { return c.name == "." || c.name == "source" }) {
			blind[name] = append(blind[name], "trap-source")
		}
		if file.result.Incomplete {
			blind[name] = append(blind[name], "parse-error")
			report.Gaps = append(report.Gaps, CommandGap{File: name, Reason: "parse-error"})
		}
	}
	for _, link := range shellLinks(files, byPath, nil) {
		from := link.From.Path
		switch {
		case link.Edge != "sources":
		case link.To == nil:
			blind[from] = append(blind[from], link.Reason)
		case read[link.To.Path] == nil:
			blind[from] = append(blind[from], "unread-source")
		default:
			sources[from] = append(sources[from], link.To.Path)
		}
	}

	for _, name := range names {
		chain := []string{name}
		seen := map[string]bool{name: true}
		var reasons []string
		for at := 0; at < len(chain); at++ {
			reasons = append(reasons, blind[chain[at]]...)
			for _, next := range sources[chain[at]] {
				if !seen[next] {
					seen[next] = true
					chain = append(chain, next)
				}
			}
		}
		// The file's own declaration comes first, then the first by path.
		slices.Sort(chain[1:])
		slices.Sort(reasons)
		reason := ""
		for _, first := range []string{"parse-error", "eval"} {
			if reason == "" && slices.Contains(reasons, first) {
				reason = first
			}
		}
		if reason == "" && len(reasons) != 0 {
			reason = reasons[0]
		}
		called := calls[name]
		slices.SortFunc(called, func(a, b shellCalled) int {
			return cmp.Or(cmp.Compare(a.line, b.line), cmp.Compare(a.name, b.name))
		})
		for _, c := range slices.Compact(called) {
			if !shellCommandName.MatchString(c.name) || shellBuiltins[c.name] {
				continue
			}
			call := ShellCall{File: name, Line: c.line, Name: c.name}
			at := slices.IndexFunc(chain, func(file string) bool { return declared[file][c.name] != 0 })
			other, found := elsewhere[c.name]
			switch {
			case at >= 0:
				call.Status, call.TargetFile, call.TargetLine = ShellCallDefined, chain[at], declared[chain[at]][c.name]
			case reason != "":
				call.Status, call.Reason = ShellCallUnknown, reason
			case found:
				call.Status, call.TargetFile, call.TargetLine = ShellCallNotSourced, other.TargetFile, other.TargetLine
			case len(report.Gaps) != 0:
				call.Status, call.Reason = ShellCallUnknown, "unread-shell-file"
			default:
				call.Status = ShellCallOutside
			}
			report.Calls = append(report.Calls, call)
		}
	}
}

// trapCalls lists the commands in the action of each trap, which the reader's
// call facts do not hold. A computed action gives none. An action that does not
// parse may source a file, so it counts as ".".
func trapCalls(ctx context.Context, src string) []shellCalled {
	if !strings.Contains(src, "trap") {
		return nil
	}
	nodes, _, reason := shellTree(ctx, src)
	if reason != "" {
		return nil
	}
	var out []shellCalled
	for _, node := range nodes {
		if node.kind != "command" {
			continue
		}
		var words []shellNode
		trap := false
		for _, c := range node.children {
			switch child := nodes[c]; {
			case child.kind == "command_name":
				trap = src[child.start:child.end] == "trap"
			case trap && !strings.HasSuffix(child.kind, "_redirect"):
				words = append(words, child)
			}
		}
		if len(words) > 0 && src[words[0].start:words[0].end] == "--" {
			words = words[1:]
		}
		// One word alone resets a signal, and an option only prints.
		if len(words) < 2 || strings.HasPrefix(src[words[0].start:words[0].end], "-") {
			continue
		}
		action := src[words[0].start:words[0].end]
		if len(action) > 1 && (action[0] == '\'' || action[0] == '"') {
			action = action[1 : len(action)-1]
		}
		inner, invalid, reason := shellTree(ctx, action)
		line := 1 + strings.Count(src[:words[0].start], "\n")
		if reason != "" || invalid {
			out = append(out, shellCalled{".", line})
			continue
		}
		word := func(n shellNode) string { return shellUnquote.Replace(action[n.start:n.end]) }
		for _, n := range inner {
			if n.kind != "command" {
				continue
			}
			wrapped := false
			for _, c := range n.children {
				child := inner[c]
				if child.kind == "command_name" {
					out = append(out, shellCalled{word(child), line + strings.Count(action[:child.start], "\n")})
					wrapped = word(child) == "builtin" || word(child) == "command"
				} else if wrapped {
					// builtin . and command source load a file too.
					if w := word(child); w == "." || w == "source" {
						out = append(out, shellCalled{w, line})
					}
					wrapped = false
				}
			}
		}
	}
	return out
}
