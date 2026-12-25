package view

import (
	"path"
	"slices"
	"strings"
)

// markdownLinks joins each local Markdown link to the file it names in the
// tree listing. It reads no content of the target, so a binary or skipped
// file is still linked.
func markdownLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	dirs := map[string]bool{".": true}
	for name := range byPath {
		for dir := path.Dir(name); !dirs[dir]; dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	sites := siteRoots(byPath, dirs)
	for _, file := range files {
		inSite := slices.ContainsFunc(sites, func(root string) bool { return within(file.Path, root) })
		for _, ref := range file.Result.MarkdownLinks {
			at := ref.Range
			link := Link{
				Family: "markdown", Edge: "link", From: LinkEnd{Path: file.Path}, Strategy: "repo-path",
				Line: int(at.Line), Status: "unknown", Range: &at, Fragment: ref.Fragment,
			}
			switch {
			case unreadableLinkFile(file):
				link.Reason = "unreadable"
			case ref.Outside:
				link.Reason = "outside-tree"
			default:
				link.To, link.Reason = markdownLinkEnd(byPath, dirs, ref.Target, ref.TrailingSlash)
				if link.To != nil {
					link.Status = "linked"
				}
				ext := path.Ext(ref.Target)
				switch {
				case link.Reason != reasonAbsent || len(byPath[ref.Target]) > 0:
				case strings.Contains(ref.Target, "{{") || strings.Contains(ref.Target, "{%"):
					link.Reason = "needs-render"
				case inSite && (ref.Rooted || ext == "" || ext == ".html"):
					link.Reason = "site-route"
				default:
					link.missing(ref.Target)
				}
			}
			out = append(out, link)
		}
	}
	return out
}

// Read limits skip a file the tree listing holds. Any other error leaves open
// what the path names.
var markdownListedSkips = []string{"file-byte-limit", "byte-limit", "file-limit"}

func markdownLinkEnd(byPath map[string][]FileResult, dirs map[string]bool, target string, slash bool) (*LinkEnd, string) {
	matches := byPath[target]
	switch {
	case len(matches) > 1:
		return nil, "ambiguous"
	case len(matches) == 1 && matches[0].Err != "" && !slices.Contains(markdownListedSkips, matches[0].Err):
		return nil, "unreadable"
	case len(matches) == 1 && !slash:
		return &LinkEnd{Path: target}, ""
	case len(matches) == 0 && dirs[target]:
		return nil, "directory-target"
	case len(matches) == 0 && unreadableLinkParent(byPath, target):
		return nil, "unreadable"
	}
	return nil, "target-not-in-tree"
}
