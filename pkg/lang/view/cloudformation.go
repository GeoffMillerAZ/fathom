package view

import (
	"io/fs"
	"path"
	"strings"
)

func templateEdge(edge string) bool {
	return edge == "nested_stack" || edge == "nested_application"
}

// The template resource's key and line survive a standalone round trip.
// A remote location is an input, never a path to search in the tree.
func cloudFormationLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	add := func(entity, edge string, line int, target, reason string) {
		link := Link{Family: "cloudformation", Edge: edge, From: LinkEnd{Path: file.Path, Key: entity}, Strategy: "repo-path", Line: line, Status: "unknown"}
		switch {
		case unreadableLinkFile(file) || !fs.ValidPath(file.Path):
			link.Reason = "unreadable"
		case len(byPath[file.Path]) != 1 || entity == "":
			link.Reason = "ambiguous"
		case reason != "":
			link.Reason = reason
		case !fs.ValidPath(target) || target == "." || strings.ContainsAny(target, ":\\?#@"):
			link.Reason = "outside-tree"
		case target == file.Path:
			link.Reason = "ambiguous"
		case unreadableLinkParent(byPath, target):
			link.Reason = "unreadable"
		case len(byPath[target]) == 0:
			link.missing(target)
		case len(byPath[target]) != 1:
			link.Reason = "ambiguous"
		default:
			link.To, link.Reason = cloudFormationTarget(byPath[target][0])
			if link.To != nil {
				link.Status = "linked"
			}
		}
		out = append(out, link)
	}
	for _, ref := range file.Result.References {
		if templateEdge(ref.Edge) {
			why := ""
			written := ref.Raw
			if written == "" {
				written = ref.To
			}
			if ref.Strategy != "repo-path" || written == "" || strings.HasPrefix(written, "/") ||
				strings.TrimSpace(written) != written || strings.ContainsAny(written, ":\\@?*#%$\x00\n\r\t") ||
				path.Join(path.Dir(file.Path), written) != ref.To {
				why = "unreadable"
			}
			add(ref.From, ref.Edge, ref.Line, ref.To, why)
		}
	}
	for _, u := range file.Result.Unresolved {
		if !templateEdge(u.Edge) {
			continue
		}
		why := u.Reason
		switch why {
		case "remote", "remote-unknown", "remote-version":
			why = "remote"
		case "outside-tree", "ambiguous", "needs-render":
		default:
			why = "unreadable"
		}
		add(u.From, u.Edge, u.Line, "", why)
	}
	return out
}

func cloudFormationTarget(file FileResult) (*LinkEnd, string) {
	if file.Result.Dialect != "cloudformation" || unreadableLinkFile(file) {
		return nil, "unreadable"
	}
	var target *LinkEnd
	for _, s := range file.Result.Symbols {
		if s.Kind == "CFNTemplate" {
			if target != nil || s.Key == "" {
				return nil, "ambiguous"
			}
			target = &LinkEnd{Path: file.Path, Key: s.Key}
		}
	}
	if target == nil {
		return nil, "unreadable"
	}
	return target, ""
}

func appendTemplateInputs(out []InventoryEntry, file FileResult) []InventoryEntry {
	for _, fact := range file.Result.Facts {
		if fact.Key != "cloudformation.TemplateURL" && fact.Key != "cloudformation.Location" {
			continue
		}
		pin, value := "unknown", "unknown"
		if !unreadableLinkFile(file) {
			switch fact.Value {
			case "remote-version":
				pin, value = "tag", "literal"
			case "remote":
				pin, value = "unpinned", "literal"
			case "needs-render":
				value = "expression"
			}
		}
		out = append(out, InventoryEntry{Kind: InputCloudFormationTemplate, PinClass: pin, ValueClass: value,
			Source: InputSite{Path: file.Path, Entity: fact.Entity, Line: fact.Line, Fact: fact.Key}})
	}
	return out
}
