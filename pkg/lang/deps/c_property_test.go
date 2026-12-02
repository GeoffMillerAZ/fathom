package deps_test

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// TestCBesideAdmissionIsSubsetOfClang is the closed-admission property for
// the C exact core: every quoted include the reader turns into an edge is
// opened by clang at exactly that target, with no include roots. Opt-in: it
// runs the native preprocessor, which the library itself never does.
func TestCBesideAdmissionIsSubsetOfClang(t *testing.T) {
	if os.Getenv("LX16_CLANG_PROPERTY") != "1" {
		t.Skip("set LX16_CLANG_PROPERTY=1 (and LX16_CLANG, default clang) for the native admission property")
	}
	clang := cmpOr(os.Getenv("LX16_CLANG"), "clang")
	r, err := deps.New(deps.TrustUnmeasured("c"))
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(16, 331))
	alphabet := "abcXYZ019._@+~- "
	component := func() string {
		var b strings.Builder
		for n := 1 + rng.IntN(6); b.Len() < n; {
			b.WriteByte(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}
	marker := regexp.MustCompile(`^# 1 "(.*)" 1$`)
	edges, refused := 0, 0
	for i := range 300 {
		root := t.TempDir()
		var parts []string
		for range rng.IntN(3) {
			parts = append(parts, component())
		}
		name := strings.Join(append(parts, component()+".h"), "/")
		from := path.Join(strings.Repeat("d/", rng.IntN(2)), "main.c")
		target := path.Join(path.Dir(from), name)
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(filepath.FromSlash(target))), 0o755); err != nil {
			continue // a component like "." or ".." cannot be created as written
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(target)), []byte("int x;\n"), 0o644); err != nil {
			continue
		}
		src := "#include \"" + name + "\"\n"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(from)), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := r.ReadFile(t.Context(), os.DirFS(root), deps.Input{Path: from, Dialect: "c"}, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Edges) == 0 {
			refused++
			continue
		}
		edges++
		cmd := exec.Command(clang, "-E", "-w", "-x", "c", "-std=c17", from)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("case %d %q: clang failed: %v", i, name, err)
		}
		opened := ""
		for _, line := range strings.Split(string(out), "\n") {
			if m := marker.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[1], "<") {
				if u, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
					opened = path.Clean(u)
				}
			}
		}
		if e := got.Edges[0]; opened != e.To || e.To != target {
			t.Fatalf("case %d %q: reader %s, clang opened %q", i, name, e.To, opened)
		}
	}
	t.Logf("admitted %d, refused %d", edges, refused)
	if edges < 200 {
		t.Fatalf("only %d admitted cases", edges)
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
