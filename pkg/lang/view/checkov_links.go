package view

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const checkovResourceFamily = "checkov-resource"

// checkovProviderName is the shape a string must have to be printed.
var checkovProviderName = regexp.MustCompile(`^[a-z*][a-z0-9_*-]*$`)

var checkovCategory = regexp.MustCompile(`\bBase(Resource|Data|Provider|Module)\w*Check\b`)

type checkovBlock struct {
	end LinkEnd
	// name is the resource type, and data says which block holds it.
	name string
	data bool
}

// checkovResourceLinks joins each custom Checkov check to the resource and
// data blocks of the types it names. A link says that the check examines the
// block, not that the block passes. It assumes every Terraform file of the
// tree is scanned, and it does not read the blocks of a remote module.
func checkovResourceLinks(files []FileResult, _ map[string][]FileResult, out []Link) []Link {
	var blocks []checkovBlock
	unreadBlocks := false
	for _, file := range files {
		// An unread directory has a path with no extension.
		ext := path.Ext(file.Path)
		if unreadableLinkFile(file) && (ext == ".tf" || ext == "" && file.Err != "" && file.Err != "vcs-metadata") {
			unreadBlocks = true
		}
		if file.Result.Dialect != "terraform" || ext != ".tf" {
			continue
		}
		for _, s := range file.Result.Symbols {
			if s.Kind != "TerraformResource" && s.Kind != "TerraformData" {
				continue
			}
			name, data := strings.CutPrefix(s.Name, "data.")
			kind, _, _ := strings.Cut(name, ".")
			blocks = append(blocks, checkovBlock{end: LinkEnd{Path: file.Path, Key: s.Key}, name: kind, data: data})
		}
	}
	graphIDs := map[string]int{}
	for _, file := range files {
		for _, s := range file.Result.Symbols {
			if s.Kind == "CheckovGraphCheck" {
				graphIDs[s.Name]++
			}
		}
	}
	for _, file := range files {
		if file.Result.Dialect != "checkov-policies" && !unreadCheckovPath(file) {
			continue
		}
		found := false
		for _, s := range file.Result.Symbols {
			if s.Kind == "CheckovCheck" || s.Kind == "CheckovGraphCheck" {
				found = true
				out = checkovCheckLinks(file, s, graphIDs[s.Name] > 1, blocks, unreadBlocks, out)
			}
		}
		switch {
		case found || strings.HasPrefix(path.Base(file.Path), "__"):
		case unreadableLinkFile(file):
			out = append(out, checkovLink(file.Path, "", 0, "unknown", "unreadable"))
		default:
			// A check whose id is computed is not read, and a helper file
			// looks the same.
			out = append(out, checkovLink(file.Path, "", 0, "unknown", "no-check-read"))
		}
	}
	return out
}

func unreadCheckovPath(file FileResult) bool {
	if !unreadableLinkFile(file) {
		return false
	}
	dirs := "/" + path.Dir(file.Path) + "/"
	switch path.Ext(file.Path) {
	case ".py":
		return slices.ContainsFunc([]string{"resource", "data", "provider", "module"}, func(d string) bool {
			return strings.Contains(dirs, "/checks/"+d+"/")
		})
	case ".yaml", ".yml":
		return strings.Contains(dirs, "/checks/graph_checks/")
	}
	return false
}

func checkovLink(file, key string, line int, status, reason string) Link {
	return Link{
		Family: checkovResourceFamily, Edge: "examines", From: LinkEnd{Path: file, Key: key},
		Strategy: "resource-type", Line: line, Status: status, Reason: reason,
	}
}

// checkovPythonCategory is the kind of block a Python check is run on. The
// base class says it, and the directory says it for a base it does not name.
func checkovPythonCategory(filePath, signature string) string {
	if m := checkovCategory.FindStringSubmatch(signature); m != nil {
		return strings.ToLower(m[1])
	}
	dirs := strings.Split(path.Dir(filePath), "/")
	for i := len(dirs) - 1; i > 0; i-- {
		if dirs[i-1] == "checks" {
			return dirs[i]
		}
	}
	return ""
}

// checkovProviders is the types of a check that examines provider blocks
// only: those a Python provider check names, or those of a graph check whose
// every type starts with provider.
func checkovProviders(graph bool, category string, refs []lang.Reference) []lang.Reference {
	if !graph && category == "provider" {
		return refs
	}
	other := func(ref lang.Reference) bool {
		return !strings.HasPrefix(strings.ToLower(cmp.Or(ref.Raw, ref.To)), "provider.")
	}
	if graph && !slices.ContainsFunc(refs, other) {
		return refs
	}
	return nil
}

func checkovCheckLinks(file FileResult, check lang.Symbol, duplicate bool, blocks []checkovBlock, unreadBlocks bool, out []Link) []Link {
	graph := check.Kind == "CheckovGraphCheck"
	edge, category := "resource_type", ""
	if !graph {
		edge, category = "call", checkovPythonCategory(file.Path, check.Signature)
	}
	unknown := func(reason string) []Link {
		return append(out, checkovLink(file.Path, check.Key, check.Line, "unknown", reason))
	}
	switch {
	case unreadableLinkFile(file):
		return unknown("unreadable")
	case category == "module":
		return unknown("not-read")
	case graph && duplicate:
		// Checkov loads only the first graph check of an id.
		return unknown("duplicate-id")
	}
	var refs, filtered []lang.Reference
	conditions := map[string]bool{}
	untyped, negatedConnection := false, false
	for _, ref := range file.Result.References {
		if ref.From != check.Key {
			continue
		}
		switch ref.Edge {
		case edge:
			refs = append(refs, ref)
		case "condition":
			conditions[cmp.Or(ref.Raw, ref.To)] = true
		case "filter_type":
			filtered = append(filtered, ref)
		case "untyped_leaf":
			untyped = true
		case "connection_operator":
			negatedConnection = negatedConnection || cmp.Or(ref.Raw, ref.To) != "exists"
		}
	}
	if !graph && len(refs) == 0 {
		refs = checkovNamedTypes(file.Src, check)
	}
	// A provider check examines a provider block, so it has no pair with a
	// resource or data block.
	if providers := checkovProviders(graph, category, refs); len(providers) > 0 {
		var links []Link
		for _, ref := range providers {
			link := checkovLink(file.Path, check.Key, ref.Line, "provider", "")
			link.Provider = strings.TrimPrefix(cmp.Or(ref.Raw, ref.To), "provider.")
			if !checkovProviderName.MatchString(link.Provider) {
				return unknown("computed-types")
			}
			links = append(links, link)
		}
		return append(out, links...)
	}
	// The filter of a top-level and says which blocks connections that must
	// exist are checked from, so its list is the types of the check.
	connected := conditions["connection"] && len(filtered) > 0 && !negatedConnection && !conditions["not"]
	// An or of attribute leaves that each name types examines their union.
	union := conditions["or"] && !untyped && len(refs) > 0 &&
		!conditions["connection"] && !conditions["filter"] && !conditions["not"] && !conditions["resource"]
	switch {
	case connected:
		refs = filtered
	case conditions["connection"]:
		return unknown("connection-condition")
	case conditions["or"] && !union:
		return unknown("or-condition")
	case conditions["not"]:
		return unknown("not-condition")
	}
	if len(refs) == 0 {
		return unknown("computed-types")
	}
	for _, ref := range refs {
		name := strings.ToLower(cmp.Or(ref.Raw, ref.To))
		// Checkov takes these types of a graph check from its own catalog.
		if graph && (name == "all" || name == "taggable") {
			return unknown("catalog-types")
		}
		if graph && strings.HasPrefix(name, "provider.") {
			return unknown("not-read")
		}
	}
	// A resource condition with exists is an allowlist: Checkov fails every
	// block whose type it does not name.
	if conditions["resource"] && conditions["exists"] {
		return unknown("allowlist")
	}
	// The values of a filter are not read and could be fewer than the types.
	status := "linked"
	if conditions["filter"] && !connected {
		status = "candidate"
	}
	matched := false
	for _, block := range blocks {
		i := slices.IndexFunc(refs, func(ref lang.Reference) bool {
			name := cmp.Or(ref.Raw, ref.To)
			// A graph check takes a type as written, with data. before
			// the type of a data block. A Python check takes a pattern, on
			// its own category.
			if graph {
				kind, data := strings.CutPrefix(name, "data.")
				return data == block.data && kind == block.name
			}
			ok, err := path.Match(name, block.name)
			return err == nil && ok && block.data == (category == "data")
		})
		if i >= 0 {
			matched = true
			link := checkovLink(file.Path, check.Key, refs[i].Line, status, "")
			end := block.end
			link.To = &end
			out = append(out, link)
		}
	}
	switch {
	case unreadBlocks:
		return append(out, checkovLink(file.Path, check.Key, refs[0].Line, "unknown", "unreadable"))
	case !matched:
		return append(out, checkovLink(file.Path, check.Key, refs[0].Line, "unmatched", ""))
	}
	return out
}
