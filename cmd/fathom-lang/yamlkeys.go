package main

import (
	"context"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// yamlKeyRead is the second read of a plain YAML file: its key paths, or the reason there are none.
type yamlKeyRead struct {
	result lang.Result
	lines  int
	reason string
}

// yamlKeysDerive puts the key paths, or the refusal as a note, on a window read.
func yamlKeysDerive(ctx context.Context) func(string, []byte, *windowRead) {
	return func(shown string, src []byte, read *windowRead) {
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
func readYAMLKeys(ctx context.Context, cfg readConfig, rootAbs string, memory uint64, inProcess bool, paths []string) (map[string]yamlKeyRead, error) {
	out := map[string]yamlKeyRead{}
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
		k := yamlKeyRead{reason: view.YAMLUnread}
		if f.Result != nil && f.Result.Result != nil {
			got := *f.Result.Result
			switch {
			case got.Skipped == "":
				k = yamlKeyRead{result: got, lines: f.Result.Lines}
			case view.PlainYAMLCandidate(f.Path, got) && len(got.Notes) == 1:
				k.reason = got.Notes[0]
			}
		}
		out[f.Path] = k
	}
	return out, nil
}
