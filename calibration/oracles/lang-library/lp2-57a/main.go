// Command lp2-57a compares `fathom-lang owners` with github.com/hmarr/codeowners
// over the tracked files of the projects in subjects.json.
//
//	GOWORK=off go run . -bin FATHOM_LANG -checkouts DIR
//
// DIR is an empty directory or one this command filled before. It writes
// record.json: a sample of rule lines without owners, probe paths made from
// them, counts and digests. No handle and no email address is written.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hmarr/codeowners"
)

type subject struct {
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
}

type rule struct {
	Line    int    `json:"line"`
	Pattern string `json:"pattern"`
	Owned   bool   `json:"owned"`
}

type probe struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	// Unknown is the command's reason when it does not answer this probe.
	Unknown string `json:"unknown,omitempty"`
}

type counts struct {
	Rules             int `json:"rules"`
	Paths             int `json:"paths"`
	Overridden        int `json:"overridden"`
	NoRule            int `json:"no_rule"`
	Unknown           int `json:"unknown"`
	Disagreements     int `json:"disagreements"`
	ReferenceRejected int `json:"reference_rejected"`
}

type result struct {
	subject
	File string `json:"file"`
	counts
	Unknowns     map[string]int `json:"unknown_reasons"`
	PathDigest   string         `json:"path_digest"`
	AnswerDigest string         `json:"answer_digest"`
	RuleLines    []rule         `json:"rules"`
	Probes       []probe        `json:"probes"`
}

type answer struct {
	Path, Status, Reason string
	Line                 int
	Owners               []struct{ Kind, Handle string }
}

// reference reads a file one line at a time, so that a line the library
// refuses is counted and left out instead of failing the whole file.
func reference(content string) (rules codeowners.Ruleset, rejected int) {
	for i, line := range strings.Split(content, "\n") {
		parsed, err := codeowners.ParseFile(strings.NewReader(line))
		if err != nil {
			rejected++
			continue
		}
		for _, r := range parsed {
			r.LineNumber = i + 1
			rules = append(rules, r)
		}
	}
	return rules, rejected
}

// match returns the winning rule and how many rules match.
func match(rules codeowners.Ruleset, name string) (winner *codeowners.Rule, matches int) {
	for i := len(rules) - 1; i >= 0; i-- {
		ok, err := rules[i].Match(name)
		if err != nil {
			log.Fatalf("reference line %d: %v", rules[i].LineNumber, err)
		}
		if ok {
			if winner == nil {
				winner = &rules[i]
			}
			matches++
		}
	}
	return winner, matches
}

func git(dir string, args ...string) []byte {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		log.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

// ruleLines is every line of the file that holds a pattern, without its owners.
func ruleLines(content string) []rule {
	var out []rule
	for i, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		out = append(out, rule{Line: i + 1, Pattern: fields[0], Owned: len(fields) > 1 && !strings.HasPrefix(fields[1], "#")})
	}
	return out
}

func rebuilt(rules []rule) string {
	var lines []string
	for _, r := range rules {
		for len(lines) < r.Line-1 {
			lines = append(lines, "")
		}
		line := r.Pattern
		if r.Owned {
			line += " @o"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// sampled keeps the record small: up to sampleSize rule lines of each kind,
// with a wildcard and without, evenly spaced over the file.
func sampled(rules []rule) []rule {
	var kinds [2][]rule
	for _, r := range rules {
		k := 0
		if strings.ContainsAny(r.Pattern, "*?") {
			k = 1
		}
		kinds[k] = append(kinds[k], r)
	}
	var out []rule
	for _, kind := range kinds {
		n := min(len(kind), sampleSize)
		for i := range n {
			out = append(out, kind[i*len(kind)/n])
		}
	}
	slices.SortFunc(out, func(a, b rule) int { return a.Line - b.Line })
	return out
}

const sampleSize = 40

// probePaths makes one path from each pattern, in one of five shapes: the
// named path, under it, deeper under it, below another directory, and with a
// longer name.
func probePaths(rules []rule) []string {
	fill := strings.NewReplacer("**", "d/e", "*", "s", "?", "q")
	var out []string
	for i, r := range rules {
		base := strings.Trim(fill.Replace(r.Pattern), "/")
		name := []string{base, base + "/f", base + "/g/f", "p/" + base, base + "x"}[i%5]
		if path.Clean(name) == name && name != "." && !strings.HasPrefix(name, "..") && !strings.ContainsAny(name, "[]\\!#") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out
}

// owners runs the command on a tree that holds only the CODEOWNERS file.
func owners(bin, location, content string, names []string) map[string]answer {
	root, err := os.MkdirTemp("", "owners")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(root)
	file := filepath.Join(root, location)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		log.Fatal(err)
	}
	out := map[string]answer{}
	for batch := range slices.Chunk(names, 1000) {
		cmd := exec.Command(bin, append([]string{"owners", "-root", root, "--"}, batch...)...)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		var exit *exec.ExitError
		if err := cmd.Run(); err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			log.Fatal(err)
		}
		var doc struct{ Paths []answer }
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			log.Fatal(err)
		}
		for _, a := range doc.Paths {
			out[a.Path] = a
		}
	}
	return out
}

// same reports whether a definite answer agrees with the reference rule.
func same(a answer, want *codeowners.Rule) bool {
	if want == nil {
		return a.Status == "no-rule" && a.Line == 0
	}
	if a.Line != want.LineNumber || len(a.Owners) != len(want.Owners) {
		return false
	}
	for i, o := range want.Owners {
		if o.Type == codeowners.EmailOwner {
			if a.Owners[i].Kind != "email" {
				return false
			}
		} else if a.Owners[i].Handle != "@"+o.Value {
			return false
		}
	}
	return (a.Status == "owned") == (len(want.Owners) > 0) && a.Status != "no-rule"
}

func digest(lines []string) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(strings.Join(lines, "\n"))))
}

func checkout(dir string, s subject) {
	if _, err := os.Stat(dir); err != nil {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Fatal(err)
		}
		git(dir, "init", "-q")
		git(dir, "remote", "add", "origin", "https://github.com/"+s.Repository+".git")
		git(dir, "fetch", "-q", "--depth=1", "--filter=blob:none", "origin", s.Revision)
	}
}

func run(bin, dir string, s subject) result {
	checkout(dir, s)
	var names []string
	tracked := map[string]bool{}
	for _, entry := range strings.Split(string(git(dir, "ls-tree", "-r", "-z", s.Revision)), "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		if ok && strings.Fields(meta)[1] == "blob" {
			names = append(names, name)
			tracked[name] = true
		}
	}
	slices.Sort(names)
	location := ""
	for _, l := range []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"} {
		if tracked[l] {
			location = l
			break
		}
	}
	if location == "" {
		log.Fatalf("%s: no CODEOWNERS", s.Repository)
	}
	content := string(git(dir, "show", s.Revision+":"+location))
	r := result{subject: s, File: location, Unknowns: map[string]int{}}
	rules, rejected := reference(content)
	r.Rules, r.Paths, r.ReferenceRejected = len(rules), len(names), rejected
	got := owners(bin, location, content, names)
	var lines []string
	for _, name := range names {
		a, ok := got[name]
		if !ok {
			log.Fatalf("%s: no answer for %s", s.Repository, name)
		}
		want, matches := match(rules, name)
		if matches > 1 {
			r.Overridden++
		}
		if want == nil {
			r.NoRule++
		}
		lines = append(lines, fmt.Sprintf("%s\t%s\t%d", name, a.Status, a.Line))
		if a.Status == "unknown" {
			r.Unknown++
			r.Unknowns[a.Reason]++
		} else if !same(a, want) {
			r.Disagreements++
			log.Printf("%s: %s: %s line %d, reference %+v", s.Repository, name, a.Status, a.Line, want != nil && want.LineNumber > 0)
			if want != nil {
				log.Printf("  reference line %d pattern %s", want.LineNumber, want.RawPattern())
			}
		}
	}
	r.PathDigest, r.AnswerDigest = digest(names), digest(lines)
	r.RuleLines = sampled(ruleLines(content))
	probeRules, _ := reference(rebuilt(r.RuleLines))
	probes := probePaths(r.RuleLines)
	answered := owners(bin, location, rebuilt(r.RuleLines), probes)
	for _, name := range probes {
		p := probe{Path: name, Unknown: answered[name].Reason}
		if want, _ := match(probeRules, name); want != nil {
			p.Line = want.LineNumber
		}
		r.Probes = append(r.Probes, p)
	}
	return r
}

func main() {
	bin := flag.String("bin", "", "fathom-lang binary")
	checkouts := flag.String("checkouts", "", "directory for the clones")
	flag.Parse()
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		log.Fatal(err)
	}
	record := struct {
		Reference string `json:"reference"`
		counts
		Subjects []result `json:"subjects"`
	}{Reference: "github.com/hmarr/codeowners v1.2.1"}
	for _, s := range subjects {
		r := run(*bin, filepath.Join(*checkouts, path.Base(s.Repository)), s)
		record.Subjects = append(record.Subjects, r)
		record.Rules += r.Rules
		record.Paths += r.Paths
		record.Overridden += r.Overridden
		record.NoRule += r.NoRule
		record.Unknown += r.Unknown
		record.Disagreements += r.Disagreements
		record.ReferenceRejected += r.ReferenceRejected
		fmt.Printf("%s %+v %v probes=%d\n", s.Repository, r.counts, r.Unknowns, len(r.Probes))
	}
	out, err := json.Marshal(record)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("record.json", append(out, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}
