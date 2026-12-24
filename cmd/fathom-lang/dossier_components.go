package main

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// dossierComponents reads the files a component may be declared in, lists the
// components and accounts for the section. It reports whether a kind is partial.
func dossierComponents(ctx context.Context, repo *os.Root, files []change.DossierFile) (change.DossierInput, bool, error) {
	in := change.DossierInput{Name: "components", Schema: "dossier", Skipped: map[string]string{}, NotApplicable: map[string]bool{}}
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return in, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}

	var manifests []string
	var listed []change.ComponentFile
	gap := func(name, reason string) {
		listed = append(listed, change.ComponentFile{FileResult: view.FileResult{Path: name, Err: reason}})
	}
	for _, f := range files {
		base, ext := path.Base(f.Path), path.Ext(f.Path)
		relevant := ext == ".go" || ext == ".yaml" || ext == ".yml" || base == "package.json" || base == "Cargo.toml" || base == "go.mod"
		switch {
		case f.Skip == "submodule" || f.Skip == "unreadable":
			gap(f.Path, change.ComponentFolderUnread)
		case f.Skip == "empty-directory":
		case !relevant:
			in.NotApplicable[f.Path] = true
		case f.Skip != "":
			gap(f.Path, f.Skip)
		case f.Withheld:
			gap(f.Path, "path-withheld")
		case ext == ".go":
			src, err := budget.readFile(repo, f.Path)
			if err != nil || ctx.Err() != nil {
				in.Skipped[f.Path] = "unreadable"
				gap(f.Path, "unreadable")
				continue
			}
			listed = append(listed, change.ComponentFile{FileResult: view.FileResult{Path: f.Path}, Source: src})
		default:
			manifests = append(manifests, f.Path)
		}
	}
	slices.Sort(manifests)
	results, _, _ := readTreeFilesFrom(ctx, repo, manifests, nil, limits, memory)
	for _, r := range results {
		if reason := r.Result.Skipped; r.Err != "" {
			in.Skipped[r.Path] = r.Err
		} else if reason == lang.SkipUnclassified {
			in.NotApplicable[r.Path] = true
		} else if reason != "" {
			in.Skipped[r.Path] = reason
		}
		listed = append(listed, change.ComponentFile{FileResult: r})
	}

	list := change.ListComponents(listed)
	partial := false
	for i := range list.Kinds {
		partial = partial || list.Kinds[i].Partial
		// A withheld path keeps its kind partial and is not written.
		list.Kinds[i].Unread = slices.DeleteFunc(list.Kinds[i].Unread, func(p string) bool { return export.SafePath(p) == "" })
	}
	if partial {
		ground(&in, coverage.CodeIncomplete)
	}
	in.Report, err = json.Marshal(list)
	return in, partial, err
}
