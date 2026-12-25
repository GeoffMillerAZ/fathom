package view

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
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
			if ref.FragmentText != "" {
				out = append(out, markdownAnchorLinks(file, byPath, dirs, sites, inSite, ref)...)
			}
			if ref.AnchorOnly {
				continue
			}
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

// markdownAnchorLinks joins the fragment of one link to an anchor of the file
// it names. An anchor is missing only when a Markdown file was read whole and
// no site generator, whose slug rule may differ, builds either end.
func markdownAnchorLinks(file FileResult, byPath map[string][]FileResult, dirs map[string]bool, sites []string, inSite bool, ref lang.MarkdownLink) []Link {
	at := ref.Range
	link := Link{
		Family: "markdown", Edge: markdownAnchorEdge, From: LinkEnd{Path: file.Path}, Strategy: "repo-path",
		Line: int(at.Line), Status: "unknown", Range: &at, Fragment: true,
	}
	switch {
	case unreadableLinkFile(file):
		link.Reason = "unreadable"
		return []Link{link}
	case ref.Outside:
		link.Reason = "outside-tree"
		return []Link{link}
	}
	if end, reason := markdownLinkEnd(byPath, dirs, ref.Target, ref.TrailingSlash); end == nil {
		link.Reason = reason
		return []Link{link}
	}
	ext := strings.ToLower(path.Ext(ref.Target))
	target := byPath[ref.Target][0]
	switch {
	case ext != ".md" && ext != ".markdown":
		link.Reason = "not-markdown"
	case unreadableLinkFile(target) || target.Result.MarkdownAnchors == nil:
		link.Reason = "unreadable"
	default:
		end := &LinkEnd{Path: ref.Target, Key: ref.FragmentText}
		has := func(id string) bool {
			_, found := slices.BinarySearch(target.Result.MarkdownAnchors, id)
			return found
		}
		// HTML scrolls to the top for "top" when nothing has that id.
		lower := strings.ToLower(ref.FragmentText)
		switch {
		case has(ref.FragmentText) || has(lower) || lower == "top":
			link.Status, link.To = "linked", end
		case markdownLineAnchor.MatchString(ref.FragmentText):
			link.Reason = "line-anchor"
		case inSite || slices.ContainsFunc(sites, func(root string) bool { return within(ref.Target, root) }):
			link.Reason = "site-route"
		default:
			link.Status, link.Reason, link.Target = "missing", reasonNoAnchor, end
		}
	}
	return []Link{link}
}

const (
	markdownAnchorEdge = "anchor"
	reasonNoAnchor     = "anchor-not-in-file"
)

var markdownLineAnchor = regexp.MustCompile(`^L\d+(C\d+)?(-L\d+(C\d+)?)?$`)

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
