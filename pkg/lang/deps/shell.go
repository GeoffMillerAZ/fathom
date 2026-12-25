package deps

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// shellSourceWord matches text that may source a file: the command, plain,
// quoted or escaped, where a command can start, and a name given to it.
var shellSourceWord = regexp.MustCompile(`(?:(?:^|[;&|({!'"]|\b(?:then|do|else|if|elif|while|until)[ \t])[ \t]*` +
	`(?:(?:builtin|command|time)(?:[ \t]+-[A-Za-z-]+)*[ \t]+)?` +
	`["']?(?:\\?s\\?o\\?u\\?r\\?c\\?e|\\?\.)["']?[ \t]+[^ \t;&|()<>]` +
	`|=["']?source\b|\balias[ \t].*=["']?\.(?:["' \t]|$))`)

// readShellDependencies reads what a shell script sources. A script it runs is
// not an import. Only a path under the script's own directory reads complete.
func readShellDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	gap := func(code UnknownCode, raw string, line int) {
		out.addUnknown(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: []DecidableBy{DecideObservation}})
	}
	if report, undecided := extractor.BashSyntax(src); undecided != "" || report.Count > 0 {
		line := 1
		if len(report.Positions) > 0 {
			line = report.Positions[0].Line
		}
		gap(UnknownParseError, "", line)
	}
	uses := extractor.ShellFileUses(src)
	// A form the uses do not list, such as command text or an alias, is a gap.
	listed := map[int]int{}
	for _, u := range uses {
		if u.Edge == "sources" {
			listed[u.Line]++
		}
	}
	for i, line := range strings.Split(string(src), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && len(shellSourceWord.FindAllString(line, -1)) > listed[i+1] {
			gap(UnknownComputedPath, "", i+1)
		}
	}
	sourced := false
	for _, u := range uses {
		if ctx.Err() != nil {
			return
		}
		if u.Edge != "sources" {
			continue
		}
		// A file sourced earlier may assign the variable this path starts with.
		reassigned := sourced && shellVariablePath(u.Raw)
		sourced = true
		switch {
		case u.Reason == "parse-error":
			gap(UnknownParseError, "", u.Line)
		case u.Reason == "outside-tree":
			gap(UnknownOutsideTree, u.Raw, u.Line)
		case u.Reason != "":
			gap(UnknownComputedPath, u.Raw, u.Line)
		case resolver != nil:
			out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: u.Raw, Kind: KindImport, Line: u.Line})
		case reassigned:
			gap(UnknownComputedPath, u.Raw, u.Line)
		default:
			shellSource(repo, u, out, gap)
		}
	}
}

func shellSource(repo repositoryFS, u extractor.ShellFileUse, out *result, gap func(UnknownCode, string, int)) {
	edge := func(target string) {
		out.addEdge(Edge{Kind: KindImport, Raw: u.Raw, To: target, Resolution: ResolvedFile, Line: u.Line, Provenance: ProvenanceBuiltin})
	}
	holds := func(target string) bool { return validTreePath(target) && repo.godot.file(repo, target) }
	beside := path.Join(path.Dir(out.Path), u.Path)
	switch u.Strategy {
	case "script-dir":
		switch {
		case beside == ".." || strings.HasPrefix(beside, "../"):
			gap(UnknownOutsideTree, u.Raw, u.Line)
		case !holds(beside):
			gap(UnknownMissingConfig, u.Raw, u.Line)
		default:
			edge(beside)
		}
		return
	case "invoked-dir":
		// $0 is the caller's when the file is sourced.
		if holds(beside) {
			edge(beside)
		}
	default:
		// The path depends on the working directory.
		root := path.Clean(u.Path)
		switch atRoot, atScript := holds(root), holds(beside); {
		case atRoot && (!atScript || root == beside):
			edge(root)
		case atScript && !atRoot:
			edge(beside)
		}
	}
	gap(UnknownComputedPath, u.Raw, u.Line)
}

// shellVariablePath says whether a written path starts with a variable.
func shellVariablePath(raw string) bool {
	raw = strings.TrimPrefix(raw, `"`)
	return strings.HasPrefix(raw, "$") && !strings.HasPrefix(raw, "$(") && !strings.Contains(raw, "BASH_SOURCE") &&
		!strings.HasPrefix(raw, "$0") && !strings.HasPrefix(raw, "${0")
}

func init() {
	// TestShellDepsAgreeWithBash and the LP2-150 reading qualified the shell reader.
	admissions["bash"] = measured
}
