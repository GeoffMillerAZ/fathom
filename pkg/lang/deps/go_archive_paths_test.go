package deps

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

func TestGoArchivePinGrammarIsNativeSubset(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native archive-path control")
	}
	var pin struct {
		Version string `json:"go_version"`
		SHA256  string `json:"go_sha256"`
	}
	pinBytes, err := os.ReadFile("../../../calibration/oracles/dep-coverage/cov_go_pins.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pinBytes, &pin); err != nil {
		t.Fatal(err)
	}
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	executable, err := os.ReadFile(goBin)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.Version() != pin.Version || fmt.Sprintf("%x", sha256.Sum256(executable)) != pin.SHA256 {
		t.Fatal("Go executable differs from the archive grammar pin")
	}

	work := t.TempDir()
	app, proxy := filepath.Join(work, "app"), filepath.Join(work, "proxy")
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const version = "v1.0.0"
	manifest := "module app.test/probe\n\ngo 1.26\n"
	source := "package probe\n"
	operands := make(map[string]bool)
	var downloads []string
	var considered, admitted int
	for i, name := range []string{"lib.test/m", "proxy-1.a.test/module.v3", "x7.test", "lib.test/vendor"} {
		root := filepath.Join(work, "release"+strconv.Itoa(i))
		modFile := "module " + name + "\n\ngo 1.26\n"
		write(filepath.Join(root, "go.mod"), modFile)
		manifest += "require " + name + " " + version + "\n"
		downloads = append(downloads, name+"@"+version)
		paths := []string{""}
		if i == 0 {
			paths = append(paths, generatedArchivePackagePaths()...)
		}
		for _, relative := range paths {
			operand := name
			if relative != "" {
				operand += "/" + relative
			}
			considered++
			if !goarchive.AdmitsImport(operand) {
				continue
			}
			admitted++
			operands[operand] = true
			write(filepath.Join(root, relative, "pkg.go"), "package portable\n")
			source += "import _ " + strconv.Quote(operand) + "\n"
		}
		records := filepath.Join(proxy, filepath.FromSlash(name), "@v", version)
		write(records+".mod", modFile)
		write(records+".info", `{"Version":"v1.0.0","Time":"2025-01-01T00:00:00Z"}`)
		archive, err := os.Create(records + ".zip")
		if err != nil {
			t.Fatal(err)
		}
		zipErr := zip.CreateFromDir(archive, module.Version{Path: name, Version: version}, root)
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if zipErr != nil {
			t.Fatal(zipErr)
		}
	}
	if admitted < 100 || admitted >= considered {
		t.Fatalf("insufficient generated coverage: %d admitted of %d", admitted, considered)
	}
	write(filepath.Join(app, "go.mod"), manifest)
	write(filepath.Join(app, "app.go"), source)

	env := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "GOPATH", "GOCACHE", "GOTMPDIR":
			env = append(env, entry)
		default:
			if !strings.HasPrefix(key, "GO") && !strings.HasPrefix(key, "CGO_") {
				env = append(env, entry)
			}
		}
	}
	env = append(env, "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOSUMDB=off",
		"CGO_ENABLED=0", "GOTELEMETRY=off", "GOMODCACHE="+filepath.Join(work, "cache"), "GOFLAGS=-mod=readonly -modcacherw")
	run := func(proxy string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), goBin, args...)
		cmd.Dir, cmd.Env = app, append(env, "GOPROXY="+proxy)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("pinned Go %v rejected an admitted path: %v\n%s", args, err, output)
		}
		return string(output)
	}
	run((&url.URL{Scheme: "file", Path: proxy}).String(), append([]string{"mod", "download"}, downloads...)...)
	native := make(map[string]bool)
	for _, path := range strings.Fields(run("off", "list", "-deps", ".")) {
		native[path] = true
	}
	for path := range operands {
		if !native[path] {
			t.Errorf("pinned Go omitted admitted path %s", path)
		}
	}

	reader, err := New(TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := reader.ReadFile(t.Context(), os.DirFS(app), Input{Path: "app.go"}, []byte(source))
	if err != nil || !file.Complete {
		t.Fatalf("reader did not complete the archive controls: %+v, %v", file.Unknowns, err)
	}
	for _, edge := range file.Edges {
		if edge.Kind != KindImport {
			continue
		}
		if !operands[edge.Raw] || edge.Resolution != ResolvedExternal || edge.Version != version {
			t.Errorf("unexpected archive evidence: %+v", edge)
		}
		delete(operands, edge.Raw)
	}
	if len(operands) != 0 {
		t.Fatalf("reader omitted %d admitted archive pins", len(operands))
	}
	t.Logf("pinned Go accepted all %d admitted archive paths of %d generated and control paths", admitted, considered)
}

func generatedArchivePackagePaths() []string {
	paths := []string{"probe/vendor", "probe/vendor/leaf", "probe/-mid/leaf", "probe/@p", "probe/COM1.txt", "probe/.p", "probe/~p"}
	for _, left := range []string{"a", "Beta", "q92", "Z", "ipv6"} {
		for _, separator := range []string{"", "-", "_", ".", "+", "~", "--", ".."} {
			for _, right := range []string{"tail", "Q1", "abc", "7", "V3"} {
				paths = append(paths, "probe"+strconv.Itoa(len(paths))+"/"+left+separator+right)
			}
		}
	}
	return paths
}
