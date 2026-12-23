// Command lp2-60c grades the Godot scene reader of pkg/lang/deps against
// ResourceLoader.get_dependencies in headless Godot 4.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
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
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type file struct {
	Path    string   `json:"p"`
	Entries [][3]any `json:"e"` // line, written path, uid
	Native  []string `json:"n"`
}

type subject struct {
	Repo     string            `json:"repo"`
	Rev      string            `json:"rev"`
	Projects []string          `json:"projects"`
	Present  []string          `json:"present"`
	Claims   map[string]string `json:"claims"` // claiming file to uid
	Files    []file            `json:"files"`
}

var (
	anyUID    = regexp.MustCompile(`uid://[a-z0-9]+`)
	entryLine = regexp.MustCompile(`^\[ext_resource .*\]\s*$`)
	pathAttr  = regexp.MustCompile(` path="([^"\\]*)"`)
	uidAttr   = regexp.MustCompile(`[ \[]uid="(uid://[^"]*)"`)
	uidLine   = regexp.MustCompile(`(?m)^uid="(uid://[^"]*)"`)
)

func main() {
	godot := flag.String("godot", "", "Godot 4 executable")
	repos := flag.String("repos", "", "folder of checkouts, one per NAME in -subjects")
	work := flag.String("work", "", "scratch folder")
	names := flag.String("subjects", "", "comma-separated OWNER/NAME")
	out := flag.String("out", "", "record to write")
	flag.Parse()
	script, err := filepath.Abs("calibration/oracles/lang-library/lp2-60c/oracle.gd")
	check(err)
	var record []subject
	for _, repo := range strings.Split(*names, ",") {
		record = append(record, read(repo, filepath.Join(*repos, path.Base(repo)), *work, *godot, script))
	}
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, s := range record {
		line, err := json.Marshal(s)
		check(err)
		if i > 0 {
			b.WriteString(",\n")
		}
		b.Write(bytes.ReplaceAll(line, []byte(`{"p":`), []byte("\n{\"p\":")))
	}
	b.WriteString("\n]\n")
	check(os.WriteFile(*out, pack(b.Bytes()), 0o644))
}

// pack keeps the record small. Only the equality of two uids is read, so each
// becomes a counter in order of first use. The gzip header holds no time.
func pack(record []byte) []byte {
	ids := map[string]string{}
	record = anyUID.ReplaceAllFunc(record, func(uid []byte) []byte {
		if ids[string(uid)] == "" {
			ids[string(uid)] = fmt.Sprintf("uid://%d", len(ids))
		}
		return []byte(ids[string(uid)])
	})
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	check(err)
	_, err = z.Write(record)
	check(err)
	check(z.Close())
	return b.Bytes()
}

func read(repo, dir, work, godot, script string) subject {
	rev, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	check(err)
	s := subject{Repo: repo, Rev: strings.TrimSpace(string(rev)), Claims: map[string]string{}}
	// Godot writes into a project it imports, so it gets its own copy.
	imported := filepath.Join(work, path.Base(repo))
	if _, err := os.Stat(imported); err != nil {
		check(exec.Command("git", "clone", "-q", "--no-local", dir, imported).Run())
	}
	tree := os.DirFS(dir)
	var all []string
	check(fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if err == nil && d.Type().IsRegular() {
			all = append(all, p)
		}
		return err
	}))
	claims := map[string][]string{} // uid to claiming files
	var inputs []deps.Input
	for _, p := range all {
		var uid, owner string
		ext := path.Ext(p)
		switch ext {
		case ".uid", ".import", ".tscn", ".tres":
			src, err := fs.ReadFile(tree, p)
			check(err)
			head, _, _ := strings.Cut(string(src), "\n")
			switch ext {
			case ".uid":
				uid, owner = strings.TrimSpace(head), strings.TrimSuffix(p, ext)
			case ".import":
				if m := uidLine.FindStringSubmatch(string(src)); m != nil {
					uid, owner = m[1], strings.TrimSuffix(p, ext)
				}
			default:
				inputs = append(inputs, deps.Input{Path: p})
				if m := uidAttr.FindStringSubmatch(head); m != nil {
					uid, owner = m[1], p
				}
			}
		}
		if uid != "" {
			claims[uid] = append(claims[uid], owner)
		}
		if path.Base(p) == "project.godot" {
			s.Projects = append(s.Projects, path.Dir(p))
		}
	}
	native := map[string][]string{}
	for i, project := range s.Projects {
		at := filepath.Join(imported, project)
		// One result per project, so a rerun on the same -work folder resumes.
		result := filepath.Join(work, fmt.Sprintf("%s-%d.json", path.Base(repo), i))
		for try := 0; try < 3; try++ {
			if _, err := os.Stat(result); err == nil {
				break
			}
			for _, args := range [][]string{{"--import"}, {"--script", script, "--", result}} {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				err := exec.CommandContext(ctx, godot, append([]string{"--headless", "--path", at}, args...)...).Run()
				cancel()
				if err != nil {
					log.Printf("%s project %d: godot %s: %v", repo, i, args[0], err)
				}
			}
		}
		raw, err := os.ReadFile(result)
		check(err)
		var got map[string][]string
		check(json.Unmarshal(raw, &got))
		for name, targets := range got {
			key := path.Join(project, name)
			native[key] = []string{}
			for _, target := range targets {
				if rel, ok := strings.CutPrefix(target, "res://"); ok {
					target = path.Join(project, rel)
				}
				native[key] = append(native[key], target)
			}
		}
		log.Printf("%s project %d/%d: %d files", repo, i+1, len(s.Projects), len(got))
	}
	present := map[string]bool{}
	for _, in := range inputs {
		want, ok := native[in.Path]
		src, err := fs.ReadFile(tree, in.Path)
		check(err)
		f := file{Path: in.Path, Entries: [][3]any{}, Native: want}
		for i, line := range strings.Split(string(src), "\n") {
			if !entryLine.MatchString(line) {
				continue
			}
			var written, uid string
			if m := pathAttr.FindStringSubmatch(line); m != nil {
				written = m[1]
			}
			if m := uidAttr.FindStringSubmatch(line); m != nil {
				uid = m[1]
				for _, owner := range claims[uid] {
					s.Claims[owner] = uid
				}
			}
			f.Entries = append(f.Entries, [3]any{i + 1, written, uid})
		}
		if ok && (len(f.Entries) > 0 || len(want) > 0) {
			s.Files = append(s.Files, f)
		}
	}
	// The tree files the reader names are all the record needs to hold.
	reader, err := deps.New(deps.TrustUnmeasured("godot"))
	check(err)
	got, err := reader.ReadFiles(context.Background(), tree, inputs)
	check(err)
	// Grade the reading of the real tree; the test replays the record.
	var definite, unknown, wrong, absent, unexplained, graded, natives, scripts int
	for _, f := range got {
		for _, e := range f.Edges {
			present[e.To] = true
		}
		want, ok := native[f.Path]
		if !ok {
			continue
		}
		graded++
		natives += len(want)
		definite += len(f.Edges)
		unknown += len(f.Unknowns)
		named := map[string]bool{}
		for _, e := range f.Edges {
			named[e.To] = true
			if !slices.Contains(want, e.To) {
				wrong++
				log.Printf("wrong %s:%d %s", f.Path, e.Line, e.To)
			}
		}
		missed := 0
		for _, target := range want {
			if ext := path.Ext(target); ext == ".gd" || ext == ".cs" {
				scripts++
			}
			if !named[target] {
				missed++
			}
		}
		absent += missed
		if missed > len(f.Unknowns) {
			unexplained += missed - len(f.Unknowns)
			log.Printf("absent %s: %d, unknowns %d", f.Path, missed, len(f.Unknowns))
		}
	}
	codes := map[string]int{}
	for _, f := range got {
		if _, ok := native[f.Path]; ok {
			for _, u := range f.Unknowns {
				codes[string(u.Code)]++
			}
		}
	}
	log.Printf("%s %s: files=%d native=%d scripts=%d definite=%d unknown=%d %v wrong=%d absent=%d unexplained=%d", repo, s.Rev, graded, natives, scripts, definite, unknown, codes, wrong, absent, unexplained)
	for p := range present {
		s.Present = append(s.Present, p)
	}
	slices.Sort(s.Present)
	return s
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
