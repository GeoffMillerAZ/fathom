package main

import (
	"context"
	"maps"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// keyCandidate reports whether at, window and outline read the file at p again: a plain YAML file for its key
// paths, a .toml file for its tables.
func keyCandidate(p string, r lang.Result) bool {
	return view.PlainYAMLCandidate(p, r) || view.TOMLTableCandidate(p, r)
}

// yamlKeyRead is the second read of a keyCandidate: the result to show in place of the first, or nil to keep
// that one, and the reason there are no key paths or tables.
type yamlKeyRead struct {
	result *lang.Result
	lines  int
	reason string
}

// yamlKeysDerive puts the key paths or tables, or the refusal as a note, on a window read.
func yamlKeysDerive(ctx context.Context) func(string, []byte, *windowRead) {
	return func(shown string, src []byte, read *windowRead) {
		if view.TOMLTableCandidate(shown, *read.Result) {
			got, _ := view.TOMLTables(ctx, *read.Result, src)
			read.Result = &got
			return
		}
		if !view.PlainYAMLCandidate(shown, *read.Result) {
			return
		}
		got, reason := view.PlainYAML(ctx, *read.Result, src)
		if reason != "" {
			got.Notes = []string{reason}
		}
		read.Result = &got
	}
}

// readYAMLKeys reads each path again on window's read path, which holds the bytes where they are parsed: in the
// supervised child unless inProcess. A path that cannot be read again reads yaml-unread.
func readYAMLKeys(ctx context.Context, cfg readConfig, rootAbs string, memory uint64, inProcess bool, first map[string]lang.Result) (map[string]yamlKeyRead, error) {
	out := map[string]yamlKeyRead{}
	paths := slices.Sorted(maps.Keys(first))
	if len(paths) == 0 {
		return out, nil
	}
	cfg.yamlKeys = true
	var files []windowEntry
	var err error
	if tree := supervise.OverlayTree(ctx); tree != nil {
		files, _, err = windowOverlay(ctx, cfg, tree, rootAbs, memory, inProcess, paths)
	} else if inProcess {
		files, _, err = windowInProcess(ctx, cfg, rootAbs, paths)
	} else {
		files, _, err = windowSupervised(ctx, cfg, rootAbs, memory, paths)
	}
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		out[f.Path] = keyRead(f, first[f.Path])
	}
	return out, nil
}

// keyRead is what the second read f says of the file first read as before.
func keyRead(f windowEntry, before lang.Result) yamlKeyRead {
	isTOML := view.TOMLTableCandidate(f.Path, before)
	if f.Result != nil && f.Result.Result != nil {
		got := *f.Result.Result
		switch {
		case isTOML && got.Skipped == "":
			k := yamlKeyRead{result: &got, lines: f.Result.Lines}
			for _, n := range got.Notes {
				if n == view.TOMLRefused || n == view.TOMLUnread {
					k.reason = n
				}
			}
			return k
		case got.Skipped == "":
			return yamlKeyRead{result: &got, lines: f.Result.Lines}
		case view.PlainYAMLCandidate(f.Path, got) && len(got.Notes) == 1:
			return yamlKeyRead{reason: got.Notes[0]}
		}
	}
	if isTOML {
		got := view.TOMLTablesRefused(before, view.TOMLUnread)
		return yamlKeyRead{result: &got, reason: view.TOMLUnread}
	}
	return yamlKeyRead{reason: view.YAMLUnread}
}
