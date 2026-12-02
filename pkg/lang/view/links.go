package view

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// FileResult is the outcome of reading a repository-relative path. Err is
// empty when the reader returned Result, including a skipped or partial read.
type FileResult struct {
	Path   string
	Err    string
	Result lang.Result
}

// LinkEnd names an endpoint. Key is empty for a file-level endpoint.
type LinkEnd struct {
	Path string `json:"path"`
	Key  string `json:"key"`
}

// Link is a cross-file candidate supported by the supplied source results.
// An unknown has a nil To and carries a reason. A linked candidate names
// the strategy that found its source evidence.
type Link struct {
	Family   string      `json:"family"`
	Edge     string      `json:"edge"`
	From     LinkEnd     `json:"from"`
	To       *LinkEnd    `json:"to"`
	Strategy string      `json:"strategy"`
	Line     int         `json:"line"`
	Status   string      `json:"status"`
	Reason   string      `json:"reason,omitempty"`
	Checks   []LinkCheck `json:"checks,omitempty"`
}

// LinkCheck records a comparison of named declarations on a linked candidate.
// Its outcome is a source fact. The consumer owns the policy decision.
type LinkCheck struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
}

type linkJoiner struct {
	family   string
	join     func(FileResult, map[string][]FileResult, []Link) []Link
	joinTree func([]FileResult, map[string][]FileResult, []Link) []Link
}

func (j linkJoiner) appendLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	if j.joinTree != nil {
		return j.joinTree(files, byPath, out)
	}
	for _, file := range files {
		if file.Result.Dialect == j.family {
			out = j.join(file, byPath, out)
		}
	}
	return out
}

var linkJoiners = [...]linkJoiner{
	{family: "docker-compose", join: composeLinks},
	{family: "github-actions", join: githubActionsLinks},
	{family: "kubernetes", join: kubernetesLinks},
	{family: "kustomize", join: kustomizeLinks},
}

// LinkFamilies lists the implemented family joiners.
func LinkFamilies() []string {
	families := make([]string, 0, len(linkJoiners))
	for _, joiner := range linkJoiners {
		families = append(families, joiner.family)
	}
	slices.Sort(families)
	return families
}

// Links joins the results from one tree without reading files. It does not
// mutate the input. Output order is independent of the order of files.
func Links(files []FileResult) []Link {
	byPath := make(map[string][]FileResult, len(files))
	for _, file := range files {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	out := []Link{}
	for _, joiner := range linkJoiners {
		out = joiner.appendLinks(files, byPath, out)
	}
	for i := range out {
		slices.SortFunc(out[i].Checks, compareLinkChecks)
	}
	slices.SortFunc(out, compareLinks)
	return out
}

func compareLinks(a, b Link) int {
	var at, bt LinkEnd
	if a.To != nil {
		at = *a.To
	}
	if b.To != nil {
		bt = *b.To
	}
	return cmp.Or(
		cmp.Compare(a.From.Path, b.From.Path), cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.From.Key, b.From.Key), cmp.Compare(a.Family, b.Family),
		cmp.Compare(a.Edge, b.Edge), cmp.Compare(a.Strategy, b.Strategy),
		cmp.Compare(a.Status, b.Status), cmp.Compare(a.Reason, b.Reason),
		cmp.Compare(at.Path, bt.Path), cmp.Compare(at.Key, bt.Key),
		slices.CompareFunc(a.Checks, b.Checks, compareLinkChecks),
	)
}

func compareLinkChecks(a, b LinkCheck) int {
	return cmp.Or(cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Outcome, b.Outcome))
}

func composeIncludeLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	document, _ := composeIncludeTarget([]FileResult{file})
	for _, ref := range file.Result.References {
		if ref.Edge != "includes" || ref.Strategy != "repo-path" {
			continue
		}
		source := ref.Raw
		if source == "" {
			source = ref.To
		}
		out = append(out, composeIncludeLink(file, document, byPath, ref.From, source, ref.To, ref.Line))
	}
	for _, unresolved := range file.Result.Unresolved {
		if unresolved.Edge == "includes" && unresolved.Reason == "no-target" {
			out = append(out, composeIncludeLink(file, document, byPath, unresolved.From, unresolved.Raw, "", unresolved.Line))
		}
	}
	return out
}

func composeIncludeLink(file FileResult, document *LinkEnd, byPath map[string][]FileResult, from, source, target string, line int) Link {
	link := Link{
		Family: "docker-compose", Edge: "includes", From: LinkEnd{Path: file.Path, Key: from},
		Strategy: "repo-path", Line: line, Status: "unknown",
	}
	if link.From.Key == "" && document != nil {
		link.From.Key = document.Key
	}
	switch {
	case unreadableLinkFile(file):
		link.Reason = "unreadable"
	case strings.Contains(source, "$"):
		link.Reason = "needs-render"
	case rootedComposeInclude(source):
		link.Reason = "target-not-in-tree"
	case strings.Contains(source, "://") || strings.HasPrefix(source, "git@"):
		link.Reason = "remote"
	case !fs.ValidPath(target):
		link.Reason = "target-not-in-tree"
	default:
		link.To, link.Reason = composeIncludeTarget(byPath[target])
		if link.Reason == "target-not-in-tree" && unreadableLinkParent(byPath, target) {
			link.Reason = "unreadable"
		}
		if link.To != nil {
			link.Status = "linked"
		}
	}
	return link
}

func rootedComposeInclude(source string) bool {
	if strings.HasPrefix(source, "/") || strings.HasPrefix(source, "\\") {
		return true
	}
	if len(source) < 3 || source[1] != ':' || (source[2] != '/' && source[2] != '\\') {
		return false
	}
	drive := source[0] | 0x20
	return drive >= 'a' && drive <= 'z'
}

func unreadableLinkFile(file FileResult) bool {
	return file.Err != "" || file.Result.Incomplete || file.Result.Skipped != ""
}

// An inventory can identify an unreadable directory without seeing any of its files.
func unreadableLinkParent(byPath map[string][]FileResult, name string) bool {
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		for _, file := range byPath[dir] {
			if unreadableLinkFile(file) {
				return true
			}
		}
		if dir == "." {
			return false
		}
	}
}

func composeIncludeTarget(matches []FileResult) (*LinkEnd, string) {
	switch len(matches) {
	case 0:
		return nil, "target-not-in-tree"
	case 1:
		file := matches[0]
		if unreadableLinkFile(file) || file.Result.Dialect != "docker-compose" {
			return nil, "unreadable"
		}
		var target *LinkEnd
		for _, symbol := range file.Result.Symbols {
			if symbol.Kind == "ComposeFile" {
				if target != nil {
					return nil, "ambiguous"
				}
				target = &LinkEnd{Path: file.Path, Key: symbol.Key}
			}
		}
		if target != nil {
			return target, ""
		}
		return nil, "unreadable"
	default:
		return nil, "ambiguous"
	}
}
