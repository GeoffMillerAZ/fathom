package view

import (
	"io/fs"
	"path"
	"strings"
)

// terraformLinks links the module calls and the names of each module directory.
func terraformLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	return terraformNameLinks(files, byPath, terraformModuleLinks(files, byPath, out))
}

// Terraform and OpenTofu ignore dot-prefixed basenames when loading a
// directory. A dot in a parent directory does not hide its configuration.
func terraformHidden(name string) bool {
	return strings.HasPrefix(path.Base(name), ".")
}

// terraformModuleLinks links each module call with a local source to the
// directory it loads. The target's path is that directory and its key is
// empty. A directory exists when a .tf file sits directly in it.
func terraformModuleLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	dirs := terraformDirs(files)
	for _, file := range files {
		if file.Result.Dialect != "terraform" || !strings.HasSuffix(file.Path, ".tf") || terraformHidden(file.Path) {
			continue
		}
		dir := path.Dir(file.Path)
		override := terraformOverride(file.Path)
		// OpenTofu loads a .tofu file in place of the .tf file of its name.
		shadowed := len(byPath[strings.TrimSuffix(file.Path, ".tf")+".tofu"]) > 0
		for _, fact := range file.Result.Facts {
			local := fact.Key == "terraform.module.local_source"
			if !local && fact.Key != "terraform.module.source" {
				continue
			}
			name := terraformModuleName(fact.Entity)
			// An override of a call written elsewhere is not a second call.
			if override && dirs[dir].calls[name] {
				continue
			}
			link := Link{
				Family: "terraform", Edge: "module", From: LinkEnd{Path: file.Path, Key: fact.Entity},
				Strategy: "local-source", Line: fact.Line, Status: "unknown",
			}
			switch {
			case unreadableLinkFile(file) || dirs[dir].unreadOverride:
				link.Reason = "unreadable"
			case override || shadowed || dirs[dir].overridden[name]:
				link.Reason = "ambiguous"
			case !local && fact.Value == "":
				link.Reason = "needs-render"
			case !local:
				link.Reason = "remote"
			case fact.Value == "":
				// The reader records an absolute source without its value.
				link.Reason = "outside-tree"
			default:
				target := path.Join(dir, fact.Value)
				link.To, link.Reason = terraformTarget(dirs, byPath, target)
				if link.To != nil {
					link.Status = "linked"
				}
				link.missingIfAbsent(byPath, target)
			}
			if op, ok := linkOperand("path", fact.Range, fact.RangeWithheld); ok {
				link.Operands = []LinkOperand{op}
			}
			out = append(out, link)
		}
	}
	return out
}

type terraformDir struct {
	// tf and other report a .tf file, and a .tofu or .tf.json file.
	tf, other bool
	// unreadOverride reports an override file whose calls were not read.
	unreadOverride bool
	// calls names the calls with a source outside the override files, and
	// overridden those with a source inside one.
	calls, overridden map[string]bool
}

func terraformDirs(files []FileResult) map[string]terraformDir {
	dirs := make(map[string]terraformDir)
	for _, file := range files {
		tf := strings.HasSuffix(file.Path, ".tf")
		other := strings.HasSuffix(file.Path, ".tofu") || strings.HasSuffix(file.Path, ".tf.json") ||
			strings.HasSuffix(file.Path, ".tofu.json")
		if !tf && !other {
			continue
		}
		name := path.Dir(file.Path)
		dir := dirs[name]
		if dir.calls == nil {
			dir.calls, dir.overridden = map[string]bool{}, map[string]bool{}
		}
		dir.tf, dir.other = dir.tf || tf, dir.other || other
		// The file still witnesses a local directory, even if the loader
		// ignores all its blocks.
		if terraformHidden(file.Path) {
			dirs[name] = dir
			continue
		}
		override := terraformOverride(file.Path)
		if override && (other || unreadableLinkFile(file)) {
			dir.unreadOverride = true
		}
		for _, fact := range file.Result.Facts {
			if fact.Key == "terraform.module.source" || fact.Key == "terraform.module.local_source" {
				if override {
					dir.overridden[terraformModuleName(fact.Entity)] = true
				} else {
					dir.calls[terraformModuleName(fact.Entity)] = true
				}
			}
		}
		dirs[name] = dir
	}
	return dirs
}

// terraformOverride reports the file names Terraform and OpenTofu merge
// over the other files of their directory.
func terraformOverride(name string) bool {
	base := path.Base(name)
	for _, suffix := range []string{".tf.json", ".tofu.json", ".tf", ".tofu"} {
		if stem, ok := strings.CutSuffix(base, suffix); ok {
			return stem == "override" || strings.HasSuffix(stem, "_override")
		}
	}
	return false
}

// terraformModuleName is the call name of a module entity. A call name has
// no dot, and the entity may carry a package prefix.
func terraformModuleName(entity string) string {
	return entity[strings.LastIndexByte(entity, '.')+1:]
}

func terraformTarget(dirs map[string]terraformDir, byPath map[string][]FileResult, target string) (*LinkEnd, string) {
	switch {
	case !fs.ValidPath(target):
		return nil, "outside-tree"
	case dirs[target].tf:
		return &LinkEnd{Path: target}, ""
	// The child path makes the check cover the target itself.
	case dirs[target].other || unreadableLinkParent(byPath, path.Join(target, "_")):
		return nil, "unreadable"
	}
	return nil, "target-not-in-tree"
}
