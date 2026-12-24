package deps

import (
	"path"
	"strings"

	goversion "go/version"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// vendorList reads dir/modules.txt, which the go command uses in vendor mode: go.mod has go 1.14 or later, and the
// list marks each requirement explicit at its version and records each replacement as go.mod writes it. It returns
// nil when vendor mode is not proven.
func (g goRead) vendorList(dir string, manifest *modfile.File) map[string]module.Version {
	if manifest == nil || manifest.Go == nil || goversion.Compare("go"+manifest.Go.Version, "go1.14") < 0 {
		return nil
	}
	body, code := readSource(g.repo, path.Join(dir, "modules.txt"))
	if code != "" {
		return nil
	}
	packages := map[string]module.Version{}
	explicit, replaced := map[module.Version]bool{}, map[module.Version]module.Version{}
	var current module.Version
	var swapped bool
	for line := range strings.Lines(string(body)) {
		line = strings.TrimRight(line, "\r\n")
		if header, ok := strings.CutPrefix(line, "# "); ok {
			old, new, arrow := strings.Cut(header, " => ")
			o, n := strings.Fields(old), strings.Fields(new)
			if len(o) == 0 || len(o) > 2 || arrow && (len(n) == 0 || len(n) > 2) || !arrow && len(o) != 2 {
				return nil
			}
			current, swapped = module.Version{Path: o[0]}, arrow
			if len(o) == 2 {
				current.Version = o[1]
			}
			if arrow {
				to := module.Version{Path: n[0]}
				if len(n) == 2 {
					to.Version = n[1]
				}
				replaced[current] = to
			}
		} else if marks, ok := strings.CutPrefix(line, "## "); ok {
			for _, mark := range strings.Split(marks, ";") {
				if strings.TrimSpace(mark) == "explicit" {
					explicit[current] = true
				}
			}
		} else if line != "" {
			if current.Path == "" || module.CheckImportPath(line) != nil {
				return nil
			}
			m := current
			if swapped {
				m.Version = ""
			}
			packages[line] = m
		}
	}
	required := map[module.Version]bool{}
	for _, r := range manifest.Require {
		required[r.Mod] = true
		if !explicit[r.Mod] {
			return nil
		}
	}
	for m := range explicit {
		if !required[m] {
			return nil
		}
	}
	written := map[module.Version]module.Version{}
	for _, r := range manifest.Replace {
		written[r.Old] = r.New
	}
	for old, new := range written {
		if replaced[old] != new {
			return nil
		}
	}
	for old, new := range replaced {
		// The list repeats a replacement of a path at each version it lists.
		if to, ok := written[old]; (!ok || to != new) && written[module.Version{Path: old.Path}] != new {
			return nil
		}
	}
	if len(explicit) == 0 && len(packages) == 0 {
		return nil
	}
	return packages
}
