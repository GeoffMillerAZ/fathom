package deps

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/javaruntime"
)

// uniqueDeclaration is the LX-15 round 2 candidate rule, measured here and
// shipped nowhere: an import binds to a tree file when exactly one tracked
// Java file anywhere in the tree declares its fully qualified top-level
// type. It reports "" when the rule does not bind.
func (t *javaTree) uniqueDeclaration(imp javaImport) string {
	if imp.wildcard && !imp.static {
		return ""
	}
	segments := strings.Split(imp.name, ".")
	last := len(segments)
	if imp.static && !imp.wildcard {
		last--
	}
	var bound string
	for i := 2; i <= last; i++ {
		files := t.keys[strings.Join(segments[:i], ".")]
		if len(files) == 0 {
			continue
		}
		if len(files) > 1 || bound != "" {
			return ""
		}
		bound = files[0]
	}
	return bound
}

func javaUniqueJDK(name string) bool {
	segments := strings.Split(strings.TrimSuffix(name, ".*"), ".")
	for i := 1; i <= len(segments); i++ {
		if javaruntime.Contains(strings.Join(segments[:i], ".")) {
			return true
		}
	}
	return false
}

type javaUniqueCount struct {
	Sites, Bound, Agree, Disagree, NoTruth, Unbound, Files, CompleteIfCertain, CompleteWithJDK int
	BlockedGap, BlockedStopper, BlockedImport                                                  int
}

func (c *javaUniqueCount) add(o javaUniqueCount) {
	c.Sites += o.Sites
	c.Bound += o.Bound
	c.Agree += o.Agree
	c.Disagree += o.Disagree
	c.NoTruth += o.NoTruth
	c.Unbound += o.Unbound
	c.Files += o.Files
	c.CompleteIfCertain += o.CompleteIfCertain
	c.CompleteWithJDK += o.CompleteWithJDK
	c.BlockedGap += o.BlockedGap
	c.BlockedStopper += o.BlockedStopper
	c.BlockedImport += o.BlockedImport
}

func (c javaUniqueCount) String() string {
	graded := c.Agree + c.Disagree
	precision := "n/a"
	if graded > 0 {
		precision = fmt.Sprintf("%.4f", float64(c.Agree)/float64(graded))
	}
	return fmt.Sprintf("sites=%d bound=%d agree=%d disagree=%d no-truth=%d truth-only=%d precision=%s (n=%d) files=%d complete-if-certain=%d complete-if-certain-and-jdk=%d blocked: gap=%d stopper=%d other-import=%d",
		c.Sites, c.Bound, c.Agree, c.Disagree, c.NoTruth, c.Unbound, precision, graded, c.Files, c.CompleteIfCertain, c.CompleteWithJDK, c.BlockedGap, c.BlockedStopper, c.BlockedImport)
}

// TestJavaUniqueDeclarationBench grades the candidate rule against the
// JavaParser import truth (opt-in: FATHOM_LX15_CORPUS as for
// TestJavaDevelopmentPool, FATHOM_LX15_DUMPS a directory of
// jp-<name>.json dumps of calibration/oracles/javaparser). It changes no
// reader output.
func TestJavaUniqueDeclarationBench(t *testing.T) {
	corpus, dumps := os.Getenv("FATHOM_LX15_CORPUS"), os.Getenv("FATHOM_LX15_DUMPS")
	if corpus == "" || dumps == "" {
		t.Skip("opt-in LX-15 candidate-rule bench")
	}
	data, err := os.ReadFile("../../../calibration/oracles/deps-java/pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins struct {
		Subjects []struct{ Name, Scope string }
	}
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	r, err := New(TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	var pooled javaUniqueCount
	for _, subject := range pins.Subjects {
		raw, err := os.ReadFile(filepath.Join(dumps, "jp-"+subject.Name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var dump struct {
			Imports []struct {
				Path   string
				ToPath string `json:"to_path"`
				Line   int
			}
		}
		if err := json.Unmarshal(raw, &dump); err != nil {
			t.Fatal(err)
		}
		truth := map[string]string{}
		for _, imp := range dump.Imports {
			truth[fmt.Sprintf("%s:%d", imp.Path, imp.Line)] = imp.ToPath
		}
		view := os.DirFS(filepath.Join(corpus, subject.Name, subject.Scope))
		repo := repositoryFS{view: view, java: &javaTree{}}
		tree := repo.javaTree(t.Context())
		if tree.limit {
			t.Fatalf("%s: tree read limit", subject.Name)
		}
		var inputs []Input
		_ = fs.WalkDir(view, ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.HasSuffix(name, ".java") && !strings.HasPrefix(name, ".git/") {
				inputs = append(inputs, Input{Path: name})
			}
			return nil
		})
		read, err := r.ReadFiles(t.Context(), view, inputs)
		if err != nil {
			t.Fatal(err)
		}
		var c javaUniqueCount
		for _, f := range read {
			src, code := readSource(repo, f.Path)
			if code != "" {
				t.Fatalf("%s: %s", f.Path, code)
			}
			imports, err := javaImports(t.Context(), src)
			if err != nil {
				t.Fatal(err)
			}
			bound := map[int]bool{}
			for _, imp := range imports {
				c.Sites++
				to := tree.uniqueDeclaration(imp)
				want, ok := truth[fmt.Sprintf("%s:%d", f.Path, imp.line)]
				if to == "" {
					if want != "" {
						c.Unbound++
						t.Logf("%s: truth only %s:%d %s, JavaParser %s", subject.Name, f.Path, imp.line, imp.name, want)
					}
					continue
				}
				c.Bound++
				bound[imp.line] = true
				switch {
				case !ok || want == "":
					c.NoTruth++
				case want == to:
					c.Agree++
				default:
					c.Disagree++
					t.Logf("%s: disagree %s:%d %s -> %s, JavaParser %s", subject.Name, f.Path, imp.line, imp.name, to, want)
				}
			}
			c.Files++
			// Upper bound: the file would read complete if every bound
			// site were certain and the root rule admitted the file
			// (and, for the second bound, every JDK import were runtime).
			var gap, stopper, jdk, other bool
			for _, u := range f.Unknowns {
				switch {
				case u.Raw == "" && u.Line == 0 && slices.Equal(u.DecidableBy, []DecidableBy{DecideConfigFile, DecideToolchain}):
				case u.Raw == "" && u.Line == 0:
					gap = true
				case u.Raw == "":
					stopper = true
				case bound[u.Line]:
				case javaUniqueJDK(u.Raw):
					jdk = true
				default:
					other = true
				}
			}
			if !gap && !stopper && !other {
				c.CompleteWithJDK++
				if !jdk {
					c.CompleteIfCertain++
				}
			}
			if gap {
				c.BlockedGap++
			}
			if stopper {
				c.BlockedStopper++
			}
			if other {
				c.BlockedImport++
			}
		}
		t.Logf("%s: %v", subject.Name, c)
		pooled.add(c)
	}
	t.Logf("pooled: %v", pooled)
	if graded := pooled.Agree + pooled.Disagree; graded < 1000 {
		t.Logf("inconclusive: %d graded sites, minimum 1,000", graded)
	}
}
