package imagepin

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// ADR-092 permits the extra door package only while the leaf links the
// standard library alone.
func TestImagePinImportsOnlyStandardLibrary(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f",
		"{{if not .Standard}}{{.ImportPath}}{{end}}", ".")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if got := strings.Fields(string(out)); len(got) != 1 || got[0] != "github.com/geoffmilleraz/fathom/internal/imagepin" {
		t.Fatalf("leaf has non-standard dependencies: %v", got)
	}
}
