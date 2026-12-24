package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// sweep traces every listed commit in process over its modified files only.
// Reading fewer files can add a rename and never hides one, so a pair a full
// tree run names is named here too. It returns the commits to hand the binary.
func sweep(subjects []subject, clones string) ([]string, error) {
	reader, err := lang.New()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var out []string
	for _, s := range subjects {
		dir := filepath.Join(clones, s.Name)
		list, err := commits(dir, s.Commit)
		if err != nil {
			return nil, err
		}
		ext := map[string]string{"go": ".go", "python": ".py"}[s.Language]
		cache := filepath.Join(clones, "lp2-45d-sweep")
		if err := os.MkdirAll(cache, 0o755); err != nil {
			return nil, err
		}
		for _, c := range list {
			saved := filepath.Join(cache, c)
			found, err := os.ReadFile(saved)
			if err != nil {
				listing, err := git(dir, "diff-tree", "-r", "-z", "--no-renames", "--diff-filter=M", c+"^1", c)
				if err != nil {
					return nil, err
				}
				var sides [2][]view.FileResult
				fields := strings.Split(string(listing), "\x00")
				for i := 0; i+1 < len(fields); i += 2 {
					meta, path := strings.Fields(fields[i]), fields[i+1]
					if !strings.HasSuffix(path, ext) || !strings.HasPrefix(meta[1], "100") {
						continue
					}
					for side, rev := range []string{c + "^1", c} {
						src, err := git(dir, "show", rev+":"+path)
						if err != nil {
							return nil, err
						}
						result, err := reader.Extract(context.Background(), lang.File{Path: path, Src: src})
						file := view.FileResult{Path: path, Result: result, Src: src}
						if err != nil {
							file = view.FileResult{Path: path, Err: "unreadable"}
						}
						sides[side] = append(sides[side], file)
					}
				}
				var names bytes.Buffer
				for _, m := range view.TraceRenamedSymbols(sides[0], sides[1]).Renamed {
					names.WriteString(m.From.Identity.Name + "\n")
				}
				found = names.Bytes()
				if err := os.WriteFile(saved, found, 0o644); err != nil {
					return nil, err
				}
			}
			if len(found) > 0 {
				out = append(out, s.Name+" "+c)
			}
		}
	}
	return out, nil
}
