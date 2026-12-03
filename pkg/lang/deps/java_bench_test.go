package deps

import (
	"encoding/json"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The admitted identifier grammar is a subset of the native one: every
// admitted name is a Java identifier and no keyword for the pinned JDK.
func TestJavaIdentifierSubsetOfNative(t *testing.T) {
	alphabet := []rune("aZ_$09.-é  kwnulfstrei")
	rng := rand.New(rand.NewPCG(15, 15))
	names := []string{"class", "_", "var", "record", "yield", "sealed", "permits", "non", "true", "null", "goto", "const", "$x", "x1", "1x"}
	for len(names) < 4000 {
		n := 1 + rng.IntN(7)
		var b strings.Builder
		for range n {
			b.WriteRune(alphabet[rng.IntN(len(alphabet))])
		}
		names = append(names, b.String())
	}
	admitted := []string{}
	for _, name := range names {
		if javaIdentifier(name) {
			admitted = append(admitted, name)
		}
	}
	for _, keyword := range []string{"class", "_", "true", "null", "goto", "const", "1x"} {
		if javaIdentifier(keyword) {
			t.Fatalf("admitted %q", keyword)
		}
	}
	if os.Getenv("FATHOM_JAVA_RUNTIME_CONTROL") != "1" {
		t.Skip("opt-in native identifier control")
	}
	dir := t.TempDir()
	program := `import javax.lang.model.SourceVersion;
public class Check { public static void main(String[] a) throws Exception {
  var in = new java.io.BufferedReader(new java.io.InputStreamReader(System.in, "UTF-8"));
  for (String s; (s = in.readLine()) != null; ) {
    if (!SourceVersion.isIdentifier(s) || SourceVersion.isKeyword(s, SourceVersion.RELEASE_21)) System.out.println(s);
  }
}}
`
	if err := os.WriteFile(filepath.Join(dir, "Check.java"), []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "java", filepath.Join(dir, "Check.java"))
	cmd.Stdin = strings.NewReader(strings.Join(admitted, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if rejected := strings.TrimSpace(string(out)); rejected != "" {
		t.Fatalf("admitted names the native grammar refuses: %q", rejected)
	}
	t.Logf("%d of %d sampled names admitted, all native identifiers", len(admitted), len(names))
}

// TestJavaDevelopmentPool reads every pinned development file (opt-in:
// FATHOM_LX15_CORPUS names a directory of checkouts named as in pins.json).
func TestJavaDevelopmentPool(t *testing.T) {
	corpus := os.Getenv("FATHOM_LX15_CORPUS")
	if corpus == "" {
		t.Skip("opt-in LX-15 development pool")
	}
	data, err := os.ReadFile("../../../calibration/oracles/deps-java/pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins struct {
		Subjects []struct {
			Name, Commit, Scope string
			Files               int
		}
	}
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	r, err := New(TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	report := map[string]any{}
	for _, subject := range pins.Subjects {
		root := filepath.Join(corpus, subject.Name, subject.Scope)
		head, err := exec.CommandContext(t.Context(), "git", "-C", filepath.Join(corpus, subject.Name), "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(head)) != subject.Commit {
			t.Fatalf("%s: checkout is not the pin", subject.Name)
		}
		view := os.DirFS(root)
		var inputs []Input
		_ = fs.WalkDir(view, ".", func(name string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.HasSuffix(name, ".java") && !strings.HasPrefix(name, ".git/") {
				inputs = append(inputs, Input{Path: name})
			}
			return nil
		})
		if len(inputs) != subject.Files {
			t.Fatalf("%s: %d files, pinned %d", subject.Name, len(inputs), subject.Files)
		}
		files, err := r.ReadFiles(t.Context(), view, inputs)
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{"files": len(files)}
		for _, f := range files {
			if f.Complete {
				counts["complete"]++
			}
			for _, e := range f.Edges {
				counts["edge:"+string(e.Resolution)]++
			}
			for _, u := range f.Unknowns {
				counts["unknown:"+string(u.Code)]++
			}
		}
		report[subject.Name] = counts
		keys := slices.Sorted(maps.Keys(counts))
		for _, k := range keys {
			t.Logf("%s %s %d", subject.Name, k, counts[k])
		}
	}
}

func TestJavaUnescape(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{`aAb`, "aAb", true},
		{`\uuu0041`, "A", true},
		{`\\u0041`, `\\u0041`, true},
		{`\\A`, `\\A`, true},
		{`\u0041`, `A`, true},
		{`// \u000a x`, "// \n x", true},
		{`😀`, "\U0001F600", true},
		{`é`, "é", true},
		{`\uD83D`, "\uFFFD", true},
		{`\uD83Dx`, "\uFFFDx", true},
		{`\uD83D\uD83D\uDE00`, "\uFFFD\U0001F600", true},
		{`\uDE00`, "\uFFFD", true},
		{`"\\u000g"`, `"\\u000g"`, true},
		{`"\u0000\u0009"`, "\"\uFFFD\t\"", true},
		{`\u12`, "", false},
		{`\u12G4`, "", false},
	} {
		got, ok := javaUnescape([]byte(tc.in))
		if ok != tc.ok || (ok && string(got) != tc.want) {
			t.Errorf("%q: got %q %v, want %q %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
