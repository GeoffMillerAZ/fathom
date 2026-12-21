package deps

import (
	"errors"
	"fmt"
	goversion "go/version"
	"io/fs"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

// needsReplace preserves the parser's authored target and both version slots.
// The admitted copy carries a normalized, root-relative target.
type needsReplace struct {
	module, version, target, targetVersion string
	line                                   int
}

func (n *needsRun) configureReplacements() error {
	if len(n.mod.Replaces) == 0 {
		// The generic reader can reject a parsed manifest because two
		// required modules share a replacement source. Preserve the
		// needs selector error before that generic manifest refusal.
		if n.mod.Dir == "." && n.mod.Broken == "unparsable" && n.ambiguousWrittenProvider() {
			return fmt.Errorf("%w: the provider must name one complete local replace target", ErrNeedsInput)
		}
		return nil
	}
	n.replacementStops = make(map[int]string)
	var locals, located []needsReplace
	targets := make(map[string]int)
	exact := 0
	inside := false
	for _, r := range n.mod.Replaces {
		if r.targetVersion != "" {
			continue
		}
		// The toolchain always selects the main module under its own path.
		// A self-replacement does not create another owned tree.
		if r.module != n.mod.Path {
			if clean, ok := needsCleanPath(r.target); ok {
				switch {
				case clean == n.opt.Provider:
					exact++
				case needsUnder(n.opt.Provider, clean):
					inside = true
				}
			}
		}
		checked, reason := n.checkReplacement(r)
		if checked.target != "" && r.module != n.mod.Path {
			located = append(located, checked)
		}
		if reason != "" {
			n.replacementStops[r.line] = reason
			continue
		}
		if r.module != n.mod.Path {
			locals = append(locals, checked)
			targets[checked.target]++
		}
	}
	if exact > 1 || (inside && exact == 0) {
		return fmt.Errorf("%w: the provider must name one complete local replace target", ErrNeedsInput)
	}
	for _, r := range locals {
		if targets[r.target] == 1 && r.target == n.opt.Provider {
			for _, other := range located {
				if other.module != r.module && needsUnder(other.target, r.target) {
					if n.nestedReplacements == nil {
						n.nestedReplacements = make(map[int]string)
					}
					n.nestedReplacements[other.line] = other.target
				}
			}
			break
		}
	}
	for _, r := range locals {
		if n.nestedReplacements[r.line] != "" {
			continue
		}
		if targets[r.target] > 1 {
			n.replacementStops[r.line] = "multiple replaced modules name the same target"
			continue
		}
		n.replacements = append(n.replacements, r)
	}
	hasLocal := n.hasLocalReplacement()
	for _, r := range n.mod.Replaces {
		if r.targetVersion == "" {
			continue
		}
		if !hasLocal {
			n.replacementStops[r.line] = "a replace line in the module file"
			continue
		}
		if modulePathsOverlap(r.module, n.mod.Path) || slices.ContainsFunc(locals, func(local needsReplace) bool {
			return targets[local.target] == 1 && modulePathsOverlap(r.module, local.module)
		}) {
			n.replacementStops[r.line] = "a replace to a version names a related module"
		}
	}
	return nil
}

func (n *needsRun) ambiguousWrittenProvider() bool {
	src, code := readSource(n.r.repo, "go.mod")
	if code != "" {
		return false
	}
	manifest, err := modfile.Parse("go.mod", src, goModWrittenVersion)
	if err != nil || manifest.Module == nil {
		return false
	}
	count := 0
	for _, r := range manifest.Replace {
		if r.New.Version == "" && r.Old.Path != manifest.Module.Mod.Path {
			if target, ok := needsCleanPath(r.New.Path); ok && target == n.opt.Provider {
				count++
			}
		}
	}
	return count > 1
}

func (n *needsRun) hasLocalReplacement() bool {
	return slices.ContainsFunc(n.mod.Replaces, func(r needsReplace) bool { return r.targetVersion == "" })
}

func modulePathsOverlap(a, b string) bool {
	return needsUnder(a, b) || needsUnder(b, a)
}

// checkReplacement checks the spelling before normalization. Traversing a
// symlink then stepping back is different from removing both path elements.
func (n *needsRun) checkReplacement(r needsReplace) (needsReplace, string) {
	dir, reason := n.replacementDirectory(r.target)
	r.target = dir
	switch {
	case r.version != "":
		return r, "a local replace has a version on its left side"
	case r.module != n.mod.Path && !slices.Contains(n.mod.Requires, r.module):
		return r, "a local replace has no matching require"
	case reason != "":
		return r, reason
	case dir == "." && r.module != n.mod.Path:
		return r, "a local replace aliases the consumer module directory"
	}
	manifest := n.r.Module(dir)
	if manifest.Dir != dir || manifest.Broken != "" || manifest.Path == "" {
		return r, "a local replace target lacks a readable module file"
	}
	return r, ""
}

func (n *needsRun) replacementDirectory(target string) (string, string) {
	switch {
	case strings.Contains(target, "\\") || (len(target) > 1 && target[1] == ':'):
		return "", "a local replace path uses a backslash or drive letter"
	case path.IsAbs(target):
		return "", "a local replace path is absolute"
	}
	dir := "."
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			if dir == "." {
				return "", "a local replace path leaves the tree"
			}
			dir = path.Dir(dir)
		default:
			dir = path.Join(dir, part)
			info, err := n.r.Stat(dir)
			if err != nil || !info.IsDir() {
				return "", "a local replace target is missing, unreadable or reached through a symlink"
			}
		}
	}
	return dir, ""
}

// replacementRoot returns the innermost admitted target holding dir. Nested
// targets of different replacement directives own separate packages.
func (n *needsRun) replacementRoot(dir string) string {
	root := ""
	for _, r := range n.replacements {
		if len(r.target) > len(root) && needsUnder(dir, r.target) {
			root = r.target
		}
	}
	return root
}

// providerOwns excludes other replacements even when they reside inside the
// selected target. Non-replacement providers retain their ordinary scope.
func (n *needsRun) providerOwns(name string) bool {
	for _, target := range n.nestedReplacements {
		if needsUnder(name, target) {
			return false
		}
	}
	root := n.replacementRoot(name)
	return needsUnder(name, n.opt.Provider) && (root == "" || root == n.opt.Provider)
}

// moduleBoundary finds the next module below the mapped module's own root.
func (n *needsRun) moduleBoundary(root, dir string) string {
	suffix, inside := strings.CutPrefix(dir, root+"/")
	if root == "." {
		suffix, inside = dir, dir != "." && dir != ""
	}
	if !inside {
		return ""
	}
	at := root
	for part := range strings.SplitSeq(suffix, "/") {
		at = path.Join(at, part)
		if _, err := n.r.Stat(path.Join(at, "go.mod")); err == nil {
			return at
		}
	}
	return ""
}

func (n *needsRun) replacedTarget(from NeedsStep, fromDir, raw string, base []NeedsStep, command bool) (needsOutcome, bool) {
	if len(n.replacements) == 0 {
		return "", false
	}
	candidates := make([]needsReplace, 0, len(n.replacements)+1)
	if _, ok := needsSuffix(raw, n.mod.Path); ok {
		candidates = append(candidates, needsReplace{module: n.mod.Path, target: "."})
	}
	for _, r := range n.replacements {
		if _, ok := needsSuffix(raw, r.module); ok {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	stop := func(cause, detail string) (needsOutcome, bool) {
		n.stop(cause, from.File, from.Line, raw, detail)
		return needsStoppedTarget, true
	}
	cfg := n.r.unionConfig(".")
	if n.mod.Ambiguous || (len(n.mod.Requires) != 0 &&
		(cfg.manifest.Go == nil || goversion.Compare("go"+cfg.manifest.Go.Version, "go1.17") < 0)) {
		return stop(NeedsU2Unresolved, "the module configuration may select a different package")
	}
	for _, req := range n.mod.Requires {
		if _, covers := needsSuffix(raw, req); covers && !slices.ContainsFunc(candidates, func(r needsReplace) bool { return r.module == req }) {
			return stop(NeedsU2Unresolved, "a required module overlaps the mapped import")
		}
	}
	for _, excluded := range cfg.manifest.Exclude {
		if _, covers := needsSuffix(raw, excluded.Mod.Path); covers {
			return stop(NeedsU2Unresolved, "an exclude line affects the mapped import")
		}
	}
	var found, nested, missing string
	for _, r := range candidates {
		suffix, _ := needsSuffix(raw, r.module)
		to := path.Join(r.target, suffix)
		if boundary := n.moduleBoundary(r.target, to); boundary != "" {
			if n.replacementRoot(boundary) != boundary && nested == "" {
				nested = boundary
			}
			continue
		}
		if r.target != "." {
			missing = to
		}
		info, err := n.r.Stat(to)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			return stop(NeedsU6Unread, to)
		}
		pkg, code := n.r.PackageState(to, !command)
		switch {
		case code == string(UnknownReadLimit):
			n.limitReached("max_directory_entries")
			return stop(NeedsU7Limit, "max_directory_entries")
		case code != "":
			return stop(NeedsU6Unread, to)
		case !pkg:
			continue
		case found != "":
			return stop(NeedsU2Unresolved, "more than one module contains the mapped package")
		}
		found = to
	}
	if found == "" {
		if nested != "" {
			if missing == "" && !n.provider(nested) {
				return "", false
			}
			return stop(NeedsU3Nested, nested)
		}
		if missing == "" {
			return "", false
		}
		if n.provider(missing) && n.isAbsent(missing) {
			n.markAbsent(missing, from)
			return needsStoppedTarget, true
		}
		return stop(NeedsU2Unresolved, missing)
	}
	if from.Kind == NeedsImport && !n.replacedImportVisible(fromDir, raw) {
		return stop(NeedsU2Unresolved, "an internal package is outside the importer's module path")
	}
	if found == fromDir && !command {
		return needsFollowedTarget, true
	}
	outcome := n.edge(from, raw, found, base)
	if n.opt.Exposure && outcome == needsKeptTarget && from.Kind == NeedsImport && n.consumer(fromDir) {
		if n.exposureImports == nil {
			n.exposureImports = make(map[needsGoExposureImport]struct{})
		}
		n.exposureImports[needsGoExposureImport{file: from.File, directory: found, importPath: raw}] = struct{}{}
	}
	return outcome, true
}

func (n *needsRun) replacedImportVisible(fromDir, raw string) bool {
	padded := "/" + raw + "/"
	parentEnd := strings.LastIndex(padded, "/internal/")
	if parentEnd < 0 {
		return true
	}
	if parentEnd == 0 {
		return false
	}
	importer := path.Join(n.mod.Path, fromDir)
	root := n.replacementRoot(fromDir)
	for _, r := range n.replacements {
		if r.target == root {
			suffix, _ := needsSuffix(fromDir, r.target)
			importer = path.Join(r.module, suffix)
			break
		}
	}
	return needsUnder(importer, padded[1:parentEnd])
}
