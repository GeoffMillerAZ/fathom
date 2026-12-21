package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func recordWrite(t *testing.T, root, name, data string) {
	t.Helper()
	f := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}
func recordWork(t *testing.T) string {
	t.Helper()
	w, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return w
}
func goRecordTool(t *testing.T) string {
	t.Helper()
	g, err := exec.LookPath("go")
	if err != nil {
		t.Skip("Go toolchain unavailable")
	}
	path, err := filepath.Abs(g)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
func prepareEnvFixture(t *testing.T, work string) {
	t.Helper()
	for k, v := range map[string]string{
		"GOENV": "off", "GOFLAGS": "", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOSUMDB": "off",
		"GONOPROXY": "none", "GONOSUMDB": "none", "GOPRIVATE": "", "GOINSECURE": "", "GOAUTH": "off", "GOTELEMETRY": "off",
		"GOPROXY": "off", "GOMODCACHE": filepath.Join(work, "module-cache"), "GOPATH": filepath.Join(work, "gopath"), "CGO_ENABLED": "1",
	} {
		t.Setenv(k, v)
	}
}
func recordProxy(t *testing.T, root, manifest, source string) {
	t.Helper()
	base := "example.com/remote/@v/v1.0.0"
	recordWrite(t, root, base+".mod", manifest)
	recordWrite(t, root, base+".info", `{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`)
	recordWrite(t, root, "example.com/remote/@v/list", "v1.0.0\n")
	f, err := os.Create(filepath.Join(root, filepath.FromSlash(base+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, item := range [][2]string{{"go.mod", manifest}, {"remote.go", source}} {
		dst, err := z.Create("example.com/remote@v1.0.0/" + item[0])
		if err == nil {
			_, err = io.WriteString(dst, item[1])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
func runRecordGo(t *testing.T, tool, root, platform string, args ...string) []byte {
	t.Helper()
	c := exec.Command(tool, args...)
	c.Dir = root
	if platform != "" {
		values := strings.Split(platform, "/")
		c.Env = append(os.Environ(), "GOOS="+values[0], "GOARCH="+values[1])
	}
	b, err := c.Output()
	if err != nil {
		if x, ok := err.(*exec.ExitError); ok {
			t.Fatalf("%v: %s", args, x.Stderr)
		}
		t.Fatal(err)
	}
	return b
}

func TestT189PackageRecordOfflineDifferential(t *testing.T) {
	goTool := goRecordTool(t)
	for _, backRequiresProvider := range []bool{false, true} {
		for trial := range 10 {
			t.Run(fmt.Sprintf("require-%t/%d", backRequiresProvider, trial), func(t *testing.T) {
				w := recordWork(t)
				prepareEnvFixture(t, w)
				root := filepath.Join(w, "consumer")
				proxy := filepath.Join(w, "proxy")
				t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: filepath.ToSlash(proxy)}).String())
				pkg := fmt.Sprintf("back%d", trial)
				remoteMod := "module example.com/remote\n\ngo 1.27\n"
				if backRequiresProvider {
					remoteMod += "require example.com/provider v0.0.0\n"
				}
				recordProxy(t, proxy, remoteMod, "package remote\nimport _ \"example.com/provider/"+pkg+"\"\n")
				recordWrite(t, root, "go.mod", "module example.com/consumer\n\ngo 1.27\nrequire (\n example.com/remote v1.0.0\n example.com/provider v0.0.0\n)\nreplace example.com/provider => ./lib\n")
				recordWrite(t, root, "main.go", "package main\nimport _ \"example.com/remote\"\nimport _ \"example.com/provider/direct\"\nfunc main() {}\n")
				recordWrite(t, root, "lib/go.mod", "module example.com/provider\n\ngo 1.27\n")
				for _, name := range []string{"direct", pkg, "unused"} {
					recordWrite(t, root, "lib/"+name+"/p.go", "package "+name+"\n")
				}
				runRecordGo(t, goTool, root, "", "mod", "download", "-modcacherw", "example.com/remote")
				recordPath := filepath.Join(w, "record.json")
				if err := cmdPreparePackageRecord(context.Background(), []string{"-root", root, "-provider", "lib", "-go", goTool, "-out", recordPath}); err != nil {
					t.Fatal(err)
				}
				opt := deps.NeedsOptions{Provider: "lib"}
				without, err := deps.Needs(context.Background(), os.DirFS(root), opt)
				if err != nil || without.Complete || !slices.ContainsFunc(without.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == needrecord.Required }) {
					t.Fatalf("without package record: %v %+v", err, without.Stoppers)
				}
				opt.PackageRecord = readNeedsPackageRecord(recordPath)
				got, err := deps.Needs(context.Background(), os.DirFS(root), opt)
				if err != nil || !got.Complete || got.PackageRecord == nil || slices.Contains(got.Needed, "lib/unused") {
					t.Fatalf("record-backed: %v %+v", err, got)
				}
				native := map[string]bool{}
				for _, platform := range []string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64"} {
					output := runRecordGo(t, goTool, root, platform, "list", "-e", "-deps", "-test", "-mod=readonly", "-json=Dir,Module,Error,DepsErrors", "./...")
					d := json.NewDecoder(strings.NewReader(string(output)))
					for {
						var pkg struct {
							Dir        string
							Module     *struct{ Path string }
							Error      *json.RawMessage
							DepsErrors []json.RawMessage
						}
						err := d.Decode(&pkg)
						if err == io.EOF {
							break
						}
						if err != nil {
							t.Fatal(err)
						}
						if pkg.Error != nil || len(pkg.DepsErrors) > 0 {
							t.Fatalf("%s native errors: %s", platform, output)
						}
						if pkg.Module != nil && pkg.Module.Path == "example.com/provider" {
							path, err := filepath.Rel(root, pkg.Dir)
							if err != nil {
								t.Fatal(err)
							}
							native[filepath.ToSlash(path)] = true
						}
					}
				}
				if !native["lib/"+pkg] {
					t.Fatal("native oracle omitted the back-only candidate")
				}
				for p := range native {
					if !slices.Contains(got.Needed, p) {
						t.Fatalf("record missed native package %s", p)
					}
				}
				manifest, err := os.ReadFile(filepath.Join(root, "go.mod"))
				if err != nil {
					t.Fatal(err)
				}
				recordWrite(t, root, "go.mod", strings.ReplaceAll(string(manifest), " example.com/remote v1.0.0\n", ""))
				missing := filepath.Join(w, "missing-package-record.json")
				if err := cmdPreparePackageRecord(context.Background(), []string{"-root", root, "-provider", "lib", "-go", goTool, "-out", missing}); err == nil {
					t.Fatal("missing root requirement accepted")
				}
				if _, err := os.Stat(missing); !os.IsNotExist(err) {
					t.Fatalf("strict failure created a record: %v", err)
				}
			})
		}
	}
}

func TestT189PreparationPublicationAndEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture needs Unix")
	}
	goTool := goRecordTool(t)
	work := recordWork(t)
	prepareEnvFixture(t, work)
	root := filepath.Join(work, "consumer")
	recordWrite(t, root, "go.mod", "module example.com/consumer\n\ngo 1.27\nrequire example.com/provider v0.0.0\nreplace example.com/provider => ./lib\n")
	recordWrite(t, root, "main.go", "package main\nimport _ \"example.com/provider\"\n")
	recordWrite(t, root, "lib/go.mod", "module example.com/provider\n\ngo 1.27\n")
	recordWrite(t, root, "lib/p.go", "package provider\n")
	const sentinel = "fixture-secret-sentinel"
	t.Setenv("GOAUTH", "fixture-command "+sentinel)
	t.Setenv("GOPROXY", "file://"+sentinel+"@localhost/unused?query="+sentinel)
	t.Setenv("CGO_CFLAGS", "-DPRIVATE="+sentinel)
	prepare := func(dest string) error {
		return cmdPreparePackageRecord(context.Background(), []string{"-root", root, "-provider", "lib", "-go", goTool, "-out", dest})
	}
	entry := filepath.Join(work, "link")
	target := filepath.Join(root, "go.mod")
	old, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, entry); err != nil {
		t.Fatal(err)
	}
	if err := prepare(entry); err == nil {
		t.Fatal("existing output link accepted")
	}
	if to, err := os.Readlink(entry); err != nil || to != target {
		t.Fatalf("link changed: %q %v", to, err)
	}
	if now, err := os.ReadFile(target); err != nil || string(now) != string(old) {
		t.Fatalf("target changed: %v", err)
	}
	one := filepath.Join(work, "one")
	two := filepath.Join(work, "two")
	if err := prepare(one); err != nil {
		t.Fatal(err)
	}
	if err := prepare(two); err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(one)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(two)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) || strings.Contains(string(a), sentinel) {
		t.Fatal("record bytes leaked a sentinel or differed across scratch arenas")
	}
	r, err := needrecord.Decode(a)
	if err != nil {
		t.Fatal(err)
	}
	if r.GoEnv["GOAUTH"] != "redacted" || r.GoEnv["GOPROXY"] != "redacted" || r.GoEnv["CGO_CFLAGS"] != "redacted" || r.GoEnv["GOFLAGS"] != "" {
		t.Fatalf("unexpected environment projection: %+v", r.GoEnv)
	}
}

func TestT189CallerFileOpenRecordsOnlyNamedInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("descriptor no-follow opener is unavailable")
	}
	work := recordWork(t)
	recordWrite(t, work, "record.json", "{}")
	recordWrite(t, work, "beside.json", "not a requested file")
	original := openNeedsInput
	t.Cleanup(func() { openNeedsInput = original })
	opened := map[string]int{}
	openNeedsInput = func(kind needsInputKind, name string) (*os.File, error) {
		opened[name]++
		return original(kind, name)
	}
	file := filepath.Join(work, "record.json")
	v := readNeedsPackageRecord(file)
	if v.Stopper != "" || string(v.Bytes) != "{}" || opened[file] != 1 || len(opened) != 1 {
		t.Fatalf("wrong caller-file acquisition: %+v, %v", v, opened)
	}
	for i := range 5 {
		link := filepath.Join(work, fmt.Sprintf("record-link-%d", i))
		if err := os.Symlink(file, link); err != nil {
			t.Fatal(err)
		}
		got := readNeedsPackageRecord(link)
		if got.Stopper != needrecord.Symlink || len(got.Bytes) != 0 || opened[link] != 1 {
			t.Fatalf("linked record: %+v, %v", got, opened)
		}
	}
}
