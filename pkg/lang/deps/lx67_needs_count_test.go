package deps

// LX-67 count before build: the subject reading of the prototype in
// lx67_needs_proto_test.go. Opt-in, skipped without FATHOM_LX67_COUNT=1.
// Native truth (go list) is read by this harness only, offline, with the
// toolchain each pin names; the prototype runs no tool.
//
//	FATHOM_LX67_COUNT=1          enable
//	FATHOM_LX67_SUBJECTS=DIR     DIR/<name> is the subject tree at its pin
//	                             (a tree without .git carries DIR/<name>.commit)
//	FATHOM_LX67_GOROOTS=DIR      DIR/<go version>/bin/go
//	FATHOM_LX67_OUT=DIR          JSON readings are written here
//	FATHOM_LX67_ONLY=NAME        one subject

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/build"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/modfile"
)

const lx67PinsFile = "../../../calibration/oracles/lx-needs/pins.json"

var lx67Platforms = []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64"}

type lx67Pin struct {
	Name, Repository, Tag, Commit, Module, Go, Consumer, Provider, Role string
	Excluded                                                            []string `json:"consumer_prefixes_excluded"`
}

func lx67Enabled(t *testing.T) []lx67Pin {
	t.Helper()
	if os.Getenv("FATHOM_LX67_COUNT") != "1" {
		t.Skip("opt-in LX-67 count: set FATHOM_LX67_COUNT=1")
	}
	data, err := os.ReadFile(lx67PinsFile)
	if err != nil {
		t.Fatal(err)
	}
	var pins struct{ Subjects []lx67Pin }
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	only := os.Getenv("FATHOM_LX67_ONLY")
	var out []lx67Pin
	for _, p := range pins.Subjects {
		if only == "" || only == p.Name {
			out = append(out, p)
		}
	}
	return out
}

func lx67Write(t *testing.T, name string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("FATHOM_LX67_OUT"); out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, name), append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func lx67Under(dir, prefix string) bool { return dir == prefix || strings.HasPrefix(dir, prefix+"/") }

// lx67Subject checks the pin and returns the tree and its classifiers.
func lx67Subject(t *testing.T, pin lx67Pin) (root string, opt lx67Options) {
	t.Helper()
	base := os.Getenv("FATHOM_LX67_SUBJECTS")
	root = filepath.Join(base, pin.Name)
	var head string
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		head = strings.TrimSpace(string(out))
	} else {
		out, err := os.ReadFile(filepath.Join(base, pin.Name+".commit"))
		if err != nil {
			t.Fatal(err)
		}
		head = strings.TrimSpace(string(out))
	}
	if head != pin.Commit {
		t.Fatalf("%s: tree is at %s, pin is %s", pin.Name, head, pin.Commit)
	}
	if len(pin.Excluded) > 0 {
		opt.Consumer = func(d string) bool {
			for _, x := range pin.Excluded {
				if lx67Under(d, x) {
					return false
				}
			}
			return true
		}
		opt.Provider = func(d string) bool { return lx67Under(d, pin.Provider) }
	} else {
		opt.Consumer = func(d string) bool { return d == pin.Consumer }
		opt.Provider = func(d string) bool { return d != pin.Consumer }
	}
	return root, opt
}

type lx67StopperSummary struct {
	Subject  string                   `json:"subject"`
	Commit   string                   `json:"commit"`
	Complete bool                     `json:"complete"`
	ByCause  map[string]int           `json:"stoppers_by_cause"`
	Examples map[string][]lx67Stopper `json:"examples_by_cause"`
	Limits   map[string]int           `json:"limits"`
	Seconds  float64                  `json:"seconds"`
	Listed   int                      `json:"unresolved_listed"`
}

func lx67Summarize(pin lx67Pin, r *lx67Result, d time.Duration) lx67StopperSummary {
	s := lx67StopperSummary{Subject: pin.Name, Commit: pin.Commit, Complete: r.Complete, ByCause: map[string]int{},
		Examples: map[string][]lx67Stopper{}, Limits: r.Limits, Seconds: d.Round(time.Second).Seconds(), Listed: len(r.Unresolved)}
	for _, st := range r.Stoppers {
		s.ByCause[st.Cause]++
		if len(s.Examples[st.Cause]) < 8 {
			s.Examples[st.Cause] = append(s.Examples[st.Cause], st)
		}
	}
	return s
}

func lx67Run(t *testing.T, pin lx67Pin) (string, lx67Options, *lx67Result, time.Duration) {
	root, opt := lx67Subject(t, pin)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	start := time.Now()
	r := lx67Need(ctx, os.DirFS(root), opt)
	return root, opt, r, time.Since(start)
}

// TestLX67Stoppers is the first step of the order: the stoppers of every
// subject by cause, before anything else is computed.
func TestLX67Stoppers(t *testing.T) {
	for _, pin := range lx67Enabled(t) {
		t.Run(pin.Name, func(t *testing.T) {
			_, _, r, d := lx67Run(t, pin)
			s := lx67Summarize(pin, r, d)
			lx67Write(t, "stoppers-"+pin.Name+".json", s)
			t.Logf("%s complete=%v stoppers=%v", pin.Name, r.Complete, s.ByCause)
		})
	}
}

// lx67Diff is C3. The listing comparison (every non-test Go file kept
// against the union of GoFiles, CgoFiles and IgnoredGoFiles) holds by
// construction: E3 keeps every non-test Go file of a needed directory and
// go list puts each in one of the three lists on every platform. The C3
// comparison proper and the label check are not.
type lx67Diff struct {
	Dirs                  int      `json:"directories_compared"`
	ListingOnlyKept       int      `json:"listing_files_only_kept_by_construction"`
	ListingOnlyGoList     int      `json:"listing_files_only_in_go_list_by_construction"`
	DirsDiffer            int      `json:"c3_directories_with_a_difference"`
	OnlyKept              int      `json:"c3_selected_only_kept"`
	OnlyTruth             int      `json:"c3_only_in_go_list_or_kept_no_build_selects"`
	Selected              int      `json:"kept_selected"`
	NoBuildSelects        int      `json:"kept_no_build_selects"`
	LabelViolations       []string `json:"no_build_selects_in_gofiles_or_cgofiles"`
	SelectedNotBuilt      int      `json:"selected_no_platform_builds"`
	SelectedNotBuiltFiles []string `json:"selected_no_platform_builds_files"`
	Examples              []string `json:"examples"`
	CompKept              int      `json:"companions_kept"`
	CompTruth             int      `json:"companions_in_go_list"`
	CompDiffers           int      `json:"companion_differences"`
	EmbedKept             int      `json:"embed_files_kept"`
	EmbedTruth            int      `json:"embed_files_in_go_list"`
	EmbedDiff             int      `json:"embed_differences"`
}

type lx67Grade struct {
	Subject          string             `json:"subject"`
	Role             string             `json:"role"`
	Commit           string             `json:"commit"`
	Go               string             `json:"go"`
	Complete         bool               `json:"complete"`
	TruthDirs        int                `json:"truth_directories"`
	ToolTruthDirs    int                `json:"tool_truth_directories"`
	Needed           int                `json:"needed_directories"`
	Missing          []string           `json:"missing"`
	Extra            int                `json:"extra"`
	ExtraExplained   []lx67Extra        `json:"extra_explained"`
	ExtraUnexplained []string           `json:"extra_unexplained"`
	GoListErrors     int                `json:"go_list_packages_with_errors"`
	ConsumerPkgs     int                `json:"consumer_packages"`
	KeptFiles        int                `json:"kept_files"`
	KeptByReason     map[string]int     `json:"kept_by_reason"`
	KeptNoBuild      int                `json:"kept_no_build_selects"`
	Stoppers         lx67StopperSummary `json:"stoppers"`
	Files            lx67Diff           `json:"c3_files"`
	Sizes            lx67Sizes          `json:"c4_sizes"`
}

func lx67GoList(t *testing.T, pin lx67Pin, root, platform string, args ...string) []string {
	t.Helper()
	gobin := filepath.Join(os.Getenv("FATHOM_LX67_GOROOTS"), pin.Go, "bin", "go")
	cmd := exec.Command(gobin, append([]string{"list", "-e"}, args...)...)
	cmd.Dir = root
	goos, goarch, _ := strings.Cut(platform, "/")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off", "CGO_ENABLED=1",
		"GOTOOLCHAIN=local", "GOOS="+goos, "GOARCH="+goarch)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %s go list %v: %v\n%s", pin.Name, platform, args[:min(3, len(args))], err, stderr.Bytes()[:min(2000, stderr.Len())])
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

const lx67DepsTmpl = `P	{{.Dir}}	{{.ImportPath}}	{{if .Module}}{{.Module.Path}}{{end}}	{{if .Error}}E{{end}}{{"\n"}}` +
	`{{$d := .Dir}}{{range .GoFiles}}F	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}F	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .TestGoFiles}}F	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}F	{{$d}}/{{.}}{{"\n"}}{{end}}`

const lx67FilesTmpl = `{{$d := .Dir}}{{range .GoFiles}}B	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}B	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}I	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .CFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CXXFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .MFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .FFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigCXXFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .SysoFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredOtherFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}M	{{$d}}/{{.}}{{"\n"}}{{end}}`

func lx67Rel(root, abs string) (string, bool) {
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// TestLX67Count grades each subject against go list (C1 to C4) and applies
// the gate.
func TestLX67Count(t *testing.T) {
	pins := lx67Enabled(t)
	var grades []lx67Grade
	for _, pin := range pins {
		t.Run(pin.Name, func(t *testing.T) {
			root, opt, r, d := lx67Run(t, pin)
			root, _ = filepath.EvalSymlinks(root)
			g := lx67Grade{Subject: pin.Name, Role: pin.Role, Commit: pin.Commit, Go: pin.Go, Complete: r.Complete,
				Needed: len(r.Needed), Stoppers: lx67Summarize(pin, r, d), Sizes: r.Sizes, KeptByReason: map[string]int{}, KeptFiles: len(r.Kept)}
			for _, k := range r.Kept {
				g.KeptByReason[k.Reason]++
				if k.Label == lx67LabelNone {
					g.KeptNoBuild++
				}
			}
			// Truth: C1.
			truth := map[string]bool{}
			built := map[string]bool{}
			pkgOf := map[string]string{}
			for _, platform := range lx67Platforms {
				var consumers []string
				if len(pin.Excluded) > 0 {
					for _, l := range lx67GoList(t, pin, root, platform, "-f", "{{.Dir}}\t{{.ImportPath}}", "./...") {
						dir, ip, _ := strings.Cut(l, "\t")
						if rel, ok := lx67Rel(root, dir); ok && opt.Consumer(rel) {
							consumers = append(consumers, ip)
						}
					}
				} else {
					consumers = []string{"./" + pin.Consumer}
				}
				g.ConsumerPkgs = max(g.ConsumerPkgs, len(consumers))
				for _, l := range lx67GoList(t, pin, root, platform, append([]string{"-deps", "-test", "-f", lx67DepsTmpl}, consumers...)...) {
					fields := strings.Split(l, "\t")
					switch fields[0] {
					case "P":
						rel, ok := lx67Rel(root, fields[1])
						if !ok || fields[3] != r.Module {
							continue
						}
						if fields[4] == "E" {
							g.GoListErrors++
						}
						ip, _, _ := strings.Cut(fields[2], " ")
						pkgOf[rel] = ip
						if opt.Provider(rel) && !opt.Consumer(rel) {
							truth[rel] = true
						}
					case "F":
						if rel, ok := lx67Rel(root, fields[1]); ok {
							built[rel] = true
						}
					}
				}
			}
			if src, err := os.ReadFile(filepath.Join(root, "go.mod")); err == nil {
				if mf, err := modfile.Parse("go.mod", src, nil); err == nil {
					for _, tool := range mf.Tool {
						if suffix, ok := importSuffix(tool.Path, r.Module); ok {
							dir := path.Join(".", suffix)
							if opt.Provider(dir) && !truth[dir] {
								truth[dir] = true
								g.ToolTruthDirs++
							}
						}
					}
				}
			}
			g.TruthDirs = len(truth)
			needed := map[string]bool{}
			for _, n := range r.Needed {
				needed[n] = true
			}
			for _, d := range slices.Sorted(maps.Keys(truth)) {
				if !needed[d] {
					g.Missing = append(g.Missing, d)
				}
			}
			// C2: an extra is unexplained when a reach into it starts at a
			// file some platform builds. For an import edge that is zero by
			// construction (the importing package is in that platform's
			// go list -deps, so its import is too); only a linkname edge
			// could make it nonzero.
			for _, n := range r.Needed {
				if !truth[n] {
					g.Extra++
				}
			}
			g.ExtraExplained, g.ExtraUnexplained = lx67ExplainExtras(r, truth, built, os.DirFS(root))
			// C3: kept Go files and companions per needed directory against go list.
			g.Files = lx67Files(t, pin, root, r, needed)
			lx67Write(t, "grade-"+pin.Name+".json", g)
			t.Logf("%s: truth %d needed %d missing %d extra unexplained %d complete %v", pin.Name, g.TruthDirs, g.Needed, len(g.Missing), len(g.ExtraUnexplained), g.Complete)
			grades = append(grades, g)
		})
	}
	if len(grades) != len(pins) {
		return
	}
	verdict := lx67Gate(grades)
	lx67Write(t, "gate.json", map[string]any{"first_line": verdict[0], "second_line": verdict[1]})
	t.Logf("\n%s\n%s", verdict[0], verdict[1])
}

func lx67Files(t *testing.T, pin lx67Pin, root string, r *lx67Result, needed map[string]bool) lx67Diff {
	var pkgs []string
	for _, n := range r.Needed {
		pkgs = append(pkgs, path.Join(r.Module, n))
	}
	var lines []string
	for _, platform := range lx67Platforms {
		for i := 0; i < len(pkgs); i += 400 {
			chunk := pkgs[i:min(i+400, len(pkgs))]
			for _, l := range lx67GoList(t, pin, root, platform, append([]string{"-f", lx67FilesTmpl}, chunk...)...) {
				kind, abs, ok := strings.Cut(l, "\t")
				if !ok {
					continue
				}
				if rel, ok := lx67Rel(root, abs); ok {
					lines = append(lines, platform+"\t"+kind+"\t"+rel)
				}
			}
		}
	}
	namesIgnore := func(rel string) bool {
		pf := (&lx67Proto{repo: repositoryFS{view: os.DirFS(root)}, parsed: map[string]*lx67File{}, res: &lx67Result{admitted: map[string]bool{}}}).lx67Parse(rel)
		return pf.ignore
	}
	return lx67CompareFiles(r.Kept, needed, lines, namesIgnore)
}

// lx67CompareFiles compares the kept files of the needed directories with
// go list lines "PLATFORM\tKIND\tPATH": B for GoFiles and CgoFiles, I for
// IgnoredGoFiles, C for the compiled lists, M for EmbedFiles. namesIgnore
// reports whether a Go file's header names the ignore tag.
func lx67CompareFiles(kept []lx67Kept, needed map[string]bool, lines []string, namesIgnore func(string) bool) lx67Diff {
	var diff lx67Diff
	keptGo, keptComp, keptEmbed := map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, k := range kept {
		switch k.Reason {
		case lx67KindUnit:
			keptGo[k.Path] = k.Label
		case lx67KindComp:
			keptComp[k.Path] = true
		case lx67KindEmbed:
			keptEmbed[k.Path] = true
		}
	}
	built, ignored, truthComp, truthEmbed := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, l := range lines {
		fields := strings.SplitN(l, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		kind, rel := fields[1], fields[2]
		if !needed[path.Dir(rel)] && kind != "M" {
			continue
		}
		isTest := strings.HasSuffix(rel, "_test.go")
		switch {
		case kind == "B" && !isTest:
			built[rel] = true
		case kind == "I" && !isTest:
			ignored[rel] = true
		case kind == "C":
			truthComp[rel] = true
		case kind == "M":
			truthEmbed[rel] = true
		}
	}
	listing, note := map[string]bool{}, map[string]bool{}
	for f := range built {
		listing[f], note[f] = true, true
	}
	for f := range ignored {
		listing[f] = true
		if !namesIgnore(f) {
			note[f] = true
		}
	}
	differ := map[string]bool{}
	example := func(s string) {
		if len(diff.Examples) < 40 {
			diff.Examples = append(diff.Examples, s)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(keptGo)) {
		label := keptGo[f]
		if !listing[f] {
			diff.ListingOnlyKept++
		}
		switch label {
		case lx67LabelSel:
			diff.Selected++
			if !note[f] {
				diff.OnlyKept++
				differ[path.Dir(f)] = true
				example("selected, not in go list: " + f)
			}
			if !built[f] {
				diff.SelectedNotBuilt++
				diff.SelectedNotBuiltFiles = append(diff.SelectedNotBuiltFiles, f)
			}
		default:
			diff.NoBuildSelects++
			if built[f] {
				diff.LabelViolations = append(diff.LabelViolations, f)
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(listing)) {
		if _, ok := keptGo[f]; !ok {
			diff.ListingOnlyGoList++
		}
	}
	for _, f := range slices.Sorted(maps.Keys(note)) {
		if keptGo[f] != lx67LabelSel {
			diff.OnlyTruth++
			differ[path.Dir(f)] = true
			example("in go list, not kept selected: " + f)
		}
	}
	diff.CompKept, diff.CompTruth = len(keptComp), len(truthComp)
	for f := range keptComp {
		if !truthComp[f] {
			diff.CompDiffers++
			differ[path.Dir(f)] = true
		}
	}
	for _, f := range slices.Sorted(maps.Keys(truthComp)) {
		if !keptComp[f] {
			diff.CompDiffers++
			differ[path.Dir(f)] = true
			example("companion go list only: " + f)
		}
	}
	diff.EmbedKept, diff.EmbedTruth = len(keptEmbed), len(truthEmbed)
	for _, f := range slices.Sorted(maps.Keys(keptEmbed)) {
		if !truthEmbed[f] {
			diff.EmbedDiff++
			example("embed kept only: " + f)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(truthEmbed)) {
		if !keptEmbed[f] {
			diff.EmbedDiff++
			example("embed go list only: " + f)
		}
	}
	diff.Dirs = len(needed)
	diff.DirsDiffer = len(differ)
	slices.Sort(diff.Examples)
	return diff
}

// lx67Extra is one needed directory outside the truth, with every file and
// line that starts a reach into it and why no five-platform build with
// default tags selects that file.
type lx67Extra struct {
	Dir     string        `json:"dir"`
	Reaches []lx67ReachBy `json:"reaches"`
	// Origins are the reaches, not through another extra, that start
	// every chain into Dir; one origin is the one file and line that
	// starts every reach.
	Origins []lx67ReachBy `json:"origins"`
}

type lx67ReachBy struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Why  string `json:"why"`
}

// lx67KnownTags are the tags a default build may set: operating systems,
// architectures and the toolchain's own (go/build syslist and matchTag).
var lx67KnownTags = func() map[string]bool {
	m := map[string]bool{"unix": true, "cgo": true, "gc": true, "gccgo": true, "ignore": true}
	for _, t := range strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos " +
		"386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm") {
		m[t] = true
	}
	return m
}()

// lx67ExplainExtras lists the extras. An extra whose every reach starts at
// a file no platform builds is explained, each reach with its reason: a
// named custom tag, a platform outside the five, or a reach only through
// another listed extra. Any other extra is unexplained.
func lx67ExplainExtras(r *lx67Result, truth, built map[string]bool, fsys fs.FS) (explained []lx67Extra, unexplained []string) {
	extra := map[string]bool{}
	for _, n := range r.Needed {
		if !truth[n] {
			extra[n] = true
		}
	}
	reaches := map[string][]lx67Edge{}
	for _, e := range r.Edges {
		if extra[e.To] {
			reaches[e.To] = append(reaches[e.To], e)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(extra)) {
		x := lx67Extra{Dir: dir}
		supported := false
		seen := map[string]bool{}
		for _, e := range reaches[dir] {
			if e.From == "go.mod" || built[e.From] {
				supported = true
				continue
			}
			key := fmt.Sprintf("%s:%d", e.From, e.Line)
			if seen[key] {
				continue
			}
			seen[key] = true
			why := "reached only through listed extra " + path.Dir(e.From)
			if !extra[path.Dir(e.From)] {
				why = lx67WhyUnbuilt(fsys, e.From)
				if strings.HasPrefix(why, "matched by ") {
					supported = true
				}
			}
			x.Reaches = append(x.Reaches, lx67ReachBy{File: e.From, Line: e.Line, Kind: e.Kind, Why: why})
		}
		slices.SortFunc(x.Reaches, func(a, b lx67ReachBy) int {
			return strings.Compare(fmt.Sprintf("%s\x00%09d", a.File, a.Line), fmt.Sprintf("%s\x00%09d", b.File, b.Line))
		})
		if supported {
			unexplained = append(unexplained, dir)
		} else {
			explained = append(explained, x)
		}
	}
	byDir := map[string]*lx67Extra{}
	for i := range explained {
		byDir[explained[i].Dir] = &explained[i]
	}
	for i := range explained {
		seen := map[string]bool{}
		var walk func(x *lx67Extra)
		walk = func(x *lx67Extra) {
			if seen[x.Dir] {
				return
			}
			seen[x.Dir] = true
			for _, rb := range x.Reaches {
				if from, ok := byDir[path.Dir(rb.File)]; ok && strings.HasPrefix(rb.Why, "reached only through listed extra ") {
					walk(from)
				} else if !slices.Contains(explained[i].Origins, rb) {
					explained[i].Origins = append(explained[i].Origins, rb)
				}
			}
		}
		walk(&explained[i])
		slices.SortFunc(explained[i].Origins, func(a, b lx67ReachBy) int {
			return strings.Compare(fmt.Sprintf("%s\x00%09d", a.File, a.Line), fmt.Sprintf("%s\x00%09d", b.File, b.Line))
		})
	}
	return explained, unexplained
}

// lx67WhyUnbuilt says why no five-platform build with default tags selects
// a file, by the toolchain's own matching (go/build MatchFile).
func lx67WhyUnbuilt(fsys fs.FS, file string) string {
	ctx := func(platform string, tags []string) *build.Context {
		goos, goarch, _ := strings.Cut(platform, "/")
		c := build.Default
		c.GOOS, c.GOARCH, c.CgoEnabled, c.BuildTags = goos, goarch, true, tags
		c.JoinPath = path.Join
		c.OpenFile = func(p string) (io.ReadCloser, error) { return fsys.Open(p) }
		return &c
	}
	match := func(tags []string) string {
		for _, platform := range lx67Platforms {
			if ok, err := ctx(platform, tags).MatchFile(path.Dir(file), path.Base(file)); err == nil && ok {
				return platform
			}
		}
		return ""
	}
	if p := match(nil); p != "" {
		return "matched by " + p + " with default tags, yet not built: unexplained"
	}
	var custom []string
	var expr string
	if src, err := fs.ReadFile(fsys, file); err == nil {
		if f, err := parser.ParseFile(token.NewFileSet(), file, src, parser.PackageClauseOnly|parser.ParseComments); err == nil {
			for _, group := range f.Comments {
				if group.Pos() >= f.Package {
					break
				}
				for _, c := range group.List {
					x, err := constraint.Parse(c.Text)
					if err != nil {
						continue
					}
					if expr == "" || constraint.IsGoBuild(c.Text) {
						expr = x.String()
					}
					x.Eval(func(tag string) bool {
						if !lx67KnownTags[tag] && !strings.HasPrefix(tag, "go1.") && !strings.HasPrefix(tag, "goexperiment.") && !slices.Contains(custom, tag) {
							custom = append(custom, tag)
						}
						return false
					})
				}
			}
		}
	}
	slices.Sort(custom)
	if len(custom) > 0 && match(custom) != "" {
		return "custom tag " + strings.Join(custom, ", ")
	}
	base := strings.TrimSuffix(strings.TrimSuffix(path.Base(file), ".go"), "_test")
	parts := strings.Split(base, "_")
	for i := max(1, len(parts)-2); i < len(parts); i++ {
		if lx67KnownTags[parts[i]] && parts[i] != "unix" && parts[i] != "cgo" && parts[i] != "gc" && parts[i] != "gccgo" && parts[i] != "ignore" {
			return "platform outside the five (file name suffix " + strings.Join(parts[i:], "_") + ")"
		}
	}
	if expr != "" {
		return "platform outside the five (constraint " + expr + ")"
	}
	return "not selected by any of the five platforms: reason not classified"
}

// lx67Gate applies the note's gate, fixed before the reading.
func lx67Gate(grades []lx67Grade) [2]string {
	completeClean, completeMissing, controlComplete := 0, 0, false
	var parts []string
	for _, g := range grades {
		control := strings.HasPrefix(g.Role, "negative control")
		if control {
			controlComplete = controlComplete || g.Complete
		} else if g.Complete {
			if len(g.Missing) == 0 {
				completeClean++
			} else {
				completeMissing++
			}
		}
		c := "not complete"
		if g.Complete {
			c = "complete"
		}
		parts = append(parts, fmt.Sprintf("%s truth %d, needed %d, missing %d, extra unexplained %d (by construction for import edges), %s",
			g.Subject, g.TruthDirs, g.Needed, len(g.Missing), len(g.ExtraUnexplained), c))
	}
	first := "LX-67 count: CEILING"
	if completeClean >= 2 && completeMissing == 0 && !controlComplete {
		first = "LX-67 count: GO"
	}
	return [2]string{first, strings.Join(parts, "; ")}
}
