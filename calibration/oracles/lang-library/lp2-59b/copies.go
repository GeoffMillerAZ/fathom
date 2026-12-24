//go:build ignore

// copies makes the renamed and the deleted copies of one subject in memory. A file is extracted once
// for each content, so a copy costs the changed file, the call key read and the join. Build it from
// the module root:
//
//	go build -o TOOLS/copies ./calibration/oracles/lang-library/lp2-59b/copies.go
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"log"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const renames, deletions = 100, 5

var (
	cache  sync.Map
	reader *lang.Reader
)

type cacheKey struct {
	path string
	sum  [32]byte
}

func join(files fstest.MapFS) (view.TreeResult, view.EnvJoinResult) {
	// ReadEnvTree renames a suffixed Dockerfile, so the content and the new name key the cache.
	opts := view.TreeOptions{Timeout: 10 * time.Minute, Read: func(ctx context.Context, f lang.File) (*lang.Result, error) {
		key := cacheKey{f.Path, sha256.Sum256(f.Src)}
		if got, ok := cache.Load(key); ok {
			return got.(*lang.Result), nil
		}
		result, err := reader.Extract(ctx, f)
		if err != nil {
			return &result, err
		}
		cache.Store(key, &result)
		return &result, nil
	}}
	tree := view.ReadEnvTree(context.Background(), files, opts)
	opts.Read = nil
	reads, err := view.ReadCallKeys(context.Background(), files, "env", opts)
	if err != nil {
		log.Fatal(err)
	}
	return tree, view.JoinEnvKeys(tree, reads)
}

// vouched lists, by kind, the files a definite answer rests on. "site" holds every writer or every
// reader of a matched key. "set" declares a ConfigMap or Secret an envFrom writer names. "build" is a
// Compose build beside a Kubernetes writer whose image the tree builds.
func vouched(tree view.TreeResult, got view.EnvJoinResult) map[string][]string {
	out := map[string]map[string]bool{"site": {}, "set": {}, "build": {}}
	sets := map[string]bool{}
	built := false
	for _, key := range got.Keys {
		for _, w := range key.Writers {
			built = built || w.ImageBuilt && w.Slot != "compose-environment" && w.Slot != "dockerfile-env"
			if w.Object != "" && key.Outcome == view.EnvKeyMatched {
				sets[w.Object] = true
			}
		}
		if key.Outcome != view.EnvKeyMatched {
			continue
		}
		writers, readers := map[string]bool{}, map[string]bool{}
		for _, w := range key.Writers {
			writers[w.Path] = true
		}
		for _, r := range key.Readers {
			readers[r.Path] = true
		}
		for _, side := range []map[string]bool{writers, readers} {
			if len(side) == 1 {
				maps.Copy(out["site"], side)
			}
		}
	}
	for _, file := range tree.Files {
		kinds, names := map[string]string{}, map[string]string{}
		for _, fact := range file.Result.Facts {
			switch {
			case fact.Key == "k8s.object.kind":
				kinds[fact.Entity] = fact.Value
			case fact.Key == "k8s.object.name":
				names[fact.Entity] = fact.Value
			case built && strings.HasPrefix(fact.Key, "compose.build."):
				out["build"][file.Path] = true
			}
		}
		for entity, kind := range kinds {
			if (kind == "ConfigMap" || kind == "Secret") && sets[names[entity]] {
				out["set"][file.Path] = true
			}
		}
	}
	lists := map[string][]string{}
	for kind, names := range out {
		lists[kind] = slices.Sorted(maps.Keys(names))
	}
	return lists
}

// answer is what a join says apart from the sites in one file: the outcome, reasons, other sites and
// their image state of every key, and the other gaps.
func answer(r view.EnvJoinResult, without string) string {
	var keys []any
	for _, key := range r.Keys {
		writers := slices.DeleteFunc(slices.Clone(key.Writers), func(w view.EnvWriter) bool { return w.Path == without })
		readers := slices.DeleteFunc(slices.Clone(key.Readers), func(s view.CallKeySite) bool { return s.Path == without })
		if len(writers)+len(readers) != 0 {
			keys = append(keys, []any{key.Key, key.Outcome, key.Reasons, writers, readers})
		}
	}
	gaps := slices.DeleteFunc(slices.Clone(r.Gaps), func(g view.EnvGap) bool { return g.Path == without })
	data, err := json.Marshal([]any{keys, gaps})
	if err != nil {
		log.Fatal(err)
	}
	return string(data)
}

func unreadSets(r view.EnvJoinResult, without string) int {
	n := 0
	for _, g := range r.Gaps {
		if g.Path != without && g.Reason == "set-unread" {
			n++
		}
	}
	return n
}

// spread takes every step-th item of a sorted list, so a second run takes the same ones.
func spread[T any](items []T, n int) []T {
	step := max(1, len(items)/n)
	var out []T
	for i := 0; i < len(items) && len(out) < n; i += step {
		out = append(out, items[i])
	}
	return out
}

func main() {
	root := os.DirFS(os.Args[1])
	files := fstest.MapFS{}
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		if !d.Type().IsRegular() {
			files[name] = &fstest.MapFile{Mode: fs.ModeIrregular}
			return nil
		}
		data, err := fs.ReadFile(root, name)
		files[name] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	if reader, err = lang.New(); err != nil {
		log.Fatal(err)
	}
	tree, base := join(files)
	var matched []view.EnvKey
	for _, key := range base.Keys {
		if key.Outcome == view.EnvKeyMatched {
			matched = append(matched, key)
		}
	}

	done, stayed, unmatched := 0, 0, 0
	for _, key := range spread(matched, renames) {
		renamed := key.Key + "_RENAMED"
		word := regexp.MustCompile(`\b` + regexp.QuoteMeta(key.Key) + `\b`)
		changed := maps.Clone(files)
		sites := slices.Clone(key.Readers)
		slices.SortFunc(sites, func(a, b view.CallKeySite) int { return b.Range.StartByte - a.Range.StartByte })
		for _, site := range sites {
			src := changed[site.Path].Data
			a, b := site.Range.StartByte, site.Range.EndByte
			out := append(slices.Clone(src[:a]), word.ReplaceAll(src[a:b], []byte(renamed))...)
			changed[site.Path] = &fstest.MapFile{Data: append(out, src[b:]...)}
		}
		done++
		got := map[string]string{}
		_, after := join(changed)
		for _, k := range after.Keys {
			got[k.Key] = k.Outcome
		}
		if got[renamed] == view.EnvKeyMatched || got[key.Key] == view.EnvKeyMatched {
			stayed++
		}
		if got[renamed] == view.EnvKeyReadUnmatched {
			unmatched++
		}
	}

	deleted := map[string]any{}
	for kind, inputs := range vouched(tree, base) {
		chosen, silent := spread(inputs, deletions), []string{}
		for _, name := range chosen {
			changed := maps.Clone(files)
			delete(changed, name)
			_, after := join(changed)
			// A lost set must add an unknown. Another answer is not enough.
			if answer(after, name) == answer(base, name) || kind == "set" && unreadSets(after, name) <= unreadSets(base, name) {
				silent = append(silent, name)
			}
		}
		deleted[kind] = map[string]any{"inputs": len(inputs), "deleted": len(chosen), "silent": silent}
	}
	err = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"rename": map[string]int{"copies": done, "stayed_matched": stayed, "read_unmatched": unmatched},
		"delete": deleted,
	})
	if err != nil {
		log.Fatal(err)
	}
}
