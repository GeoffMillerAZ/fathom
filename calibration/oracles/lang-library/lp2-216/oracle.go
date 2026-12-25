//go:build ignore

// The LP2-216 oracle: over single-key edits of a chart's values.yaml, every
// template whose `helm template` output changes must be named by
// `fathom-lang review`, or the key must read unknown.
//
// go run oracle.go -helm HELM -lang FATHOM_LANG -out DIR CHART...
//
// The rule: the leaf keys of values.yaml in sorted order, ten per chart at
// even steps. A key whose edit helm refuses is replaced by the next one. Both
// sides are written by the same encoder, so only the key differs. A template
// that differs between two renders of the old side is not compared.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type result struct {
	Chart, Key, Unknown           string
	Changed, Named, Missed, Noise []string
	Refused                       int
}

func main() {
	helm := flag.String("helm", "helm", "helm binary")
	lang := flag.String("lang", "fathom-lang", "fathom-lang binary")
	out := flag.String("out", "", "scratch directory, one saved result per case")
	flag.Parse()
	for _, chart := range flag.Args() {
		measure(*helm, *lang, *out, chart)
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func leaves(prefix []string, v any, out *[][]string) {
	if m, ok := v.(map[string]any); ok && len(m) > 0 {
		for k, child := range m {
			leaves(append(slices.Clip(prefix), k), child, out)
		}
		return
	}
	*out = append(*out, prefix)
}

func edit(v any) any {
	switch x := v.(type) {
	case bool:
		return !x
	case int:
		return x + 1
	case float64:
		return x + 1
	case string:
		return x + "x"
	case []any:
		return append(slices.Clone(x), "lp216")
	case map[string]any:
		return map[string]any{"lp216": "x"}
	}
	return "x"
}

func copyChart(from, to string, values []byte) {
	must(os.RemoveAll(to))
	must(os.CopyFS(to, os.DirFS(from)))
	must(os.WriteFile(filepath.Join(to, "values.yaml"), values, 0o644))
}

// render is the output of each template, or false where helm refuses.
func render(helm, chart string) (map[string]string, bool) {
	got, err := exec.Command(helm, "template", "rel", chart).Output()
	if err != nil {
		return nil, false
	}
	docs := map[string][]string{}
	for _, doc := range strings.Split("\n"+string(got), "\n---\n") {
		if rest, ok := strings.CutPrefix(strings.TrimLeft(doc, "\n"), "# Source: "); ok {
			source, body, _ := strings.Cut(rest, "\n")
			_, name, _ := strings.Cut(source, "/")
			docs[name] = append(docs[name], strings.TrimRight(body, "\n"))
		}
	}
	joined := map[string]string{}
	for name, all := range docs {
		slices.Sort(all)
		joined[name] = strings.Join(all, "\n---\n")
	}
	return joined, true
}

func differ(a, b map[string]string) []string {
	out := []string{}
	for name, body := range a {
		if other, ok := b[name]; !ok || other != body {
			out = append(out, name)
		}
	}
	for name := range b {
		if _, ok := a[name]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func set(doc map[string]any, key []string) {
	for _, k := range key[:len(key)-1] {
		doc = doc[k].(map[string]any)
	}
	doc[key[len(key)-1]] = edit(doc[key[len(key)-1]])
}

func measure(helm, lang, out, chart string) {
	src, err := os.ReadFile(filepath.Join(chart, "values.yaml"))
	must(err)
	decode := func() map[string]any {
		var doc map[string]any
		must(yaml.Unmarshal(src, &doc))
		return doc
	}
	encode := func(doc map[string]any) []byte {
		b, err := yaml.Marshal(doc)
		must(err)
		return b
	}
	var keys [][]string
	leaves(nil, decode(), &keys)
	slices.SortFunc(keys, func(a, b []string) int { return strings.Compare(strings.Join(a, "."), strings.Join(b, ".")) })
	name := filepath.Base(chart)
	work := filepath.Join(out, "work", name)
	oldDir, newDir := filepath.Join(work, "old"), filepath.Join(work, "new")
	copyChart(chart, oldDir, encode(decode()))
	first, ok := render(helm, oldDir)
	second, ok2 := render(helm, oldDir)
	if !ok || !ok2 {
		panic("helm refuses the old side of " + name)
	}
	noise := differ(first, second)
	used := map[int]bool{}
	for i := range 10 {
		at := i * len(keys) / 10
		saved := filepath.Join(out, fmt.Sprintf("%s-%02d.json", name, i))
		if b, err := os.ReadFile(saved); err == nil {
			var r result
			must(json.Unmarshal(b, &r))
			fmt.Println(string(b))
			for k, key := range keys {
				used[k] = used[k] || strings.Join(key, ".") == r.Key
			}
			continue
		}
		r := result{Chart: name, Noise: noise, Named: []string{}, Missed: []string{}}
		var next map[string]string
		for ; ; at = (at + 1) % len(keys) {
			if used[at] {
				continue
			}
			used[at] = true
			doc := decode()
			set(doc, keys[at])
			copyChart(chart, newDir, encode(doc))
			if next, ok = render(helm, newDir); ok {
				break
			}
			r.Refused++
		}
		r.Key = strings.Join(keys[at], ".")
		r.Changed = slices.DeleteFunc(differ(first, next), func(n string) bool { return slices.Contains(noise, n) })
		got, _ := exec.Command(lang, "review", oldDir, newDir).Output()
		var report struct {
			Settings []struct {
				Key, Unknown string
				Readers      []struct{ Path string }
			}
		}
		must(json.Unmarshal(got, &report))
		if len(report.Settings) == 0 {
			panic("no settings row for " + name + " " + r.Key)
		}
		for _, row := range report.Settings {
			r.Unknown += row.Unknown
			for _, reader := range row.Readers {
				if !slices.Contains(r.Named, reader.Path) {
					r.Named = append(r.Named, reader.Path)
				}
			}
		}
		for _, n := range r.Changed {
			if !slices.Contains(r.Named, n) {
				r.Missed = append(r.Missed, n)
			}
		}
		b, err := json.Marshal(r)
		must(err)
		must(os.WriteFile(saved, b, fs.FileMode(0o644)))
		fmt.Println(string(b))
	}
}
