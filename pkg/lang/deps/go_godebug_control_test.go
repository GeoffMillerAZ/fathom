package deps

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestGoModuleGodebugKeysMatchActiveOracleRows(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native directive control")
	}
	if got := runtime.Version(); got != goDirectiveOracleVersion {
		t.Fatalf("native version = %s, want %s", got, goDirectiveOracleVersion)
	}
	source, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "src", "internal", "godebugs", "table.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, found := strings.Cut(string(source), "var All = []Info{")
	if !found {
		t.Fatal("native active GODEBUG table missing")
	}
	table, _, _ = strings.Cut(table, "\n}")
	activeRow := regexp.MustCompile(`(?m)^[ \t]*\{Name: "([a-z0-9]+)",`)
	var native []string
	for _, row := range activeRow.FindAllStringSubmatch(table, -1) {
		native = append(native, row[1])
	}
	if !slices.Equal(goGodebugKeys, native) {
		t.Fatalf("active GODEBUG keys differ: reader %v\nnative %v", goGodebugKeys, native)
	}
}
