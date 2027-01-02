package view

import (
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

var terraformDeclKinds = map[string]bool{
	"TerraformVariable": true, "TerraformLocal": true, "TerraformData": true, "TerraformResource": true,
	"TerraformModule": true, "TerraformOutput": true,
}

type terraformModule struct {
	// decls holds the declarations of each address, those of override files apart.
	decls, overrides map[string][]LinkEnd
	// open says why an address or output that is not found may still exist.
	open string
	// calls holds the source fact of each module call outside override files.
	calls     map[string][]terraformCall
	instanced map[string]bool
	files     []terraformFile
}

type terraformCall struct {
	local  bool
	source string
}

type terraformFile struct {
	path string
	// keys maps the address of each symbol to its key.
	keys map[string]string
	refs []extractor.TerraformRef
}

// terraformNameLinks joins each reference of a module directory to the block
// that declares it, and each module output read to the output of a local child.
// A .tf file without its bytes adds declarations and no reference.
func terraformNameLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	dirs := terraformDirs(files)
	modules := map[string]*terraformModule{}
	module := func(dir string) *terraformModule {
		m := modules[dir]
		if m == nil {
			m = &terraformModule{decls: map[string][]LinkEnd{}, overrides: map[string][]LinkEnd{},
				calls: map[string][]terraformCall{}, instanced: map[string]bool{}}
			modules[dir] = m
		}
		return m
	}
	unread := map[string]bool{}
	for _, file := range files {
		tf := strings.HasSuffix(file.Path, ".tf")
		json := strings.HasSuffix(file.Path, ".tf.json") || strings.HasSuffix(file.Path, ".tofu.json")
		tofu := strings.HasSuffix(file.Path, ".tofu")
		if !tf && !json && !tofu {
			continue
		}
		dir := path.Dir(file.Path)
		m := module(dir)
		if terraformHidden(file.Path) {
			continue
		}
		// OpenTofu loads a .tofu file in place of the .tf file of its name.
		shadowed := tf && len(byPath[strings.TrimSuffix(file.Path, ".tf")+".tofu"]) > 0
		override := terraformOverride(file.Path)
		if json || unreadableLinkFile(file) {
			unread[dir] = true
		}
		if override || tofu {
			m.open = "ambiguous"
		}
		if !tf {
			continue
		}
		source := terraformFile{path: file.Path, keys: map[string]string{}}
		var hidden []string
		if file.Src != nil && !unreadableLinkFile(file) {
			refs, ok := extractor.ScanTerraformRefs(file.Src)
			if !ok {
				unread[dir] = true
			}
			source.refs, hidden = refs.Refs, refs.Hidden
			for _, name := range refs.Instanced {
				m.instanced[name] = true
			}
		}
		decls := m.decls
		if override {
			decls = m.overrides
		}
		for _, symbol := range file.Result.Symbols {
			if terraformDeclKinds[symbol.Kind] || symbol.Kind == "TerraformProvider" {
				source.keys[symbol.Name] = symbol.Key
			}
			if terraformDeclKinds[symbol.Kind] && !shadowed {
				decls[symbol.Name] = append(decls[symbol.Name], LinkEnd{Path: file.Path, Key: symbol.Key})
			}
		}
		for _, address := range hidden {
			if !shadowed {
				decls[address] = append(decls[address], LinkEnd{Path: file.Path, Key: address})
			}
		}
		if shadowed {
			for i := range source.refs {
				source.refs[i].Line = -source.refs[i].Line // marks an unloaded file
			}
		}
		for _, fact := range file.Result.Facts {
			if local := fact.Key == "terraform.module.local_source"; !override && (local || fact.Key == "terraform.module.source") {
				name := terraformModuleName(fact.Entity)
				m.calls[name] = append(m.calls[name], terraformCall{local, fact.Value})
			}
		}
		m.files = append(m.files, source)
	}
	// open is why an unfound name of dir may exist, "" when it does not.
	open := func(dir string) string {
		if unread[dir] || unreadableLinkParent(byPath, path.Join(dir, "x")) {
			return "unreadable"
		}
		if m := modules[dir]; m != nil {
			return m.open
		}
		return ""
	}
	for dir, m := range modules {
		why := open(dir)
		for _, file := range m.files {
			seen := map[extractor.TerraformRef]bool{}
			for _, ref := range file.refs {
				unloaded := ref.Line < 0
				ref.Line = max(ref.Line, -ref.Line)
				// A block, line and name link once, and each output read of them once.
				once := extractor.TerraformRef{Block: ref.Block, Address: ref.Address, Line: ref.Line}
				named := seen[once]
				seen[once] = true
				read := once
				read.Output = ref.Output
				if ref.Output != "" {
					if seen[read] {
						ref.Output = ""
					}
					seen[read] = true
				}
				if named && ref.Output == "" {
					continue
				}
				link := Link{
					Family: "terraform", Edge: "references", From: LinkEnd{Path: file.path, Key: file.keys[ref.Block]},
					Strategy: "module-name", Line: ref.Line, Status: "unknown",
				}
				found := m.decls[ref.Address]
				if len(found) == 0 {
					found = m.overrides[ref.Address]
				}
				switch {
				case unloaded:
					link.Reason = "ambiguous"
				case len(found) == 1:
					link.To, link.Status = &LinkEnd{Path: found[0].Path, Key: found[0].Key}, "linked"
				case len(found) > 1:
					link.Reason = "ambiguous"
				case why != "":
					link.Reason = why
				default:
					link.Status, link.Reason = "missing", reasonNoName
					link.Target = &LinkEnd{Path: dir, Key: ref.Address}
				}
				if !named {
					out = append(out, link)
				}
				if ref.Output == "" || unloaded || len(found) == 0 {
					continue
				}
				name := strings.TrimPrefix(ref.Address, "module.")
				link.To, link.Target, link.Status, link.Reason, link.Strategy = nil, nil, "unknown", "", "module-output"
				calls := m.calls[name]
				var child string
				switch {
				case dirs[dir].unreadOverride:
					link.Reason = "unreadable"
				case dirs[dir].overridden[name] || len(calls) != 1:
					link.Reason = "ambiguous"
				case !calls[0].local && calls[0].source == "":
					link.Reason = "needs-render"
				case !calls[0].local:
					link.Reason = "remote"
				case calls[0].source == "" || escapesTree(dir, calls[0].source):
					link.Reason = "outside-tree"
				default:
					child = path.Join(dir, calls[0].source)
				}
				if child != "" {
					var outputs []LinkEnd
					if c := modules[child]; c != nil {
						address := "output." + ref.Output
						outputs = slices.Concat(c.decls[address], c.overrides[address])
					}
					switch {
					case len(outputs) == 1:
						link.To, link.Status = &outputs[0], "linked"
					case len(outputs) > 1:
						link.Reason = "ambiguous"
					case open(child) != "":
						link.Reason = open(child)
					case modules[child] == nil:
						link.Reason = reasonAbsent
					case ref.Tried:
						link.Reason = "fallback"
					case m.instanced[name] && !ref.Indexed:
						link.Reason = "ambiguous" // the step may be an instance key
					default:
						link.Status, link.Reason = "missing", reasonNoName
						link.Target = &LinkEnd{Path: child, Key: "output." + ref.Output}
					}
				}
				out = append(out, link)
			}
		}
	}
	return out
}
