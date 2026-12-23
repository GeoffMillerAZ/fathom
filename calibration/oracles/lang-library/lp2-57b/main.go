// The lp2-57b oracle compares `fathom-lang ignored` with git check-ignore over
// pinned public projects. Each project is rebuilt as a tree of empty files with
// its own .gitignore files, plus one probe path per shape of each pattern. Run
// it here: go run . -bin <fathom-lang> -work <temporary directory>. A finished
// project is kept in the work directory and not run again.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type subject struct {
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
}

type counts struct {
	Paths         int `json:"paths"`
	Probes        int `json:"probes"`
	Ignored       int `json:"ignored"`
	Negated       int `json:"negated"`
	Deciding      int `json:"deciding_patterns"`
	Nested        int `json:"nested_ignore_files"`
	Unknown       int `json:"unknown"`
	Disagreements int `json:"disagreements"`
}

type result struct {
	subject
	counts
	Reasons map[string]int `json:"unknown_reasons"`
}

type answer struct {
	Path, Status, File, Reason string
	Line                       int
}

func git(dir, stdin string, args ...string) []byte {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	cmd.Stdin, cmd.Stderr = strings.NewReader(stdin), os.Stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (args[len(args)-1] != "--no-index" || !errors.As(err, &exit) || exit.ExitCode() != 1) {
		log.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

var class = regexp.MustCompile(`\[[!^]?(.)[^]]*\]`)

// probes makes paths a line might decide: the named one, under it, below
// another directory and with a longer name.
func probes(dir, line string) []string {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return nil
	}
	name := strings.Trim(strings.TrimPrefix(line, "!"), "/")
	name = strings.NewReplacer("**", "d/e", "*", "s", "?", "q", `\`, "").Replace(class.ReplaceAllString(name, "$1"))
	var out []string
	for _, shape := range []string{name, name + "/f", "p/" + name, name + "x"} {
		p := path.Join(dir, shape)
		if name != "" && fs.ValidPath(p) && !strings.HasPrefix(p, ":") && !slices.Contains(strings.Split(p, "/"), ".git") {
			out = append(out, p)
		}
	}
	return out
}

// create makes an empty file at name unless something is there or above it in
// the way, and reports whether the name is a path of the tree.
func create(root, name string, folded map[string]string) bool {
	parts := strings.Split(name, "/")
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		if first, ok := folded[strings.ToLower(prefix)]; ok && first != prefix {
			return false // the file system here may fold case
		}
		folded[strings.ToLower(prefix)] = prefix
		info, err := os.Lstat(filepath.Join(root, prefix))
		switch {
		case err != nil && i < len(parts)-1:
			if os.Mkdir(filepath.Join(root, prefix), 0o755) != nil {
				return false
			}
		case err != nil:
			return os.WriteFile(filepath.Join(root, prefix), nil, 0o644) == nil
		case i < len(parts)-1 && !info.IsDir():
			return false
		}
	}
	return true
}

func run(bin, work string, s subject) result {
	clone := filepath.Join(work, path.Base(s.Repository)+".git")
	if _, err := os.Stat(clone); err != nil {
		if err := os.MkdirAll(clone, 0o755); err != nil {
			log.Fatal(err)
		}
		git(clone, "", "init", "-q", "--bare")
		git(clone, "", "remote", "add", "origin", "https://github.com/"+s.Repository+".git")
		git(clone, "", "fetch", "-q", "--depth=1", "--filter=blob:none", "origin", s.Revision)
	}
	root, err := os.MkdirTemp(work, "tree")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(root)
	r := result{subject: s, Reasons: map[string]int{}}
	folded := map[string]string{}
	var names, lines []string
	for _, entry := range strings.Split(string(git(clone, "", "ls-tree", "-r", "-z", s.Revision)), "\x00") {
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok || strings.HasPrefix(name, ":") {
			continue
		}
		mode := strings.Fields(meta)[0]
		if !create(root, name, folded) {
			continue
		}
		full := filepath.Join(root, name)
		switch {
		case mode == "120000" || mode == "160000": // a link, or a submodule's empty directory
			if err := os.Remove(full); err != nil {
				log.Fatal(err)
			}
			if mode == "120000" {
				err = os.Symlink("elsewhere", full)
			} else {
				err = os.Mkdir(full, 0o755)
			}
			if err != nil {
				log.Fatal(err)
			}
		case path.Base(name) == ".gitignore":
			content := git(clone, "", "cat-file", "blob", strings.Fields(meta)[2])
			if err := os.WriteFile(full, content, 0o644); err != nil {
				log.Fatal(err)
			}
			dir := path.Dir(name)
			if dir != "." {
				r.Nested++
			}
			for _, line := range strings.Split(string(content), "\n") {
				lines = append(lines, probes(dir, line)...)
			}
		}
		names = append(names, name)
	}
	slices.Sort(lines)
	for _, p := range slices.Compact(lines) {
		if !slices.Contains(names, p) && create(root, p, folded) {
			names = append(names, p)
			r.Probes++
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	r.Paths = len(names)

	git(root, "", "init", "-q")
	if err := os.RemoveAll(filepath.Join(root, ".git", "info", "exclude")); err != nil {
		log.Fatal(err)
	}
	fields := strings.Split(string(git(root, strings.Join(names, "\x00")+"\x00", "-c", "core.excludesFile="+os.DevNull,
		"-c", "core.ignorecase=false", "-c", "core.precomposeunicode=false", "check-ignore", "-z", "--stdin", "-v", "-n", "--no-index")), "\x00")
	if len(fields) != 4*len(names)+1 {
		log.Fatalf("%s: %d fields for %d paths", s.Repository, len(fields), len(names))
	}
	got := map[string]answer{}
	for batch := range slices.Chunk(names, 1000) {
		cmd := exec.Command(bin, append([]string{"ignored", "-root", root, "--"}, batch...)...)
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
			got[a.Path] = a
		}
	}
	deciding := map[string]bool{}
	for i, name := range names {
		source, line, pattern := fields[4*i], fields[4*i+1], fields[4*i+2]
		status := "ignored"
		if source == "" || strings.HasPrefix(pattern, "!") {
			status = "not-ignored"
		}
		n, _ := strconv.Atoi(line)
		if source != "" {
			deciding[source+":"+line] = true
		}
		switch {
		case status == "ignored":
			r.Ignored++
		case source != "":
			r.Negated++
		}
		a, ok := got[name]
		switch {
		case !ok:
			log.Fatalf("%s: no answer for %s", s.Repository, name)
		case a.Status == "unknown":
			r.Unknown++
			r.Reasons[a.Reason]++
		case a.Status != status || a.File != source || a.Line != n:
			if r.Disagreements++; r.Disagreements <= 10 {
				log.Printf("%s: %s: %s %s:%d, git %s %s:%d", s.Repository, name, a.Status, a.File, a.Line, status, source, n)
			}
		}
	}
	r.Deciding = len(deciding)
	return r
}

func main() {
	bin := flag.String("bin", "", "fathom-lang binary")
	work := flag.String("work", "", "temporary directory for the clones and trees")
	only := flag.Int("only", 0, "run the first N projects and write no record")
	flag.Parse()
	data, err := os.ReadFile("subjects.json")
	if err != nil {
		log.Fatal(err)
	}
	var subjects []subject
	if err := json.Unmarshal(data, &subjects); err != nil {
		log.Fatal(err)
	}
	if *only > 0 {
		subjects = subjects[:*only]
	}
	record := struct {
		Reference string `json:"reference"`
		counts
		Subjects []result `json:"subjects"`
	}{Reference: strings.TrimSpace(string(git(".", "", "version")))}
	for _, s := range subjects {
		var r result
		saved := filepath.Join(*work, path.Base(s.Repository)+".json")
		if data, err := os.ReadFile(saved); err != nil || json.Unmarshal(data, &r) != nil || r.subject != s {
			r = run(*bin, *work, s)
			data, err := json.Marshal(r)
			if err != nil {
				log.Fatal(err)
			}
			if err := os.WriteFile(saved, data, 0o644); err != nil {
				log.Fatal(err)
			}
		}
		fmt.Printf("%s %+v %v\n", s.Repository, r.counts, r.Reasons)
		record.Subjects = append(record.Subjects, r)
		record.Paths += r.Paths
		record.Probes += r.Probes
		record.Ignored += r.Ignored
		record.Negated += r.Negated
		record.Deciding += r.Deciding
		record.Nested += r.Nested
		record.Unknown += r.Unknown
		record.Disagreements += r.Disagreements
	}
	if *only > 0 {
		return
	}
	out, err := json.MarshalIndent(record, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("record.json", append(out, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}
