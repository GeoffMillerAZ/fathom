package deps

import (
	"go/build/constraint"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
)

func TestGoRuntimePackagesMatchPinnedNativeInventory(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native runtime inventory control")
	}
	if got := runtime.Version(); got != goDirectiveOracleVersion {
		t.Fatalf("native version = %s, want %s", got, goDirectiveOracleVersion)
	}
	env := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GOPATH", "GOCACHE", "GOMODCACHE", "GOTMPDIR":
			env = append(env, entry)
		default:
			if !strings.HasPrefix(key, "GO") && !strings.HasPrefix(key, "CGO_") {
				env = append(env, entry)
			}
		}
	}
	env = append(env, "GOENV=off", "GO111MODULE=off", "GOWORK=off", "GOTOOLCHAIN=local",
		"GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0", "GOTELEMETRY=off")
	dir := t.TempDir()
	run := func(args, environment []string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
		cmd.Dir, cmd.Env = dir, environment
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("native Go %v: %s (%v)", args, data, err)
		}
		return string(data)
	}
	ports := strings.Fields(run([]string{"tool", "dist", "list"}, env))
	cache := make(map[string]runtimeSourceAvailability)
	var portable map[string]bool
	for _, port := range ports {
		goos, goarch, ok := strings.Cut(port, "/")
		if !ok {
			t.Fatalf("invalid native port %q", port)
		}
		forPort := append(slices.Clone(env), "GOOS="+goos, "GOARCH="+goarch)
		const template = `{{if .Standard}}{{.ImportPath}}|{{.Dir}}|{{join .GoFiles ","}}{{end}}`
		var modes [2]map[string][]string
		for i, experiment := range []string{"", "nojsonv2"} {
			output := run([]string{"list", "-f", template, "std"}, append(slices.Clone(forPort), "GOEXPERIMENT="+experiment))
			modes[i] = nativePublicRuntimeFiles(t, output)
		}
		public := make(map[string]bool)
		for name, files := range modes[0] {
			if alternative, present := modes[1][name]; present &&
				runtimeFilesProveAvailability(t, append(slices.Clone(files), alternative...), cache) {
				public[name] = true
			}
		}
		if portable == nil {
			portable = public
			continue
		}
		for name := range portable {
			if !public[name] {
				delete(portable, name)
			}
		}
	}
	var want []string
	for name := range portable {
		want = append(want, name)
	}
	slices.Sort(want)
	if got := goruntime.Paths(); !slices.Equal(want, got) {
		t.Fatalf("portable standard packages differ:\nnative %v\nreader %v", want, got)
	}
	t.Logf("%d importable standard packages across %d supported Go ports in default and nojsonv2 modes", len(want), len(ports))
}

func nativePublicRuntimeFiles(t *testing.T, output string) map[string][]string {
	t.Helper()
	result := make(map[string][]string)
	for line := range strings.Lines(output) {
		if line == "\n" {
			continue
		}
		fields := strings.Split(strings.TrimSpace(line), "|")
		if len(fields) != 3 {
			t.Fatalf("invalid native package record %q", line)
		}
		name, dir := fields[0], fields[1]
		parts := strings.Split(name, "/")
		if name == "builtin" || slices.Contains(parts, "internal") || slices.Contains(parts, "vendor") {
			continue
		}
		for _, file := range strings.Split(fields[2], ",") {
			if file != "" {
				result[name] = append(result[name], filepath.Join(dir, file))
			}
		}
	}
	return result
}

type runtimeSourceAvailability struct {
	unconditional bool
	experiment    string
	negated       bool
}

func runtimeFilesProveAvailability(t *testing.T, files []string, cache map[string]runtimeSourceAvailability) bool {
	t.Helper()
	seen := make(map[string]bool)
	for _, file := range files {
		proof, ok := cache[file]
		if !ok {
			proof = nativeRuntimeSourceAvailability(t, file)
			cache[file] = proof
		}
		if proof.unconditional {
			return true
		}
		if proof.experiment != "" {
			if previous, exists := seen[proof.experiment]; exists && previous != proof.negated {
				return true
			}
			seen[proof.experiment] = proof.negated
		}
	}
	return false
}

func nativeRuntimeSourceAvailability(t *testing.T, file string) runtimeSourceAvailability {
	t.Helper()
	src, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	if !hasBuildConstraint(src) {
		return runtimeSourceAvailability{unconditional: true}
	}
	for _, group := range src.Comments {
		for _, comment := range group.List {
			if !constraint.IsGoBuild(comment.Text) {
				continue
			}
			expression, err := constraint.Parse(comment.Text)
			if err != nil {
				t.Fatal(err)
			}
			negation, negated := expression.(*constraint.NotExpr)
			if negated {
				expression = negation.X
			}
			if tag, ok := expression.(*constraint.TagExpr); ok && strings.HasPrefix(tag.Tag, "goexperiment.") {
				return runtimeSourceAvailability{experiment: tag.Tag, negated: negated}
			}
		}
	}
	return runtimeSourceAvailability{}
}
