// Command lp2-46e grades `fathom-lang links -family helm-values` against
// `helm template`. It changes one declared leaf of a chart's values.yaml at a
// time, to a value of the same type, and records which template files render
// differently. A native pair is such a leaf and file. A second reading also
// asks whether a claimed pair changes under the defaults with every boolean
// leaf named enabled set to true.
//
//	go run . -tool PATH -helm PATH -subjects subjects.json -root DIR > record.json
//
// DIR holds one checkout per subject, in a directory named after it. The
// hand-written chart of pkg/lang/view/testdata/helm-values is the subject of
// fixture.json, and its record there is render.json. The
// record holds names and counts, never a value.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type subject struct {
	Subject    string `json:"subject"`
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
	Chart      string `json:"chart"`
}

type result struct {
	Subject        string   `json:"subject"`
	Renders        bool     `json:"renders"`
	Unstable       []string `json:"unstable_files"`
	Leaves         int      `json:"leaves"`
	NullLeaves     int      `json:"null_leaves"`
	FailedLeaves   int      `json:"leaves_that_fail_to_render"`
	Native         int      `json:"native"`
	Claimed        int      `json:"native_claimed"`
	UnknownOnly    int      `json:"native_unknown_only"`
	ClaimedPairs   int      `json:"claimed_pairs"`
	ClaimedChanged int      `json:"claimed_pairs_that_change"`
	EnabledRenders bool     `json:"renders_with_all_enabled"`
	ChangedEither  int      `json:"claimed_pairs_that_change_either"`
	Missed         []string `json:"missed_pairs"`
	// What a test needs to grade the current reader: the files and leaves
	// compared, and for each file the leaves, by index, that change it.
	Files         []string         `json:"files"`
	Tested        []string         `json:"leaves_compared"`
	Changes       map[string][]int `json:"changes"`
	ChangesOnOnly map[string][]int `json:"changes_only_with_all_enabled"`
}

type leaf struct {
	path  []string
	value any
}

func main() {
	tool := flag.String("tool", "fathom-lang", "tool under grade")
	helm := flag.String("helm", "helm", "helm binary")
	list := flag.String("subjects", "subjects.json", "subject list")
	root := flag.String("root", "", "directory of checkouts")
	flag.Parse()
	var subjects []subject
	raw, err := os.ReadFile(*list)
	check(err)
	check(json.Unmarshal(raw, &subjects))
	out := []result{}
	for _, s := range subjects {
		out = append(out, run(*tool, *helm, filepath.Join(*root, s.Subject, s.Chart), s.Subject))
	}
	// One line for each chart.
	enc := json.NewEncoder(os.Stdout)
	fmt.Println("[")
	for i, res := range out {
		if i > 0 {
			fmt.Println(",")
		}
		check(enc.Encode(res))
	}
	fmt.Println("]")
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// render maps each template file of the chart to what it renders.
func render(helm, dir string, extra ...string) (map[string]string, error) {
	out, err := exec.Command(helm, append([]string{"template", "release", dir}, extra...)...).Output()
	if err != nil {
		return nil, err
	}
	files := map[string][]string{}
	name := ""
	for _, doc := range strings.Split("\n"+string(out), "\n---\n") {
		if rest, ok := strings.CutPrefix(strings.TrimLeft(doc, "\n"), "# Source: "); ok {
			head, body, _ := strings.Cut(rest, "\n")
			_, name, _ = strings.Cut(head, "/")
			doc = body
		}
		files[name] = append(files[name], strings.TrimSpace(doc))
	}
	joined := map[string]string{}
	for name, docs := range files {
		if strings.HasPrefix(name, "templates/") {
			slices.Sort(docs)
			joined[name] = strings.Join(docs, "\n---\n")
		}
	}
	return joined, nil
}

func leaves(prefix []string, v any, out *[]leaf) {
	if m, ok := v.(map[string]any); ok && len(m) > 0 {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			leaves(append(slices.Clip(prefix), k), m[k], out)
		}
		return
	}
	*out = append(*out, leaf{prefix, v})
}

// changed is another value of the same type, or false for a null.
func changed(v any) (any, bool) {
	switch x := v.(type) {
	case bool:
		return !x, true
	case int:
		return x + 1, true
	case float64:
		return x + 1, true
	case string:
		return x + "x", true
	case []any:
		if len(x) == 0 {
			return []any{"x"}, true
		}
		return append(slices.Clone(x), x[len(x)-1]), true
	case map[string]any:
		return map[string]any{"oracle": "x"}, true
	}
	return nil, false
}

// set writes value at path, making the maps on the way.
func set(m map[string]any, path []string, value any) {
	for _, k := range path[:len(path)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	m[path[len(path)-1]] = value
}

// tmpFile writes one values override and returns its name.
func tmpFile(values map[string]any) string {
	raw, err := yaml.Marshal(values)
	check(err)
	f, err := os.CreateTemp("", "lp2-46e-*.yaml")
	check(err)
	_, err = f.Write(raw)
	check(err)
	check(f.Close())
	return f.Name()
}

type claim struct {
	keys    []string
	unknown bool
}

func claims(tool, dir string) map[string]*claim {
	out, err := exec.Command(tool, "links", "-root", dir, "-family", "helm-values").Output()
	if len(out) == 0 {
		check(err)
	}
	var report struct {
		Links []struct {
			From, To       *struct{ Path, Key string }
			Status, Reason string
		}
	}
	check(json.Unmarshal(out, &report))
	files := map[string]*claim{}
	for _, l := range report.Links {
		c := files[l.From.Path]
		if c == nil {
			c = &claim{}
			files[l.From.Path] = c
		}
		switch {
		case l.Status != "unknown":
			c.keys = append(c.keys, l.To.Key)
		case l.Reason != "key-not-declared":
			c.unknown = true
		}
	}
	return files
}

func (c *claim) covers(key string) bool {
	return c != nil && slices.ContainsFunc(c.keys, func(k string) bool { return key == k || strings.HasPrefix(key, k+".") })
}

// templates lists the files of a chart that can render a document.
func templates(dir string) []string {
	var out []string
	check(filepath.WalkDir(filepath.Join(dir, "templates"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		name := filepath.ToSlash(rel)
		if ext := path.Ext(name); (ext == ".yaml" || ext == ".yml") && !strings.HasPrefix(path.Base(name), "_") {
			out = append(out, name)
		}
		return err
	}))
	return out
}

func run(tool, helm, dir, name string) result {
	res := result{Subject: name, Unstable: []string{}, Missed: []string{}, Files: []string{}, Tested: []string{}, Changes: map[string][]int{}, ChangesOnOnly: map[string][]int{}}
	base, err := render(helm, dir)
	if err != nil {
		return res
	}
	res.Renders = true
	again, err := render(helm, dir)
	check(err)
	files := templates(dir)
	files = slices.DeleteFunc(files, func(f string) bool {
		if base[f] == again[f] {
			return false
		}
		res.Unstable = append(res.Unstable, f)
		return true
	})
	res.Files = files
	raw, err := os.ReadFile(filepath.Join(dir, "values.yaml"))
	check(err)
	var values map[string]any
	check(yaml.Unmarshal(raw, &values))
	var all []leaf
	leaves(nil, values, &all)
	res.Leaves = len(all)
	byFile := claims(tool, dir)
	on := map[string]any{}
	for _, l := range all {
		if _, ok := l.value.(bool); ok && l.path[len(l.path)-1] == "enabled" {
			set(on, l.path, true)
		}
	}
	onFile := tmpFile(on)
	defer os.Remove(onFile)
	onBase, err := render(helm, dir, "-f", onFile)
	res.EnabledRenders = err == nil
	for _, l := range all {
		next, ok := changed(l.value)
		if !ok {
			res.NullLeaves++
			continue
		}
		override := map[string]any{}
		set(override, l.path, next)
		tmp := tmpFile(override)
		got, err := render(helm, dir, "-f", tmp)
		check(os.Remove(tmp))
		if err != nil {
			res.FailedLeaves++
			continue
		}
		dotted := strings.Join(l.path, ".")
		// The same change over the enabled defaults. A boolean flips from
		// what it is there.
		var onGot map[string]string
		if res.EnabledRenders {
			value := l.value
			if b, ok := value.(bool); ok {
				value = b || l.path[len(l.path)-1] == "enabled"
			}
			onNext, _ := changed(value)
			both := map[string]any{}
			for _, e := range all {
				if _, ok := e.value.(bool); ok && e.path[len(e.path)-1] == "enabled" {
					set(both, e.path, true)
				}
			}
			set(both, l.path, onNext)
			tmp := tmpFile(both)
			onGot, err = render(helm, dir, "-f", tmp)
			check(os.Remove(tmp))
			if err != nil {
				onGot = nil
			}
		}
		index := len(res.Tested)
		res.Tested = append(res.Tested, dotted)
		for _, f := range files {
			c := byFile[f]
			differs := got[f] != base[f]
			claimed := c.covers("values." + dotted)
			pair := f + " " + dotted
			if claimed {
				res.ClaimedPairs++
				if differs {
					res.ClaimedChanged++
				}
				if differs || onGot != nil && onGot[f] != onBase[f] {
					res.ChangedEither++
				}
			}
			if !differs {
				if onGot != nil && onGot[f] != onBase[f] {
					res.ChangesOnOnly[f] = append(res.ChangesOnOnly[f], index)
				}
				continue
			}
			res.Native++
			res.Changes[f] = append(res.Changes[f], index)
			switch {
			case claimed:
				res.Claimed++
			case c != nil && c.unknown:
				res.UnknownOnly++
			default:
				res.Missed = append(res.Missed, pair)
			}
		}
	}
	return res
}
