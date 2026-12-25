package view

import (
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
)

const kustomizeFactPrefix = "kustomize."

func kustomizeLinks(file FileResult, byPath map[string][]FileResult, out []Link) []Link {
	key := kustomizeRootKey(file)
	first := len(out)
	for _, fact := range file.Result.Facts {
		field, suffix, ok := kustomizeEntry(fact.Key)
		if edge := kustomizePathEdge(field); ok && edge != "" && suffix == "path" {
			link := newKustomizeLink(file, key, edge, "repo-path", fact.Line)
			if !unreadableLinkFile(file) {
				link.To, link.Reason = kustomizePathTarget(file.Path, field, fact.Value, byPath)
				if link.To != nil && link.To.Path != path.Join(path.Dir(file.Path), fact.Value) {
					// The entry names a directory, which has to build too.
					if reason := KustomizeLoadable(link.To.Path, byPath, path.Dir(file.Path)); reason != "" {
						link.To, link.Reason = nil, reason
					}
				}
				if link.To != nil {
					link.Status = "linked"
				}
				// Another Git host may be written without a scheme.
				if !strings.Contains(fact.Value, "//") && !strings.Contains(fact.Value, "?ref=") {
					link.missingIfAbsent(byPath, path.Join(path.Dir(file.Path), fact.Value))
				}
			}
			out = append(out, link)
		}
	}
	for _, item := range file.Result.Unresolved {
		field, suffix, _ := kustomizeEntry(item.Edge)
		if field == "" {
			field = kustomizeListField(item.Edge)
		}
		if suffix != "" && suffix != "path" {
			continue
		}
		edge, strategy := kustomizePathEdge(field), "repo-path"
		switch field {
		case "configMapGenerator", "secretGenerator", "generators", "helmCharts":
			edge, strategy = "generator", "declared-input"
		case "transformers":
			edge, strategy = "transformer", "declared-input"
		case "patches", "patchesJson6902", "patchesStrategicMerge":
			if item.Reason == "needs-render" && suffix == "" {
				edge, strategy = "patch-target", "resource-selector"
			}
		}
		if edge != "" {
			link := newKustomizeLink(file, key, edge, strategy, item.Line)
			link.Reason = kustomizeUnknownReason(item.Reason)
			out = append(out, link)
		}
	}
	out = kustomizeSelectorUnknowns(file, byPath, out)
	// kustomize refuses a directory with two of these files, so neither one's
	// declarations are ever read.
	if kustomizeTwice(path.Dir(file.Path), byPath) {
		for i := first; i < len(out); i++ {
			out[i].Status, out[i].To, out[i].Reason = "unknown", nil, "ambiguous"
			out[i].Checks = nil
		}
	}
	return out
}

func kustomizeTwice(dir string, byPath map[string][]FileResult) bool {
	names := 0
	for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
		names += len(byPath[path.Join(dir, name)])
	}
	return names > 1
}

// KustomizeLoadable is the reason kustomize build refuses the directory of the
// kustomization at name, or "" when nothing read proves a refusal, which is no
// proof that it builds. above holds the directories of the kustomizations that
// lead to it.
func KustomizeLoadable(name string, byPath map[string][]FileResult, above ...string) string {
	return kustomizeRefusal(name, byPath, above, map[string]bool{})
}

// kustomizeRefusal is why kustomize build refuses the directory of the
// kustomization at name, or "" when nothing read here says it does. above holds
// the directories of the kustomizations that lead to it, and done the ones
// already followed. An entry that could not be read refuses nothing.
func kustomizeRefusal(name string, byPath map[string][]FileResult, above []string, done map[string]bool) string {
	dir := path.Dir(name)
	// A directory that is, or holds, one already open is a cycle.
	if slices.ContainsFunc(above, func(open string) bool {
		return dir == "." || open == dir || strings.HasPrefix(open, dir+"/")
	}) {
		return "ambiguous"
	}
	if done[name] || len(byPath[name]) != 1 || unreadableLinkFile(byPath[name][0]) {
		return ""
	}
	done[name] = true
	if kustomizeTwice(dir, byPath) {
		return "ambiguous"
	}
	for _, fact := range byPath[name][0].Result.Facts {
		field, suffix, ok := kustomizeEntry(fact.Key)
		if !ok || suffix != "path" || kustomizePathEdge(field) == "" {
			continue
		}
		end, reason := kustomizePathTarget(name, field, fact.Value, byPath)
		joined := path.Join(dir, fact.Value)
		switch {
		case end == nil:
			// A path that leaves the tree read may still exist on disk.
			if reason == "outside-tree" || reason == "ambiguous" || reason == "target-not-in-tree" && fs.ValidPath(joined) {
				return reason
			}
		case end.Path != joined:
			if reason := kustomizeRefusal(end.Path, byPath, append(slices.Clip(above), dir), done); reason != "" {
				return reason
			}
		}
	}
	return ""
}

// kustomizeEntry recognizes a list declaration. Numeric indices are part of
// the source identity and won't be confused with nested selector keys.
func kustomizeEntry(key string) (field, suffix string, ok bool) {
	value, ok := strings.CutPrefix(key, kustomizeFactPrefix)
	if !ok {
		return "", "", false
	}
	field, indexed, ok := strings.Cut(value, ".")
	if !ok {
		return "", "", false
	}
	index, suffix, _ := strings.Cut(indexed, ".")
	_, err := strconv.ParseUint(index, 10, 64)
	return field, suffix, err == nil
}

func kustomizeListField(key string) string {
	if field, _, ok := kustomizeEntry(key); ok {
		return field
	}
	field, _ := strings.CutPrefix(key, kustomizeFactPrefix)
	return field
}

func kustomizePathEdge(field string) string {
	switch field {
	case "resources":
		return "resource"
	case "bases":
		return "base"
	case "components":
		return "component"
	case "patches", "patchesJson6902", "patchesStrategicMerge":
		return "patch"
	case "replacements":
		return "replacement-config"
	}
	return ""
}

func newKustomizeLink(file FileResult, key, edge, strategy string, line int) Link {
	return Link{
		Family: "kustomize", Edge: edge, From: LinkEnd{Path: file.Path, Key: key},
		Strategy: strategy, Line: line, Status: "unknown", Reason: "unreadable",
	}
}

func kustomizeUnknownReason(reason string) string {
	switch reason {
	case "remote", "needs-render", "target-not-in-tree", "ambiguous":
		return reason
	default:
		return "unreadable"
	}
}

func kustomizeRootKey(file FileResult) string {
	for _, symbol := range file.Result.Symbols {
		if symbol.Kind == "Kustomization" {
			return symbol.Key
		}
	}
	return ""
}

func kustomizeComponent(file FileResult) bool {
	for _, fact := range file.Result.Facts {
		if fact.Key == "kustomize.component" && fact.Value == "true" {
			return true
		}
	}
	return false
}

func kustomizePathTarget(from, field, raw string, byPath map[string][]FileResult) (*LinkEnd, string) {
	if path.IsAbs(raw) {
		return nil, "outside-tree"
	}
	if raw == "" || strings.ContainsAny(raw, "\\:\x00\n\r") {
		// Not a path, so nothing was looked up.
		return nil, "unreadable"
	}
	target := path.Join(path.Dir(from), raw)
	if !fs.ValidPath(target) {
		return nil, "outside-tree"
	}
	pick := byPath[target]
	if field == "components" && len(pick) != 0 {
		return nil, "unreadable"
	}
	// kustomize build loads a file only from the kustomization's own directory
	// or below it, unless its load restrictor is turned off.
	if dir := path.Dir(from); len(pick) != 0 && dir != "." && !strings.HasPrefix(target, dir+"/") {
		return nil, "outside-tree"
	}
	mayBeDirectory := field == "resources" || field == "bases" || field == "components"
	if len(pick) == 0 && mayBeDirectory {
		for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
			pick = append(pick, byPath[path.Join(target, name)]...)
		}
	}
	switch len(pick) {
	case 0:
		if unreadableLinkParent(byPath, target) {
			return nil, "unreadable"
		}
		return nil, "target-not-in-tree"
	case 1:
		file := pick[0]
		if unreadableLinkFile(file) {
			return nil, "unreadable"
		}
		if file.Path == from {
			return nil, "ambiguous"
		}
		if kustomizeComponent(file) != (field == "components") {
			return nil, "unreadable"
		}
		if field == "components" && (file.Result.Dialect != "kustomize" || kustomizeRootKey(file) == "") {
			return nil, "unreadable"
		}
		end := &LinkEnd{Path: file.Path}
		if mayBeDirectory && file.Result.Dialect == "kustomize" {
			end.Key = kustomizeRootKey(file)
			if end.Key == "" {
				return nil, "unreadable"
			}
		}
		return end, ""
	default:
		return nil, "ambiguous"
	}
}
