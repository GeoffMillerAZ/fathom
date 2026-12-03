package deps_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoInternalTestContextNativePackageClauses(t *testing.T) {
	const modulePath = "example.org/go-internal-test-control"
	for _, tc := range []struct {
		name, clause string
	}{
		{"internal", "app"},
		{"external suffix", "app_test"},
		{"documentation", "documentation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, source := range map[string]string{
				"go.mod":    "module " + modulePath + "\n\ngo 1.26\n",
				"a_test.go": "package " + tc.clause + "\n",
				"z.go":      "package " + tc.clause + "\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.CommandContext(t.Context(), filepath.Join(runtime.GOROOT(), "bin", "go"),
				"list", "-e", "-test", "-json", ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local",
				"GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-mod=readonly -p=2", "GOMAXPROCS=4")
			output, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list: %v", err)
			}
			records := json.NewDecoder(bytes.NewReader(output))
			for {
				var native struct {
					ImportPath                                string
					TestGoFiles, XTestGoFiles, IgnoredGoFiles []string
					Error                                     *struct{ Err string }
				}
				if err := records.Decode(&native); err != nil {
					t.Fatalf("native package record: %v", err)
				}
				if native.ImportPath != modulePath {
					continue
				}
				switch tc.name {
				case "internal":
					if native.Error != nil || !slices.Equal(native.TestGoFiles, []string{"a_test.go"}) {
						t.Fatalf("native internal variant: %+v", native)
					}
				case "external suffix":
					if native.Error == nil || !strings.Contains(native.Error.Err, "found packages") ||
						!slices.Equal(native.XTestGoFiles, []string{"a_test.go"}) {
						t.Fatalf("native mixed external variant: %+v", native)
					}
				case "documentation":
					if !slices.Equal(native.IgnoredGoFiles, []string{"a_test.go", "z.go"}) {
						t.Fatalf("native ignored documentation: %+v", native)
					}
				}
				break
			}
			reader, err := deps.New(deps.TrustUnmeasured("go"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := reader.ReadFiles(t.Context(), os.DirFS(dir), []deps.Input{{Path: "a_test.go", Dialect: "go"}})
			if err != nil || len(result) != 1 {
				t.Fatalf("dependency read: %+v, %v", result, err)
			}
			var siblings []string
			for _, edge := range result[0].Edges {
				if edge.Kind == deps.KindBuildInput {
					siblings = append(siblings, edge.To)
				}
			}
			if tc.name == "internal" {
				if !result[0].Complete || !slices.Equal(siblings, []string{"z.go"}) {
					t.Fatalf("plain internal context: %+v", result[0])
				}
				return
			}
			if result[0].Complete || len(siblings) != 0 || !slices.ContainsFunc(result[0].Unknowns, func(unknown deps.Unknown) bool {
				return unknown.Code == deps.UnknownUnsupportedConstruct && unknown.Raw == ""
			}) {
				t.Fatalf("unsupported test context admitted: %+v", result[0])
			}
		})
	}
}
