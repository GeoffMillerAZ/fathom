// Command lp2-72b reads the fact delta on the IDL surface of recorded commits
// against protoc descriptors and oasdiff. README.md states the rules.
// Tier: provisional.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"gopkg.in/yaml.v3"
)

type project struct {
	// Pin stands first: a commit id after a name with "api" reads as a key to the secret scan.
	Pin, Name, Format string
	Paths, Roots      []string
	Quota             int
	Proto2            bool
}

var projects = []project{
	{"a0515b76877ff1298b0f430198043705a216541d", "grpc/grpc-proto", "protobuf", []string{"*.proto"}, []string{""}, 60, false},
	{"0373fe874d44dc914aff4d7e9bc1e064d4a10a50", "open-telemetry/opentelemetry-proto", "protobuf", []string{"*.proto"}, []string{""}, 60, false},
	{"13ddbfdd06c1d987be9e07c2820150f6500b5655", "temporalio/api", "protobuf", []string{"*.proto"}, []string{""}, 60, false},
	{"53f74ec4ed5e9398c6cf5d46bf1ce9f604a59d13", "googleapis/googleapis", "protobuf", []string{"*.proto"}, []string{""}, 60, false},
	{"c1b42f79d157aa900be5cbb0c1023f1479962aa7", "apache/mesos", "protobuf", []string{"*.proto"}, []string{"include", "src"}, 60, true},
	{"6cc797943f40f32335364426128b7ba38379091c", "apache/kudu", "protobuf", []string{"*.proto"}, []string{"src"}, 60, true},
	{"969698b2f8d0d511d3ed208a3868d0772d4f5df6", "github/rest-api-description", "openapi", []string{"descriptions/api.github.com/api.github.com.json"}, nil, 15, false},
	{"62d7cac5fbb5ed2cc44ebe113812ed4b490a18a4", "openai/openai-openapi", "openapi", []string{"openapi.yaml"}, nil, 60, false},
	{"b86338da04a040247a07f46100a86dcfb3875909", "ory/kratos", "openapi", []string{"spec/api.json"}, nil, 60, false},
	{"4174065ffb052799890f7480f5360a877a67ffc1", "ory/hydra", "openapi", []string{"spec/api.json"}, nil, 60, false},
	{"59dc45d1027ff33546093a6448b28a53d719544b", "qdrant/qdrant", "openapi", []string{"docs/redoc/master/openapi.json"}, nil, 60, false},
	{"f8fc52c04da30d6a4862554adf53178bdba72402", "kubernetes/kubernetes", "openapi", []string{"api/openapi-spec/v3/*.json"}, nil, 60, false},
	// Added for the last reading, pinned before its run.
	{"e460b7c8eacfbc42b2e66590c75aba57dd925d5a", "grpc/grpc", "protobuf", []string{"src/proto/*.proto"}, []string{""}, 60, false},
	{"a3e114330c3a24cf88118553ce9d4c69b7c0b67c", "twilio/twilio-oai", "openapi", []string{"spec/json/*.json"}, nil, 60, false},
}

const perCommit = 5

type unit struct {
	Project, Commit, Path, Old, New string
}

type outcome struct {
	unit
	LeftOut string
	verdict
	Changes int // native changes
}

var (
	work, protoc, oasdiff, fathom string
	trees                         = map[string]map[string]string{} // commit -> path -> blob
)

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func run(dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("%s: %w: %.300s", filepath.Base(name), err, errs.String())
	}
	return out.Bytes(), nil
}

func repoDir(p string) string { return filepath.Join(work, "repos", strings.ReplaceAll(p, "/", "_")) }

func git(p string, args ...string) ([]byte, error) { return run(repoDir(p), "git", args...) }

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func clone(p project) {
	done := filepath.Join(repoDir(p.Name), "done")
	if _, err := os.Stat(done); err == nil {
		return
	}
	os.RemoveAll(repoDir(p.Name))
	os.MkdirAll(repoDir(p.Name), 0o755)
	must(git(p.Name, "init", "-q", "--bare"))
	must(git(p.Name, "remote", "add", "origin", "https://github.com/"+p.Name))
	must(git(p.Name, "fetch", "-q", "--no-tags", "--filter=blob:none", "origin", p.Pin))
	os.WriteFile(done, nil, 0o644)
}

// prefetch gets blobs in batches, so that no read fetches one at a time.
func prefetch(p string, ids []string) {
	slices.Sort(ids)
	for chunk := range slices.Chunk(slices.Compact(ids), 500) {
		must(git(p, append([]string{"-c", "fetch.negotiationAlgorithm=noop", "fetch", "-q", "--no-tags",
			"--no-write-fetch-head", "--filter=blob:none", "origin"}, chunk...)...))
	}
}

func candidates(p project, extra ...string) []string {
	args := append([]string{"log", "--no-merges", "--format=%H"}, extra...)
	ids := strings.Fields(string(must(git(p.Name, append(append(args, p.Pin, "--"), p.Paths...)...))))
	slices.SortFunc(ids, func(a, b string) int { return cmp.Compare(digest(a), digest(b)) })
	return ids
}

func modified(p project, commit string) []unit {
	args := append([]string{"diff-tree", "--no-renames", "--no-commit-id", "-r", "-z", "--diff-filter=M", commit, "--"}, p.Paths...)
	parts := strings.Split(string(must(git(p.Name, args...))), "\x00")
	out := []unit{}
	for i := 0; i+1 < len(parts); i += 2 {
		meta := strings.Fields(parts[i])
		if meta[2] != meta[3] {
			out = append(out, unit{p.Name, commit, parts[i+1], meta[2], meta[3]})
		}
	}
	slices.SortFunc(out, func(a, b unit) int { return cmp.Compare(digest(a.Path), digest(b.Path)) })
	return out[:min(len(out), perCommit)]
}

func choose(p project) []unit {
	strata := [][]string{candidates(p)}
	if p.Proto2 {
		ids := []string{}
		raw := must(git(p.Name, append([]string{"log", "--no-merges", "--raw", "--no-abbrev", "--no-renames", "--format=", p.Pin, "--"}, p.Paths...)...))
		for _, line := range strings.Split(string(raw), "\n") {
			if f := strings.Fields(line); len(f) > 4 {
				for _, id := range f[2:4] {
					if strings.Trim(id, "0") != "" {
						ids = append(ids, id)
					}
				}
			}
		}
		prefetch(p.Name, ids)
		strata = append(strata, candidates(p, "-G^[[:space:]]*required[[:space:]]"))
	}
	out, taken := []unit{}, map[string]bool{}
	for _, stratum := range strata {
		n := 0
		for _, commit := range stratum {
			if n == p.Quota {
				break
			}
			if files := modified(p, commit); len(files) > 0 && !taken[commit] {
				taken[commit] = true
				out = append(out, files...)
				n++
			}
		}
	}
	return out
}

func tree(p, commit string) map[string]string {
	if t := trees[commit]; t != nil {
		return t
	}
	t := map[string]string{}
	for _, entry := range strings.Split(string(must(git(p, "ls-tree", "-r", "-z", commit))), "\x00") {
		if meta, name, ok := strings.Cut(entry, "\t"); ok {
			t[name] = strings.Fields(meta)[2]
		}
	}
	if len(trees) > 4 {
		clear(trees)
	}
	trees[commit] = t
	return t
}

func write(name string, b []byte) {
	os.MkdirAll(filepath.Dir(name), 0o755)
	if err := os.WriteFile(name, b, 0o644); err != nil {
		panic(err)
	}
}

var imports = regexp.MustCompile(`(?m)^\s*import\s+(?:public\s+|weak\s+|option\s+)?"([^"]+)"`)

// descriptor builds the file's descriptor at one commit.
func descriptor(p project, commit, file string, src []byte) (*descriptorpb.FileDescriptorProto, error) {
	stage := filepath.Join(work, "stage")
	os.RemoveAll(stage)
	files := tree(p.Name, commit)
	roots := slices.Clone(p.Roots)
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		roots = append(roots, dir)
	}
	protoDirs := map[string]bool{}
	for name := range files {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if path.Base(dir) == "proto" {
				protoDirs[dir] = true
			}
		}
	}
	roots = append(roots, slices.Sorted(maps.Keys(protoDirs))...)
	name := file
	for _, r := range p.Roots {
		if rest, ok := strings.CutPrefix(file, r+"/"); r != "" && ok {
			name = rest
			break
		}
	}
	write(filepath.Join(stage, name), src)
	include := filepath.Join(filepath.Dir(filepath.Dir(protoc)), "include")
	seen := map[string]bool{name: true}
	todo := [][]byte{src}
	for len(todo) > 0 {
		next := todo[0]
		todo = todo[1:]
		for _, m := range imports.FindAllSubmatch(next, -1) {
			want := string(m[1])
			if seen[want] || !filepath.IsLocal(want) {
				continue
			}
			seen[want] = true
			if _, err := os.Stat(filepath.Join(include, want)); err == nil {
				continue
			}
			for _, r := range roots {
				if id := files[path.Join(r, want)]; id != "" {
					b := must(git(p.Name, "cat-file", "blob", id))
					write(filepath.Join(stage, want), b)
					todo = append(todo, b)
					break
				}
			}
		}
	}
	out := filepath.Join(work, "set.pb")
	if _, err := run(stage, protoc, "-I", stage, "-I", include, "--descriptor_set_out="+out, name); err != nil {
		if strings.Contains(err.Error(), "File not found") || strings.Contains(err.Error(), "was not found") {
			return nil, errors.New("imports do not resolve")
		}
		return nil, errors.New("protoc refused")
	}
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(must(os.ReadFile(out)), &set); err != nil {
		return nil, err
	}
	for _, f := range set.File {
		if f.GetName() == name {
			return f, nil
		}
	}
	return nil, errors.New("no descriptor")
}

// plain turns decoded YAML into what JSON can hold. Where refs is set, a
// reference to a schema is written as the title "#Name".
func plain(v any, refs bool) any {
	switch x := v.(type) {
	case map[any]any:
		m := map[string]any{}
		for k, child := range x {
			m[fmt.Sprint(k)] = child
		}
		return plain(m, refs)
	case map[string]any:
		m := map[string]any{}
		for k, child := range x {
			m[k] = plain(child, refs)
		}
		if ref, ok := m["$ref"].(string); ok && refs && strings.HasPrefix(ref, "#/components/schemas/") {
			delete(m, "$ref")
			m["title"] = "#" + ref[strings.LastIndex(ref, "/")+1:]
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, child := range x {
			out[i] = plain(child, refs)
		}
		return out
	}
	return v
}

func spec(src []byte, out string) (map[string]any, error) {
	var raw any
	if err := yaml.Unmarshal(src, &raw); err != nil {
		return nil, errors.New("not YAML")
	}
	doc, ok := plain(raw, false).(map[string]any)
	if !ok || doc["openapi"] == nil {
		return nil, errors.New("not OpenAPI 3")
	}
	if schemas, ok := at(doc, "components", "schemas").(map[string]any); ok {
		for name, s := range schemas {
			schemas[name] = plain(s, true)
		}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	write(out, b)
	return doc, nil
}

func native(p project, u unit, old, next []byte) ([]change, error) {
	if p.Format == "protobuf" {
		parent := strings.TrimSpace(string(must(git(p.Name, "rev-parse", u.Commit+"^"))))
		a, err := descriptor(p, parent, u.Path, old)
		if err != nil {
			return nil, err
		}
		b, err := descriptor(p, u.Commit, u.Path, next)
		if err != nil {
			return nil, err
		}
		return protoChanges(a, b), nil
	}
	a, b := filepath.Join(work, "old.json"), filepath.Join(work, "new.json")
	oldDoc, err := spec(old, a)
	if err != nil {
		return nil, err
	}
	newDoc, err := spec(next, b)
	if err != nil {
		return nil, err
	}
	out, err := run(work, oasdiff, "diff", a, b, "-f", "json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return nil, errors.New("oasdiff refused")
	}
	full := map[string]any{}
	if len(bytes.TrimSpace(out)) > 0 {
		if err := json.Unmarshal(out, &full); err != nil {
			return nil, err
		}
	}
	return openAPIChanges(full, oldDoc, newDoc), nil
}

func grade(p project, u unit) outcome {
	o := outcome{unit: u}
	old := must(git(p.Name, "cat-file", "blob", u.Old))
	next := must(git(p.Name, "cat-file", "blob", u.New))
	changes, err := native(p, u, old, next)
	if err != nil {
		o.LeftOut = err.Error()
		return o
	}
	sides := [2]string{filepath.Join(work, "o"), filepath.Join(work, "n")}
	for i, b := range [][]byte{old, next} {
		os.RemoveAll(sides[i])
		write(filepath.Join(sides[i], u.Path), b)
	}
	var got struct {
		Facts struct {
			Changes, Unknown []row
		}
	}
	// An incomplete delta exits 1 and still prints its rows and unknowns.
	answer, failed := run(work, fathom, "treedelta", "-facts", sides[0], sides[1])
	if err := json.Unmarshal(answer, &got); err != nil || got.Facts.Unknown == nil {
		panic(fmt.Sprint("treedelta: ", failed))
	}
	base := path.Base(u.Path)
	o.verdict = compare(changes, got.Facts.Changes, got.Facts.Unknown, strings.TrimSuffix(base, path.Ext(base)))
	o.Changes = len(changes)
	return o
}

func main() {
	flag.StringVar(&work, "work", "", "work folder")
	flag.StringVar(&protoc, "protoc", "", "protoc binary")
	flag.StringVar(&oasdiff, "oasdiff", "", "oasdiff binary")
	flag.StringVar(&fathom, "lang", "", "fathom-lang binary")
	limit := flag.Int("limit", 0, "grade only this many new cases")
	only := flag.String("only", "", "projects whose name has this text")
	flag.Parse()
	work, _ = filepath.Abs(work)
	os.MkdirAll(filepath.Join(work, "cases"), 0o755)
	lock, err := os.OpenFile(filepath.Join(work, "lock"), os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "another run holds the lock")
		os.Exit(1)
	}
	lock.Close()
	defer os.Remove(lock.Name())
	all, graded, pending := []outcome{}, 0, 0
	for _, p := range projects {
		if !strings.Contains(p.Name, *only) {
			continue
		}
		clone(p)
		list := filepath.Join(work, fmt.Sprintf("%s-%d.json", filepath.Base(repoDir(p.Name)), p.Quota))
		var units []unit
		if b, err := os.ReadFile(list); err == nil {
			json.Unmarshal(b, &units)
		} else {
			units = choose(p)
			b, _ := json.Marshal(units)
			write(list, b)
		}
		todo := []unit{}
		ids := []string{}
		for _, u := range units {
			saved := filepath.Join(work, "cases", digest(u.Project+u.Commit+u.Path)+".json")
			b, err := os.ReadFile(saved)
			if err != nil {
				todo = append(todo, u)
				ids = append(ids, u.Old, u.New)
				continue
			}
			var o outcome
			json.Unmarshal(b, &o)
			all = append(all, o)
		}
		if *limit > 0 {
			todo = todo[:min(len(todo), max(*limit-graded, 0))]
			ids = ids[:2*len(todo)]
		}
		if len(ids) > 0 {
			prefetch(p.Name, ids)
		}
		for _, u := range todo {
			start := time.Now()
			o := grade(p, u)
			b, _ := json.Marshal(o)
			write(filepath.Join(work, "cases", digest(u.Project+u.Commit+u.Path)+".json"), b)
			all = append(all, o)
			graded++
			fmt.Printf("%s %s %s %.1fs %s\n", p.Name, u.Commit[:12], u.Path, time.Since(start).Seconds(), o.LeftOut)
		}
		pending += len(units)
		fmt.Printf("%s: %d cases\n", p.Name, len(units))
	}
	pending -= len(all)
	report := summarize(all, pending)
	write(filepath.Join(work, "report.txt"), []byte(report))
}
