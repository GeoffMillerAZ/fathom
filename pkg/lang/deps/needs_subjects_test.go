package deps_test

// LX-67 bars on the pinned subjects (calibration/oracles/lx-needs/pins.json),
// the product view graded against the Go toolchain. Opt-in, skipped without
// FATHOM_LX67_COUNT=1. The toolchain is run by this harness only, offline,
// with the version each pin names; the view runs no tool.
//
//	FATHOM_LX67_COUNT=1          enable
//	FATHOM_LX67_SUBJECTS=DIR     DIR/<name> is the subject tree at its pin
//	FATHOM_LX67_GOROOTS=DIR      DIR/<go version>/bin/go
//	FATHOM_LX67_OUT=DIR          JSON readings are written here
//	FATHOM_LX67_ONLY=NAME        one subject
//	FATHOM_LX67_BUILD=1          also run B9 (scratch build of the kept set)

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
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"golang.org/x/mod/modfile"
)

const lx67PinsFile = "../../../calibration/oracles/lx-needs/pins.json"

var lx67Platforms = []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64"}

type lx67Pin struct {
	Name, Repository, Tag, Commit, Module, Go, Consumer, Provider, Role string
	Excluded                                                            []string `json:"consumer_prefixes_excluded"`
	// Round4Provider is the provider of round 4 (issue 430, item 5): read
	// with no -consumer flag, the truth every package outside it.
	Round4Provider string `json:"round4_provider"`
}

// lx67WholeConsumer is true when the consumer is every package of the
// module outside the provider (round 4) or outside excluded prefixes.
func lx67WholeConsumer(pin lx67Pin) bool { return pin.Round4Provider != "" || len(pin.Excluded) > 0 }

func lx67Enabled(t *testing.T) []lx67Pin {
	t.Helper()
	if os.Getenv("FATHOM_LX67_COUNT") != "1" {
		t.Skip("opt-in LX-67 bars: set FATHOM_LX67_COUNT=1")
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

// lx67Subject checks the pin and returns the tree, the view's options and
// the classifiers they mean.
func lx67Subject(t *testing.T, pin lx67Pin) (root string, opt deps.NeedsOptions, consumer, provider func(string) bool) {
	t.Helper()
	root = filepath.Join(os.Getenv("FATHOM_LX67_SUBJECTS"), pin.Name)
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	if head := strings.TrimSpace(string(out)); head != pin.Commit {
		t.Fatalf("%s: tree is at %s, pin is %s", pin.Name, head, pin.Commit)
	}
	if pin.Round4Provider != "" {
		// Round 4: no -consumer flag, so the consumer is every package of
		// the module outside the provider (E1).
		opt = deps.NeedsOptions{Provider: pin.Round4Provider}
		consumer = func(d string) bool { return !lx67Under(d, pin.Round4Provider) }
		provider = func(d string) bool { return lx67Under(d, pin.Round4Provider) }
	} else if len(pin.Excluded) > 0 {
		// Every package directory outside the excluded prefixes: the root
		// package and each other top-level directory as a subtree.
		opt = deps.NeedsOptions{Provider: pin.Provider, Consumer: []string{"."}}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			n := e.Name()
			if !e.IsDir() || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || n == "testdata" || slices.Contains(pin.Excluded, n) {
				continue
			}
			opt.Consumer = append(opt.Consumer, n+"/...")
		}
		consumer = func(d string) bool {
			for _, x := range pin.Excluded {
				if lx67Under(d, x) {
					return false
				}
			}
			return true
		}
		provider = func(d string) bool { return lx67Under(d, pin.Provider) }
	} else {
		opt = deps.NeedsOptions{Provider: ".", Consumer: []string{pin.Consumer}}
		consumer = func(d string) bool { return d == pin.Consumer }
		provider = func(d string) bool { return d != pin.Consumer }
	}
	return root, opt, consumer, provider
}

func lx67Run(t *testing.T, root string, opt deps.NeedsOptions) (deps.NeedsReport, time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()
	start := time.Now()
	fsys := os.DirFS(root)
	r, err := deps.Needs(ctx, fsys, opt)
	if err != nil {
		t.Fatal(err)
	}
	return r, time.Since(start)
}

func lx67GoCmd(pin lx67Pin, root, platform string, cgo bool, args ...string) *exec.Cmd {
	gobin := filepath.Join(os.Getenv("FATHOM_LX67_GOROOTS"), pin.Go, "bin", "go")
	cmd := exec.Command(gobin, args...)
	cmd.Dir = root
	goos, goarch, _ := strings.Cut(platform, "/")
	c := "0"
	if cgo {
		c = "1"
	}
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off", "CGO_ENABLED="+c,
		"GOTOOLCHAIN=local", "GOOS="+goos, "GOARCH="+goarch)
	return cmd
}

func lx67GoList(t *testing.T, pin lx67Pin, root, platform string, args ...string) []string {
	t.Helper()
	cmd := lx67GoCmd(pin, root, platform, true, append([]string{"list", "-e"}, args...)...)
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

// B is GoFiles and CgoFiles, I IgnoredGoFiles, C the compiled lists, M
// EmbedFiles (only for a package with no embed error, else X). The same
// listing with -tags ignore reports b and i for the Go files only
// (lx67IgnoreTmpl), with -find: the file lists need no import resolution,
// and files the ignore tag admits may import modules go.mod does not name.
const lx67FilesTmpl = `{{$d := .Dir}}{{range .GoFiles}}B	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}B	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}I	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .CFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CXXFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .MFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .FFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigCXXFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{range .SysoFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredOtherFiles}}C	{{$d}}/{{.}}{{"\n"}}{{end}}` +
	`{{if .Error}}X	{{$d}}{{"\n"}}{{else}}{{range .EmbedFiles}}M	{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}`

const lx67IgnoreTmpl = `{{$d := .Dir}}{{range .GoFiles}}b	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}b	{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}i	{{$d}}/{{.}}{{"\n"}}{{end}}`

func lx67Rel(root, abs string) (string, bool) {
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

type lx67Grade struct {
	Subject          string           `json:"subject"`
	Role             string           `json:"role"`
	Commit           string           `json:"commit"`
	Go               string           `json:"go"`
	Complete         bool             `json:"complete"`
	Seconds          float64          `json:"seconds"`
	Limits           deps.NeedsLimits `json:"limits"`
	StoppersByCause  map[string]int   `json:"stoppers_by_cause"`
	Listed           int              `json:"unresolved_listed"`
	TruthDirs        int              `json:"truth_directories"`
	Needed           int              `json:"needed_directories"`
	Missing          []string         `json:"b1_missing"`
	Extra            int              `json:"extra"`
	ExtraExplained   []lx67Extra      `json:"b2_extra_explained"`
	ExtraUnexplained []string         `json:"b2_extra_unexplained"`
	GoListErrors     int              `json:"go_list_packages_with_errors"`
	KeptFiles        int              `json:"kept_files"`
	KeptByReason     map[string]int   `json:"kept_by_reason"`
	Files            lx67Diff         `json:"b3_files"`
	Embeds           lx67EmbedGrade   `json:"b5_embeds"`
	Reasons          lx67ReasonGrade  `json:"b6_reasons"`
	Determinism      string           `json:"b8_determinism"`
	Build            []lx67BuildStep  `json:"b9_build"`
}

type lx67EmbedGrade struct {
	Packages          int      `json:"packages_with_embed_files"`
	PackagesWithError int      `json:"packages_with_an_embed_error_excluded"`
	Compared          int      `json:"platform_package_pairs_compared"`
	Differences       []string `json:"differences"`
	UnbuiltOnly       []string `json:"targets_reached_only_from_files_no_platform_builds"`
}

type lx67ReasonGrade struct {
	Seed     uint64   `json:"seed"`
	Drawn    int      `json:"drawn"`
	Steps    int      `json:"steps_checked"`
	Failures []string `json:"failures"`
}

type lx67BuildStep struct {
	Platform string `json:"platform"`
	Cgo      bool   `json:"cgo"`
	Step     string `json:"step"`
	OK       bool   `json:"ok"`
	Output   string `json:"output,omitempty"`
}

// TestLX67Bars grades each subject against go list and the toolchain.
func TestLX67Bars(t *testing.T) {
	for _, pin := range lx67Enabled(t) {
		t.Run(pin.Name, func(t *testing.T) {
			root, opt, consumer, provider := lx67Subject(t, pin)
			root, _ = filepath.EvalSymlinks(root)
			r, d := lx67Run(t, root, opt)
			g := lx67Grade{Subject: pin.Name, Role: pin.Role, Commit: pin.Commit, Go: pin.Go, Complete: r.Complete,
				Seconds: d.Round(time.Second).Seconds(), Limits: r.Limits, StoppersByCause: map[string]int{},
				Listed: len(r.UnresolvedListed), Needed: len(r.Needed), KeptByReason: map[string]int{}, KeptFiles: len(r.Kept)}
			for _, s := range r.Stoppers {
				g.StoppersByCause[s.Cause]++
			}
			for _, k := range r.Kept {
				g.KeptByReason[k.Reason]++
			}
			// B8: a second run is byte-identical.
			first, _ := json.Marshal(r)
			again, _ := lx67Run(t, root, opt)
			second, _ := json.Marshal(again)
			g.Determinism = "byte-identical"
			if !bytes.Equal(first, second) {
				g.Determinism = "DIFFERS"
				t.Errorf("B8: two runs differ")
			}
			lx67Write(t, "needs-"+pin.Name+".json", r)
			// Truth (C1): go list -deps -test of the consumer packages.
			truth, built := map[string]bool{}, map[string]bool{}
			for _, platform := range lx67Platforms {
				var consumers []string
				if lx67WholeConsumer(pin) {
					for _, l := range lx67GoList(t, pin, root, platform, "-f", "{{.Dir}}\t{{.ImportPath}}", "./...") {
						dir, ip, _ := strings.Cut(l, "\t")
						if rel, ok := lx67Rel(root, dir); ok && consumer(rel) {
							consumers = append(consumers, ip)
						}
					}
				} else {
					consumers = []string{"./" + pin.Consumer}
				}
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
						if provider(rel) && !consumer(rel) {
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
						if suffix, ok := strings.CutPrefix(tool.Path, r.Module+"/"); ok && provider(suffix) {
							truth[suffix] = true
						}
					}
				}
			}
			g.TruthDirs = len(truth)
			needed := map[string]bool{}
			for _, n := range r.Needed {
				needed[n] = true
				if !truth[n] {
					g.Extra++
				}
			}
			for _, dir := range slices.Sorted(maps.Keys(truth)) {
				if !needed[dir] {
					g.Missing = append(g.Missing, dir)
				}
			}
			g.ExtraExplained, g.ExtraUnexplained = lx67ExplainExtras(r, truth, built, os.DirFS(root))
			if r.Complete {
				g.Files, g.Embeds = lx67Files(t, pin, root, r, needed)
				g.Reasons = lx67Reasons(t, root, r, consumer)
				if os.Getenv("FATHOM_LX67_BUILD") == "1" {
					g.Build = lx67Build(t, pin, root, r, consumer, provider)
				}
			}
			lx67Write(t, "grade-"+pin.Name+".json", g)
			t.Logf("%s: complete %v truth %d needed %d missing %d extra %d unexplained %d B3 diff dirs %d label violations %d B5 diffs %d B6 failures %d",
				pin.Name, g.Complete, g.TruthDirs, g.Needed, len(g.Missing), g.Extra, len(g.ExtraUnexplained), g.Files.DirsDiffer,
				len(g.Files.LabelViolations), len(g.Embeds.Differences), len(g.Reasons.Failures))
		})
	}
}

// lx67Files is B3 (C3 as the note defines it, with the label check) and B5
// (embed expansion per platform over the files that platform builds).
func lx67Files(t *testing.T, pin lx67Pin, root string, r deps.NeedsReport, needed map[string]bool) (lx67Diff, lx67EmbedGrade) {
	var pkgs []string
	for _, n := range r.Needed {
		pkgs = append(pkgs, path.Join(r.Module, n))
	}
	var lines []string
	var eg lx67EmbedGrade
	builtOn := map[string]map[string]bool{}
	embedOn := map[string]map[string]bool{}
	errored, withEmbed := map[string]bool{}, map[string]bool{}
	// The -tags ignore listing may need go.mod changes (files the ignore
	// tag admits can import modules go.mod does not name): it reads a
	// scratch copy of the module files, never the subject's.
	modfile := filepath.Join(t.TempDir(), "go.mod")
	for _, f := range []string{"go.mod", "go.sum"} {
		if data, err := os.ReadFile(filepath.Join(root, f)); err == nil {
			if err := os.WriteFile(filepath.Join(filepath.Dir(modfile), f), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, platform := range lx67Platforms {
		builtOn[platform], embedOn[platform] = map[string]bool{}, map[string]bool{}
		for i := 0; i < len(pkgs); i += 400 {
			chunk := pkgs[i:min(i+400, len(pkgs))]
			list := lx67GoList(t, pin, root, platform, append([]string{"-f", lx67FilesTmpl}, chunk...)...)
			list = append(list, lx67GoList(t, pin, root, platform, append([]string{"-find", "-tags", "ignore", "-mod=mod", "-modfile=" + modfile, "-f", lx67IgnoreTmpl}, chunk...)...)...)
			for _, l := range list {
				kind, abs, ok := strings.Cut(l, "\t")
				if !ok {
					continue
				}
				rel, ok := lx67Rel(root, abs)
				if !ok {
					continue
				}
				lines = append(lines, platform+"\t"+kind+"\t"+rel)
				switch kind {
				case "B":
					builtOn[platform][rel] = true
				case "M":
					embedOn[platform][rel] = true
					withEmbed[path.Dir(rel)] = true
				case "X":
					errored[rel] = true
				}
			}
		}
	}
	d := lx67CompareFiles(r.Kept, needed, lines)
	// B5: the embed targets of the files a platform builds equal that
	// platform's embed file list, on every needed package with no embed
	// error. A target reached only from files no platform builds is listed.
	embedFrom := map[string][]string{}
	for _, e := range r.Reaches {
		if e.Kind == deps.NeedsEmbed {
			embedFrom[e.To] = append(embedFrom[e.To], e.From)
		}
	}
	eg.PackagesWithError = len(errored)
	eg.Packages = len(withEmbed)
	anyBuilt := map[string]bool{}
	for _, platform := range lx67Platforms {
		maps.Copy(anyBuilt, builtOn[platform])
		viewSet := map[string]bool{}
		for target, froms := range embedFrom {
			pkg := path.Dir(froms[0])
			if errored[pkg] || !needed[pkg] {
				continue
			}
			for _, f := range froms {
				if builtOn[platform][f] {
					viewSet[target] = true
				}
			}
		}
		for dir := range needed {
			if !errored[dir] {
				eg.Compared++
			}
		}
		for f := range viewSet {
			if !embedOn[platform][f] {
				eg.Differences = append(eg.Differences, platform+" view only: "+f)
			}
		}
		for f := range embedOn[platform] {
			if !viewSet[f] && !errored[embedPkg(f, embedFrom)] {
				eg.Differences = append(eg.Differences, platform+" go list only: "+f)
			}
		}
	}
	for target, froms := range embedFrom {
		reached := false
		for _, f := range froms {
			reached = reached || anyBuilt[f]
		}
		if !reached && needed[path.Dir(froms[0])] {
			eg.UnbuiltOnly = append(eg.UnbuiltOnly, target+" from "+strings.Join(froms, ","))
		}
	}
	slices.Sort(eg.Differences)
	slices.Sort(eg.UnbuiltOnly)
	return d, eg
}

func embedPkg(f string, embedFrom map[string][]string) string {
	if froms := embedFrom[f]; len(froms) > 0 {
		return path.Dir(froms[0])
	}
	return path.Dir(f)
}

// lx67Reasons is B6: for 200 kept files drawn by seed, every step of the
// chain is an import, embed, tool or linkname line at the stated file and
// line, starting at a consumer root and continuing from the unit the
// previous step reached.
func lx67Reasons(t *testing.T, root string, r deps.NeedsReport, consumer func(string) bool) lx67ReasonGrade {
	const seed = 67
	g := lx67ReasonGrade{Seed: seed}
	rng := rand.New(rand.NewPCG(seed, seed))
	kept := slices.Clone(r.Kept)
	rng.Shuffle(len(kept), func(i, j int) { kept[i], kept[j] = kept[j], kept[i] })
	kept = kept[:min(200, len(kept))]
	g.Drawn = len(kept)
	lineOf := func(file string, n int) string {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return ""
		}
		ls := strings.Split(string(src), "\n")
		if n < 1 || n > len(ls) {
			return ""
		}
		return ls[n-1]
	}
	for _, k := range kept {
		fail := func(why string) { g.Failures = append(g.Failures, k.Path+": "+why) }
		if len(k.Chain) == 0 {
			fail("empty chain")
			continue
		}
		for i, s := range k.Chain {
			g.Steps++
			text := lineOf(s.File, s.Line)
			// The unit this step reaches: the next step's directory, or
			// the kept file's unit.
			to := k.Unit
			if i+1 < len(k.Chain) {
				to = path.Dir(k.Chain[i+1].File)
			}
			want := r.Module + "/" + to
			if to == "." {
				want = r.Module
			}
			switch s.Kind {
			case deps.NeedsImport:
				if !strings.Contains(text, `"`+want+`"`) {
					fail(fmt.Sprintf("step %d %s:%d does not import %s", i, s.File, s.Line, want))
				}
			case deps.NeedsLinkname:
				if !strings.Contains(text, "//go:linkname") || !strings.Contains(text, want+".") {
					fail(fmt.Sprintf("step %d %s:%d is no linkname to %s", i, s.File, s.Line, want))
				}
			case deps.NeedsTool:
				if s.File != "go.mod" || !strings.Contains(text, want) {
					fail(fmt.Sprintf("step %d go.mod:%d is no tool line for %s", i, s.Line, want))
				}
			case deps.NeedsEmbed:
				if i != len(k.Chain)-1 || !strings.Contains(text, "//go:embed") {
					fail(fmt.Sprintf("step %d %s:%d is no embed line", i, s.File, s.Line))
				}
			default:
				fail("unknown step kind " + s.Kind)
			}
			if i == 0 && s.Kind != deps.NeedsTool && !consumer(path.Dir(s.File)) {
				fail("chain does not start at a consumer root: " + s.File)
			}
		}
	}
	return g
}

// lx67Build is B9: a scratch tree holding only the consumer, the module
// files and the kept set passes go build, go vet and go test -run '^$' of the
// consumer on the five platforms (cgo on where the host compiles it).
func lx67Build(t *testing.T, pin lx67Pin, root string, r deps.NeedsReport, consumer, provider func(string) bool) []lx67BuildStep {
	scratch := filepath.Join(t.TempDir(), "tree")
	lx67KeptTree(t, root, scratch, r, consumer, provider)
	pkgs, buildPkgs := lx67BuildPkgs(pin, scratch, r)
	steps := lx67BuildSteps(pin, scratch, pkgs, buildPkgs, func(platform string) bool { return platform == "linux/amd64" })
	for _, s := range steps {
		if !s.OK {
			t.Errorf("B9 %s %s:\n%s", s.Platform, s.Step, s.Output)
		}
	}
	return steps
}

// lx67KeptTree writes into scratch only the consumer directories the view
// reports, the directories it passed through, the module files and the kept
// set of root.
func lx67KeptTree(t *testing.T, root, scratch string, r deps.NeedsReport, consumer, provider func(string) bool) {
	t.Helper()
	copyFile := func(rel string) {
		src := filepath.Join(root, filepath.FromSlash(rel))
		dst := filepath.Join(scratch, filepath.FromSlash(rel))
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Only the consumer directories the view reports, the directories it
	// passed through, the module files and the kept set. A listed directory
	// is copied with its files and its subdirectories that hold no package
	// of their own (testdata, embed targets); a subdirectory that is a
	// package is copied only when it is listed itself.
	listed := map[string]bool{}
	for _, d := range append(slices.Clone(r.ConsumerDirs), r.PassedThrough...) {
		listed[d] = true
	}
	for dir := range listed {
		top := filepath.Join(root, filepath.FromSlash(dir))
		err := filepath.WalkDir(top, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := lx67Rel(root, p)
			if p != top && lx67VCSMeta(d.Name()) {
				// Version-control metadata is not the consumer: a partial
				// copy breaks the toolchain's VCS stamping.
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if p == top {
					return nil
				}
				if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
					return filepath.SkipDir
				}
				if provider(rel) && !consumer(rel) {
					return filepath.SkipDir
				}
				n := d.Name()
				if n == "testdata" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") {
					return nil
				}
				if goFiles, _ := filepath.Glob(filepath.Join(p, "*.go")); len(goFiles) > 0 && !lx67InertDir(rel) {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() {
				copyFile(rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"go.mod", "go.sum"} {
		if _, err := os.Stat(filepath.Join(root, f)); err == nil {
			copyFile(f)
		}
	}
	for _, k := range r.Kept {
		copyFile(k.Path)
	}
}

// lx67BuildPkgs returns the consumer packages for vet and test, and those of
// them that hold a non-test Go file in tree, for build.
func lx67BuildPkgs(pin lx67Pin, tree string, r deps.NeedsReport) (pkgs, buildPkgs []string) {
	pkgs = []string{"./" + pin.Consumer}
	if lx67WholeConsumer(pin) {
		pkgs = nil
		for _, dir := range r.ConsumerDirs {
			pkgs = append(pkgs, "./"+dir)
		}
	}
	// go build refuses a named package that holds test files only; vet and
	// test take it.
	for _, p := range pkgs {
		names, _ := filepath.Glob(filepath.Join(tree, filepath.FromSlash(p), "*.go"))
		for _, n := range names {
			if !strings.HasSuffix(n, "_test.go") {
				buildPkgs = append(buildPkgs, p)
				break
			}
		}
	}
	return pkgs, buildPkgs
}

// lx67BuildSteps runs go build, go vet and go test -run '^$' of the consumer
// packages in tree on the five platforms, cgo as cgoOn says.
func lx67BuildSteps(pin lx67Pin, tree string, pkgs, buildPkgs []string, cgoOn func(platform string) bool) []lx67BuildStep {
	var steps []lx67BuildStep
	for _, platform := range lx67Platforms {
		cgo := cgoOn(platform)
		for _, step := range [][]string{{"build"}, {"vet"}, {"test", "-run", "^$", "-exec", "true"}} {
			args := append(slices.Clone(step), pkgs...)
			if step[0] == "build" {
				args = append(slices.Clone(step), buildPkgs...)
			}
			cmd := lx67GoCmd(pin, tree, platform, cgo, args...)
			out, err := cmd.CombinedOutput()
			s := lx67BuildStep{Platform: platform, Cgo: cgo, Step: step[0], OK: err == nil}
			if err != nil {
				s.Output = fmt.Sprintf("%v\n%s", err, out[:min(len(out), 3000)])
			}
			steps = append(steps, s)
		}
	}
	return steps
}

// lx67VCSMeta reports whether a directory entry is version-control metadata.
func lx67VCSMeta(name string) bool {
	return slices.Contains([]string{".git", ".hg", ".svn", ".bzr", ".fslckout", "_FOSSIL_"}, name)
}

// lx67InertDir reports whether a directory below a listed one is inside a
// tree go list does not walk (testdata, or a name starting with "." or "_").
func lx67InertDir(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if part == "testdata" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
			return true
		}
	}
	return false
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

// lx67CompareFiles compares the kept files of the needed directories with
// go list lines "PLATFORM\tKIND\tPATH": B for GoFiles and CgoFiles, I for
// IgnoredGoFiles, C for the compiled lists, M for EmbedFiles, and b and i for
// the Go files of the same listing with -tags ignore. Whether a Go file's
// header names the ignore tag comes from go list alone: it does when setting
// the ignore tag moves the file between the built and the ignored lists on
// some platform. A file that names ignore only where that changes nothing on
// the five platforms (ignore && a tag no default build sets) reads as not
// naming it, and would surface as a C3 difference, not be hidden.
func lx67CompareFiles(kept []deps.NeedsKept, needed map[string]bool, lines []string) lx67Diff {
	var diff lx67Diff
	keptGo, keptComp, keptEmbed := map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, k := range kept {
		switch k.Reason {
		case deps.NeedsUnit:
			keptGo[k.Path] = k.Label
		case deps.NeedsCompanion:
			keptComp[k.Path] = true
		case deps.NeedsEmbed:
			keptEmbed[k.Path] = true
		}
	}
	built, ignored, truthComp, truthEmbed := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	plain, tagged := map[string]bool{}, map[string]bool{} // PLATFORM\tPATH built without and with -tags ignore
	for _, l := range lines {
		fields := strings.SplitN(l, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		switch fields[1] {
		case "B":
			plain[fields[0]+"\t"+fields[2]] = true
		case "b":
			tagged[fields[0]+"\t"+fields[2]] = true
		}
	}
	namesIgnore := func(f string) bool {
		for _, platform := range lx67Platforms {
			if plain[platform+"\t"+f] != tagged[platform+"\t"+f] {
				return true
			}
		}
		return false
	}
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
		case deps.NeedsSelected:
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
		if keptGo[f] != deps.NeedsSelected {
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
func lx67ExplainExtras(r deps.NeedsReport, truth, built map[string]bool, fsys fs.FS) (explained []lx67Extra, unexplained []string) {
	extra := map[string]bool{}
	for _, n := range r.Needed {
		if !truth[n] {
			extra[n] = true
		}
	}
	reaches := map[string][]deps.NeedsReach{}
	for _, e := range r.Reaches {
		if e.Kind != deps.NeedsEmbed && extra[e.To] {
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
