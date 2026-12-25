package view

import (
	"io/fs"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// shellLinks links a shell script to the files it sources (edge sources) and
// the scripts it runs (edge runs). A path under the script's directory is
// linked there. A plain relative path depends on the working directory, so it
// is linked only when exactly one of the repository root and the script's
// directory holds it, and the strategy names the one assumed. A $0 path in a
// script that another script sources is computed-path: $0 is the caller's.
// A link is only a candidate where unread text may have changed its path: a
// relative or variable path after an earlier source of the same file, and a $0
// path while some source in the tree is unresolved.
func shellLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	sourced := map[string]bool{}
	unread := false
	var invoked []int
	for _, file := range files {
		if file.Result.Dialect == "bash" {
			out = shellFileLinks(file, byPath, out, &invoked)
		}
	}
	for _, l := range out {
		if l.Family == "bash" && l.Edge == "sources" {
			if l.To != nil {
				sourced[l.To.Path] = true
			} else {
				unread = true
			}
		}
	}
	for _, i := range invoked {
		if sourced[out[i].From.Path] {
			out[i].To, out[i].Status, out[i].Reason, out[i].Strategy = nil, "unknown", "computed-path", shellUnread
		} else if unread && out[i].To != nil {
			out[i].Status = "candidate"
		}
	}
	return out
}

func shellFileLinks(file FileResult, byPath map[string][]FileResult, out []Link, invoked *[]int) []Link {
	for _, ref := range file.Result.References {
		if ref.Edge != "sources" && ref.Edge != "runs" {
			continue
		}
		link := shellLink(file, ref.Edge, ref.Strategy, ref.Line)
		if link.Reason == "" {
			link.Strategy, link.To, link.Reason = shellTarget(file.Path, ref, byPath)
		}
		if link.To != nil {
			link.Status = "linked"
			if (ref.Strategy == "relative" || shellVariablePath(ref.Raw)) && sourcedBefore(file.Result, ref) {
				link.Status = "candidate"
			}
		}
		beside := path.Join(path.Dir(file.Path), ref.To)
		if link.Reason == reasonAbsent && ref.Strategy == "script-dir" && (ref.Edge == "sources" || scriptSuffix(ref.To)) &&
			!(shellVariablePath(ref.Raw) && sourcedBefore(file.Result, ref)) {
			link.missingIfAbsent(byPath, beside)
		}
		if ref.Strategy == "invoked-dir" {
			*invoked = append(*invoked, len(out))
		}
		if link.To == nil {
			link.Strategy = shellUnread
		}
		out = append(out, withPathOperand(link, ref.Range, ref.RangeWithheld))
	}
	for _, u := range file.Result.Unresolved {
		if u.Edge != "sources" && u.Edge != "runs" {
			continue
		}
		link := shellLink(file, u.Edge, shellUnread, u.Line)
		if link.Reason == "" {
			link.Reason = u.Reason
		}
		out = append(out, withPathOperand(link, u.Range, u.RangeWithheld))
	}
	return out
}

// shellUnread is the strategy of a link that names no file.
const shellUnread = "shell-path"

func shellLink(file FileResult, edge, strategy string, line int) Link {
	link := Link{Family: "bash", Edge: edge, From: LinkEnd{Path: file.Path}, Strategy: strategy, Line: line, Status: "unknown"}
	if unreadableLinkFile(file) {
		link.Reason = "unreadable"
	}
	return link
}

func shellTarget(from string, ref lang.Reference, byPath map[string][]FileResult) (string, *LinkEnd, string) {
	beside := path.Join(path.Dir(from), ref.To)
	candidates := []struct{ strategy, path string }{{"script-dir", beside}}
	switch ref.Strategy {
	case "invoked-dir":
		candidates[0].strategy = "script-dir"
	case "script-dir":
	default:
		candidates = []struct{ strategy, path string }{{"cwd-repo-root", path.Clean(ref.To)}, {"cwd-script-dir", beside}}
		if candidates[0].path == beside {
			candidates = candidates[:1]
		}
	}
	strategy, target, valid := ref.Strategy, "", false
	for _, c := range candidates {
		if !fs.ValidPath(c.path) {
			continue
		}
		valid = true
		switch matches := len(byPath[c.path]); {
		case matches == 0:
			if unreadableLinkParent(byPath, c.path) {
				return "", nil, "unreadable"
			}
		case matches > 1 || target != "":
			return "", nil, "ambiguous"
		default:
			strategy, target = c.strategy, c.path
		}
	}
	if target == "" {
		if !valid {
			return "", nil, "outside-tree"
		}
		return "", nil, reasonAbsent
	}
	return strategy, &LinkEnd{Path: target}, ""
}

// shellVariablePath says whether a written path starts with a variable that
// the script assigned, which a sourced file may assign again.
func shellVariablePath(raw string) bool {
	raw = strings.TrimPrefix(raw, `"`)
	return strings.HasPrefix(raw, "$") && !strings.HasPrefix(raw, "$(") && !strings.Contains(raw, "BASH_SOURCE") &&
		!strings.HasPrefix(raw, "$0") && !strings.HasPrefix(raw, "${0")
}

func sourcedBefore(r lang.Result, ref lang.Reference) bool {
	earlier := func(line int, at *lang.SourceRange) bool {
		if at != nil && ref.Range != nil {
			return at.StartByte < ref.Range.StartByte
		}
		return line < ref.Line
	}
	for _, o := range r.References {
		if o.Edge == "sources" && earlier(o.Line, o.Range) {
			return true
		}
	}
	for _, u := range r.Unresolved {
		if u.Edge == "sources" && earlier(u.Line, u.Range) {
			return true
		}
	}
	return false
}
