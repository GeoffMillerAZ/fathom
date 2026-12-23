package extractor

import (
	"path"
	"strings"
)

// msbuildImportsNote is on every project file: an import is not followed, so
// its project references are the written ones only.
const msbuildImportsNote = "project references that Directory.Build.props, Directory.Build.targets or an imported file adds or removes are not read"

// msbuildProjectReferences reads a project's ProjectReference items. One is
// definite only where the file alone decides it: a literal path, outside any
// condition, that no Remove takes back. Every other is unresolved with why.
// Items inside a target are built at run time and are not the project's own.
func msbuildProjectReferences(res *DocResult, root *docNode, relPath, edge string) {
	type item struct {
		node        *docNode
		conditional bool
	}
	var items []item
	removed := map[string]bool{}
	removesUnknown := false
	groups := func(owner *docNode, conditional bool) {
		for _, group := range msbuildChildren(owner, "ItemGroup") {
			under := conditional || msbuildAttr(group, "@Condition") != nil
			for _, ref := range msbuildChildren(group, "ProjectReference") {
				if remove := msbuildAttr(ref, "@Remove"); remove != nil {
					for value := range strings.SplitSeq(remove.scalar, ";") {
						value = strings.TrimSpace(value)
						if strings.ContainsAny(value, "*?$@%") {
							removesUnknown = true
						} else if value != "" {
							removed[strings.ToLower(repoPath(relPath, value))] = true
						}
					}
				}
				items = append(items, item{ref, under || msbuildAttr(ref, "@Condition") != nil})
			}
		}
	}
	var chooses func(owner *docNode)
	chooses = func(owner *docNode) {
		for _, choose := range msbuildChildren(owner, "Choose") {
			for _, when := range append(msbuildChildren(choose, "When"), msbuildChildren(choose, "Otherwise")...) {
				groups(when, true)
				chooses(when)
			}
		}
	}
	groups(root, false)
	chooses(root)
	for _, it := range items {
		include := msbuildAttr(it.node, "@Include")
		if include == nil {
			continue
		}
		for value := range strings.SplitSeq(include.scalar, ";") {
			if value = strings.TrimSpace(value); value == "" {
				continue
			}
			target, why := repoPath(relPath, value), ""
			switch {
			case strings.Contains(value, "$(") || strings.Contains(value, "@(") || strings.Contains(value, "%"):
				why = "msbuild-expression"
			case msbuildRooted(value):
				why = "no-target"
			case strings.ContainsAny(value, "*?"):
				why = "wildcard"
			case it.conditional:
				why = "conditional"
			case removed[strings.ToLower(target)] || removesUnknown || msbuildAttr(it.node, "@Exclude") != nil:
				why = "removed"
			}
			if why == "" && target == "" {
				why = "no-target"
			}
			if why != "" {
				res.Unresolved = append(res.Unresolved, DocUnresolved{Edge: edge, Raw: value, Reason: why, Line: it.node.line})
				continue
			}
			res.CrossFile = append(res.CrossFile, DocCrossFileRef{Edge: edge, Raw: value, Target: target, Strategy: "repo-path", Line: it.node.line})
		}
	}
	if ext := strings.ToLower(path.Ext(relPath)); strings.HasSuffix(ext, "proj") {
		res.Notes = append(res.Notes, msbuildImportsNote)
	}
}

// msbuildRooted reports a path written from a drive or a root.
func msbuildRooted(value string) bool {
	return strings.HasPrefix(value, "/") || strings.HasPrefix(value, `\`) || len(value) > 1 && value[1] == ':'
}

// msbuildAttr is the value under key of a map node, nil when it has none.
func msbuildAttr(n *docNode, key string) *docNode {
	if n == nil || n.kind != docMap {
		return nil
	}
	for i, k := range n.keys {
		if k == key {
			return n.vals[i]
		}
	}
	return nil
}

// msbuildChildren is n's elements named key: one decodes as itself, several
// as a sequence.
func msbuildChildren(n *docNode, key string) []*docNode {
	switch child := msbuildAttr(n, key); {
	case child == nil:
		return nil
	case child.kind == docSeq:
		return child.items
	default:
		return []*docNode{child}
	}
}
