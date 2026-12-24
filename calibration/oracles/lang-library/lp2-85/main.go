// Command lp2-85 seeds structural errors into workflows and records what
// actionlint says of each. It mutates every node of every seed, takes mutants
// in the order of the digest of their name, and keeps the first -n that
// actionlint rejects with a syntax-check error. With -check it also records
// whether fathom-lang check reads the mutant not clean. Without -check it writes
// each seed once and each mutant as one splice of its seed. With -audit it mutates
// nothing and records both verdicts on each file as it is, named by its path
// below the -audit folder. Run actionlint 1.7.12.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type mutant struct {
	Name   string `json:"name"`
	Fathom *bool  `json:"fathom_not_clean,omitempty"`

	key    string
	source []byte
}

func scalar(tag, v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
}

func replacements() map[string]*yaml.Node {
	word := func() *yaml.Node { return scalar("!!str", "zz") }
	return map[string]*yaml.Node{
		"null": scalar("!!null", ""), "empty": scalar("!!str", ""), "word": word(),
		"nolist": {Kind: yaml.SequenceNode}, "nomap": {Kind: yaml.MappingNode},
		"list": {Kind: yaml.SequenceNode, Content: []*yaml.Node{word()}},
		"map":  {Kind: yaml.MappingNode, Content: []*yaml.Node{word(), word()}},
	}
}

// splice is a mutant written as one change of its seed: Delete bytes at At are
// replaced by Insert.
type splice struct {
	Name   string `json:"name"`
	At     int    `json:"at"`
	Delete int    `json:"delete"`
	Insert string `json:"insert"`
}

func spliceOf(name string, base, src []byte) splice {
	at, end := 0, 0
	for at < min(len(base), len(src)) && base[at] == src[at] {
		at++
	}
	for end < min(len(base), len(src))-at && base[len(base)-1-end] == src[len(src)-1-end] {
		end++
	}
	return splice{name, at, len(base) - at - end, string(src[at : len(src)-end])}
}

// writeCases writes one seed and one case per line.
func writeCases(bases map[string]string, kept []*mutant) error {
	head, err := json.Marshal(bases)
	if err != nil {
		return err
	}
	lines := make([]string, len(kept))
	for i, m := range kept {
		seed, _, _ := strings.Cut(m.Name, "/")
		line, err := json.Marshal(spliceOf(m.Name, []byte(bases[seed]), m.source))
		if err != nil {
			return err
		}
		lines[i] = string(line)
	}
	_, err = fmt.Printf("{\"seeds\":%s,\n\"cases\":[\n%s\n]}\n", head, strings.Join(lines, ",\n"))
	return err
}

// mutate calls emit once per single change of the tree under n, and leaves the
// tree as it was.
func mutate(n *yaml.Node, path string, emit func(string)) {
	saved := n.Content
	change := func(name string, content []*yaml.Node) {
		n.Content = content
		emit(path + "/" + name)
		n.Content = saved
	}
	if n.Kind == yaml.MappingNode {
		change("add", append(slices.Clone(saved), scalar("!!str", "zz-seeded"), scalar("!!str", "zz")))
	}
	for i, child := range saved {
		if n.Kind == yaml.MappingNode {
			if i%2 == 0 {
				continue
			}
			at := fmt.Sprint(i / 2)
			change(at+"/delete", slices.Delete(slices.Clone(saved), i-1, i+1))
			change(at+"/repeat", append(slices.Clone(saved), saved[i-1], child))
			renamed := slices.Clone(saved)
			renamed[i-1] = scalar("!!str", saved[i-1].Value+"x")
			change(at+"/rename", renamed)
		}
		if n.Kind != yaml.DocumentNode {
			for name, value := range replacements() {
				replaced := slices.Clone(saved)
				replaced[i] = value
				change(fmt.Sprintf("%d/%s", i, name), replaced)
			}
		}
		mutate(child, fmt.Sprintf("%s/%d", path, i), emit)
	}
}

// syntaxErrors returns the messages of actionlint's syntax-check errors.
func syntaxErrors(bin string, src []byte) ([]string, error) {
	cmd := exec.Command(bin, "-shellcheck=", "-pyflakes=", "-format", "{{json .}}", "-")
	cmd.Stdin = strings.NewReader(string(src))
	cmd.Dir = os.TempDir()
	out, err := cmd.Output()
	var found []struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	}
	if jerr := json.Unmarshal(out, &found); jerr != nil {
		return nil, fmt.Errorf("actionlint: %v %w", err, jerr)
	}
	var messages []string
	for _, f := range found {
		if f.Kind == "syntax-check" {
			messages = append(messages, f.Message)
		}
	}
	return messages, nil
}

// rejected reports whether actionlint names a syntax-check error.
func rejected(bin string, src []byte) (bool, error) {
	messages, err := syntaxErrors(bin, src)
	return len(messages) > 0, err
}

// audited is both verdicts on one unchanged workflow. NewKeyErrors counts the
// syntax errors on the queue and cache-mode keys, which actionlint does not know
// yet.
type audited struct {
	Name         string `json:"name"`
	SHA256       string `json:"sha256"`
	Errors       int    `json:"actionlint_syntax_errors"`
	NewKeyErrors int    `json:"of_which_new_keys"`
	Clean        bool   `json:"check_clean"`
}

// audit writes one line per file.
func audit(actionlint, check, root string, files []string) error {
	lines := make([]string, len(files))
	accepted, newOnly, alarms := 0, 0, 0
	for i, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		messages, err := syntaxErrors(actionlint, src)
		if err != nil {
			return err
		}
		bad, err := notClean(check, src)
		if err != nil {
			return err
		}
		a := audited{filepath.ToSlash(name), fmt.Sprintf("%x", sha256.Sum256(src)), len(messages), 0, !bad}
		for _, message := range messages {
			if strings.HasPrefix(message, `unexpected key "queue" `) || strings.HasPrefix(message, `unexpected key "cache-mode" `) {
				a.NewKeyErrors++
			}
		}
		switch {
		case a.Errors == 0:
			accepted++
		case a.Errors == a.NewKeyErrors:
			newOnly++
		}
		if bad && a.Errors == a.NewKeyErrors {
			alarms++
		}
		line, err := json.Marshal(a)
		if err != nil {
			return err
		}
		lines[i] = string(line)
	}
	fmt.Fprintf(os.Stderr, "workflows %d accepted %d new-keys-only %d false-alarms %d\n", len(files), accepted, newOnly, alarms)
	_, err := fmt.Printf("[\n%s\n]\n", strings.Join(lines, ",\n"))
	return err
}

// notClean asks fathom-lang check about one workflow.
func notClean(bin string, src []byte) (bool, error) {
	root, err := os.MkdirTemp("", "lp2-85-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, "m.yml"), src, 0o644); err != nil {
		return false, err
	}
	out, err := exec.Command(bin, "check", "-root", root, ".github/workflows/m.yml").Output()
	if err != nil {
		return false, err
	}
	var got struct {
		Files []struct {
			Clean bool `json:"clean"`
		} `json:"files"`
	}
	if err := json.Unmarshal(out, &got); err != nil || len(got.Files) != 1 {
		return false, fmt.Errorf("check output: %v", err)
	}
	return !got.Files[0].Clean, nil
}

func run() error {
	actionlint := flag.String("actionlint", "actionlint", "actionlint binary")
	check := flag.String("check", "", "fathom-lang binary; records its verdicts and omits sources")
	n := flag.Int("n", 500, "rejected mutants to keep")
	root := flag.String("audit", "", "folder that holds the files; records verdicts on them unchanged")
	flag.Parse()
	if *root != "" {
		return audit(*actionlint, *check, *root, flag.Args())
	}
	// Two passes: name every mutant, then write out only the first ones in
	// digest order, far more than -n needs.
	var docs []*yaml.Node
	var names []string
	var all []*mutant
	bases := map[string]string{}
	for _, file := range flag.Args() {
		src, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		doc := &yaml.Node{}
		if err := yaml.Unmarshal(src, doc); err != nil {
			return err
		}
		// A seed whose rewritten form is already refused seeds nothing.
		out, err := yaml.Marshal(doc)
		if err != nil {
			return err
		}
		if bad, err := rejected(*actionlint, out); err != nil {
			return err
		} else if bad {
			continue
		}
		name := filepath.Base(file)
		if *check != "" {
			name = fmt.Sprint(len(docs))
		}
		docs, names = append(docs, doc), append(names, name)
		bases[name] = string(out)
		mutate(doc, name, func(id string) {
			all = append(all, &mutant{Name: id, key: fmt.Sprintf("%x", sha256.Sum256([]byte(id)))})
		})
	}
	candidates := len(all)
	slices.SortFunc(all, func(a, b *mutant) int { return strings.Compare(a.key, b.key) })
	all = all[:min(len(all), 8**n)]
	wanted := map[string]*mutant{}
	for _, m := range all {
		wanted[m.Name] = m
	}
	for i, doc := range docs {
		mutate(doc, names[i], func(id string) {
			if m := wanted[id]; m != nil {
				m.source, _ = yaml.Marshal(doc)
			}
		})
	}
	var kept []*mutant
	tried := 0
	for _, m := range all {
		if len(kept) == *n {
			break
		}
		tried++
		bad, err := rejected(*actionlint, m.source)
		if err != nil {
			return err
		}
		if !bad {
			continue
		}
		if *check != "" {
			found, err := notClean(*check, m.source)
			if err != nil {
				return err
			}
			m.Fathom = &found
		}
		kept = append(kept, m)
	}
	slices.SortFunc(kept, func(a, b *mutant) int { return strings.Compare(a.Name, b.Name) })
	found := 0
	for _, m := range kept {
		if m.Fathom != nil && *m.Fathom {
			found++
		}
	}
	fmt.Fprintf(os.Stderr, "seeds %d candidates %d tried %d rejected %d not-clean %d\n", len(docs), candidates, tried, len(kept), found)
	if *check == "" {
		return writeCases(bases, kept)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	return enc.Encode(kept)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "lp2-85:", err)
		os.Exit(1)
	}
}
