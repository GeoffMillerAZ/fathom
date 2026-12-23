package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// TestRollupNativeGoList grades bars K1 and K2 of LX-41 against the Go tool.
// Opt-in: FATHOM_LX41_GO names the pinned go binary, FATHOM_LX41_SUBJECTS the
// checkouts graded for K1 and K2, FATHOM_LX41_MODULE_SUBJECTS checkouts graded
// for K2 only, and FATHOM_LX41_OUT a file for the summary. Each subject is
// copied to a scratch directory first; the tool runs offline with
// GOPROXY=off, GOFLAGS=-mod=mod, GOWORK=off and GOTOOLCHAIN=local.
func TestRollupNativeGoList(t *testing.T) {
	goBin := os.Getenv("FATHOM_LX41_GO")
	subjects := filepath.SplitList(os.Getenv("FATHOM_LX41_SUBJECTS"))
	moduleSubjects := filepath.SplitList(os.Getenv("FATHOM_LX41_MODULE_SUBJECTS"))
	if goBin == "" || len(subjects)+len(moduleSubjects) == 0 {
		t.Skip("FATHOM_LX41_GO and FATHOM_LX41_SUBJECTS not set")
	}
	scratch := t.TempDir()
	env := append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOENV=off", "GOPROXY=off",
		"GOTOOLCHAIN=local", "GOSUMDB=off", "GOMODCACHE="+filepath.Join(scratch, "modcache"),
		"GOCACHE="+filepath.Join(scratch, "cache"), "GOPATH="+filepath.Join(scratch, "gopath"))
	probe := exec.Command(goBin, "env", "GOVERSION")
	probe.Dir, probe.Env = scratch, env
	version, err := probe.Output()
	if err != nil {
		t.Fatal(err)
	}
	summary := rollupNativeSummary{Toolchain: strings.TrimSpace(string(version))}
	for i, subject := range append(slices.Clone(subjects), moduleSubjects...) {
		copyRoot := filepath.Join(scratch, "s", strings.Repeat("x", i+1))
		copyRollupSubject(t, subject, copyRoot)
		report := rollupSubject(t, copyRoot)
		name := filepath.Base(subject)
		sub := rollupNativeSubject{Name: name}
		for _, u := range report.Units {
			if u.Kind != rollupGoModule {
				continue
			}
			native := goListModule(t, goBin, env, filepath.Join(copyRoot, filepath.FromSlash(u.Dir)))
			sub.Modules++
			if native == u.Key {
				sub.ModulesAgree++
			} else {
				sub.ModuleMisses = append(sub.ModuleMisses, u.Dir+": "+u.Key+" != "+native)
			}
		}
		if i < len(subjects) {
			gradeRollupPackages(t, goBin, env, copyRoot, report, &sub)
		}
		summary.Subjects = append(summary.Subjects, sub)
	}
	for _, s := range summary.Subjects {
		summary.Packages += s.Packages
		summary.PackagesAgree += s.PackagesAgree
		summary.Modules += s.Modules
		summary.ModulesAgree += s.ModulesAgree
		summary.RuleSix += s.RuleSix
		summary.RuleEight += s.RuleEight
		summary.NoAnswer += s.NoAnswer
	}
	if out := os.Getenv("FATHOM_LX41_OUT"); out != "" {
		b, _ := json.MarshalIndent(summary, "", "  ")
		if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("K1 %d/%d packages (rule 6 excluded %d, rule 8 excluded %d, no native answer %d); K2 %d/%d go.mod; %s",
		summary.PackagesAgree, summary.Packages, summary.RuleSix, summary.RuleEight, summary.NoAnswer, summary.ModulesAgree, summary.Modules, summary.Toolchain)
	if len(subjects) != 0 && summary.Packages == 0 {
		t.Error("no package directory was graded")
	}
	for _, s := range summary.Subjects {
		for _, m := range append(slices.Clone(s.PackageMisses), s.ModuleMisses...) {
			t.Errorf("%s: %s", s.Name, m)
		}
	}
}

type rollupNativeSummary struct {
	Toolchain     string                `json:"toolchain"`
	Packages      int                   `json:"k1_packages"`
	PackagesAgree int                   `json:"k1_agree"`
	RuleSix       int                   `json:"k1_rule6_excluded"`
	RuleEight     int                   `json:"k1_rule8_excluded"`
	NoAnswer      int                   `json:"k1_no_native_answer"`
	Modules       int                   `json:"k2_go_mod"`
	ModulesAgree  int                   `json:"k2_agree"`
	Subjects      []rollupNativeSubject `json:"subjects"`
}

type rollupNativeSubject struct {
	Name          string   `json:"name"`
	Packages      int      `json:"k1_packages"`
	PackagesAgree int      `json:"k1_agree"`
	RuleSix       int      `json:"k1_rule6_excluded"`
	RuleEight     int      `json:"k1_rule8_excluded"`
	NoAnswer      int      `json:"k1_no_native_answer"`
	Silent        []string `json:"k1_silent_modules,omitempty"`
	PackageMisses []string `json:"k1_misses,omitempty"`
	Modules       int      `json:"k2_go_mod"`
	ModulesAgree  int      `json:"k2_agree"`
	ModuleMisses  []string `json:"k2_misses,omitempty"`
}

func rollupSubject(t *testing.T, root string) RollupReport {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	report, err := Rollup(context.Background(), repo, reader, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// copyRollupSubject copies regular files and symlinks (as links), leaving out
// version-control metadata, so the tool never writes into the subject.
func copyRollupSubject(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, name)
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		dst := filepath.Join(to, rel)
		switch {
		case entry.IsDir():
			return os.MkdirAll(dst, 0o755)
		case entry.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(name)
			if err != nil {
				return err
			}
			return os.Symlink(target, dst)
		case entry.Type().IsRegular():
			src, err := os.Open(name)
			if err != nil {
				return err
			}
			defer src.Close()
			out, err := os.Create(dst)
			if err != nil {
				return err
			}
			_, err = io.Copy(out, src)
			return errors.Join(err, out.Close())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func goListModule(t *testing.T, goBin string, env []string, dir string) string {
	t.Helper()
	cmd := exec.Command(goBin, "list", "-e", "-m", "-json")
	cmd.Dir, cmd.Env = dir, env
	out, _ := cmd.Output()
	var m struct{ Path string }
	if err := json.NewDecoder(bytes.NewReader(out)).Decode(&m); err != nil {
		return "(no answer)"
	}
	return m.Path
}

type goListPackage struct {
	Dir, ImportPath                           string
	GoFiles, CgoFiles                         []string
	TestGoFiles, XTestGoFiles, IgnoredGoFiles []string
}

var rollupRuleSixCodes = []string{rollupBuildConstraint, rollupTargetSuffix, rollupCgoImport, rollupPackageClause, rollupHeaderUnread}

// gradeRollupPackages is K1: for each directory with a buildable file and no
// rule 6 condition, members equal GoFiles and test members equal TestGoFiles
// plus XTestGoFiles, the files kept out as package documentation equal
// IgnoredGoFiles, and the key equals the import path.
func gradeRollupPackages(t *testing.T, goBin string, env []string, root string, report RollupReport, sub *rollupNativeSubject) {
	t.Helper()
	native := map[string]goListPackage{}
	// A module whose graph needs a lookup the offline tool refuses gets no
	// listing at all: its packages are not graded and are reported apart.
	silent := map[string]bool{}
	unanswered := map[string]bool{}
	for _, u := range report.Units {
		if u.Kind != rollupGoModule {
			continue
		}
		cmd := exec.Command(goBin, "list", "-e", "-json", "./...")
		var stderr bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stderr = filepath.Join(root, filepath.FromSlash(u.Dir)), env, &stderr
		out, _ := cmd.Output()
		dec := json.NewDecoder(bytes.NewReader(out))
		listed := 0
		for {
			var p goListPackage
			if err := dec.Decode(&p); err != nil {
				break
			}
			listed++
			if p.Dir == "" {
				// An entry with only an error: the offline tool could not
				// load the package, so it gives no file list for it.
				unanswered[p.ImportPath] = true
				continue
			}
			rel, err := filepath.Rel(root, p.Dir)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			native[filepath.ToSlash(rel)] = p
		}
		if listed == 0 {
			silent[u.ID] = true
			first, _, _ := strings.Cut(stderr.String(), "\n")
			sub.Silent = append(sub.Silent, u.Dir+": "+first)
		}
	}
	type ours struct{ pkg, test *RollupUnit }
	byDir := map[string]*ours{}
	for i := range report.Units {
		u := &report.Units[i]
		if (u.Kind != rollupGoPackage && u.Kind != rollupGoTest) || len(u.Members) == 0 {
			continue
		}
		if byDir[u.Dir] == nil {
			byDir[u.Dir] = &ours{}
		}
		if u.Kind == rollupGoPackage {
			byDir[u.Dir].pkg = u
		} else {
			byDir[u.Dir].test = u
		}
	}
	// Files the Go tool ignores and the rollup keeps out of every package
	// (package documentation), by directory.
	ignored := map[string][]string{}
	for _, u := range report.Units {
		if u.Kind == rollupFile && u.Reason == rollupDocumentation {
			ignored[path.Dir(u.Key)] = append(ignored[path.Dir(u.Key)], u.Key)
		}
	}
	dirs := map[string]bool{}
	for dir := range byDir {
		dirs[dir] = true
	}
	for dir, p := range native {
		if len(p.GoFiles)+len(p.CgoFiles)+len(p.TestGoFiles)+len(p.XTestGoFiles) != 0 {
			dirs[dir] = true
		}
	}
	sorted := make([]string, 0, len(dirs))
	for dir := range dirs {
		sorted = append(sorted, dir)
	}
	slices.Sort(sorted)
	for _, dir := range sorted {
		o := byDir[dir]
		if o == nil {
			o = &ours{}
		}
		causes := func(code ...string) bool {
			for _, u := range []*RollupUnit{o.pkg, o.test} {
				if u != nil && slices.ContainsFunc(u.Incomplete, func(c RollupCause) bool { return slices.Contains(code, c.Code) }) {
					return true
				}
			}
			return false
		}
		if causes(rollupRuleSixCodes...) {
			sub.RuleSix++
			continue
		}
		if causes(rollupSkippedMember, rollupSkippedManifest) {
			sub.RuleEight++
			continue
		}
		if (o.pkg != nil && (silent[o.pkg.Module] || unanswered[o.pkg.Key])) ||
			(o.test != nil && (silent[o.test.Module] || unanswered[strings.TrimSuffix(o.test.Key, "[test]")])) {
			sub.NoAnswer++
			continue
		}
		sub.Packages++
		p := native[dir]
		base := func(names []string) []string {
			out := []string{}
			for _, n := range names {
				out = append(out, path.Join(dir, n))
			}
			slices.Sort(out)
			return out
		}
		members := func(u *RollupUnit) []string {
			if u == nil {
				return []string{}
			}
			return u.Members
		}
		wantPkg := base(append(slices.Clone(p.GoFiles), p.CgoFiles...))
		wantTest := base(append(slices.Clone(p.TestGoFiles), p.XTestGoFiles...))
		key := ""
		if o.pkg != nil {
			key = o.pkg.Key
		} else if o.test != nil {
			key = strings.TrimSuffix(o.test.Key, "[test]")
		}
		switch {
		case !slices.Equal(members(o.pkg), wantPkg):
			sub.PackageMisses = append(sub.PackageMisses, dir+": members "+strings.Join(members(o.pkg), ",")+" != GoFiles "+strings.Join(wantPkg, ","))
		case !slices.Equal(members(o.test), wantTest):
			sub.PackageMisses = append(sub.PackageMisses, dir+": test members "+strings.Join(members(o.test), ",")+" != "+strings.Join(wantTest, ","))
		case !slices.Equal(sortedRollup(ignored[dir]), base(p.IgnoredGoFiles)):
			sub.PackageMisses = append(sub.PackageMisses, dir+": ignored "+strings.Join(ignored[dir], ",")+" != IgnoredGoFiles "+strings.Join(base(p.IgnoredGoFiles), ","))
		case key != p.ImportPath:
			sub.PackageMisses = append(sub.PackageMisses, dir+": key "+key+" != import path "+p.ImportPath)
		default:
			sub.PackagesAgree++
		}
	}
}

func sortedRollup(names []string) []string {
	out := append([]string{}, names...)
	slices.Sort(out)
	return out
}
