package deps_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func writeReplaceFixture(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replaceFileProxy(t *testing.T, proxy string) {
	t.Helper()
	const module = "example.org/proxied"
	const version = "v1.0.0"
	prefix := module + "/@v/" + version
	manifest := "module " + module + "\n\ngo 1.22\n"
	writeReplaceFixture(t, proxy, prefix+".mod", manifest)
	writeReplaceFixture(t, proxy, prefix+".info", `{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`)
	f, err := os.Create(filepath.Join(proxy, filepath.FromSlash(prefix+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, entry := range [][2]string{{"go.mod", manifest}, {"remote/remote.go", "package remote\n"}} {
		w, err := z.Create(module + "@" + version + "/" + entry[0])
		if err == nil {
			_, err = w.Write([]byte(entry[1]))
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

func TestLX67CReplaceVendorOracle(t *testing.T) {
	if os.Getenv("FATHOM_LX67C_COUNT") != "1" {
		t.Skip("opt-in LX-67c differential: set FATHOM_LX67C_COUNT=1")
	}
	bin := os.Getenv("FATHOM_LX67C_RECORD_BINARY")
	if bin == "" {
		t.Skip("set FATHOM_LX67C_RECORD_BINARY to the built product preparer")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	goTool, err = filepath.Abs(goTool)
	if err != nil {
		t.Fatal(err)
	}
	type trial struct {
		name, kind, lhs string
		follow          bool
	}
	cases := []trial{
		{name: "plain", follow: true},
		{name: "self", follow: true},
		{name: "second", follow: true},
		{name: "nested-stopped"},
		{name: "different-module-path", follow: true},
		{name: "unrelated-version", kind: "version", lhs: "example.com/remote", follow: true},
		{name: "version-on-left"},
		{name: "no-require"},
		{name: "outside"},
		{name: "absolute"},
		{name: "backslash"},
		{name: "drive-letter"},
		{name: "symlink"},
		{name: "no-module"},
		{name: "workspace"},
		{name: "vendor"},
		{name: "consumer"},
		{name: "native-file"},
		{name: "nested-unfollowed"},
	}
	for _, module := range []struct{ name, path string }{
		{"main", "app.example/main"}, {"provider", "lib.example/provider"}, {"second", "peer.example/module"},
	} {
		cases = append(cases,
			trial{name: module.name + "-equal", kind: "version", lhs: module.path + " v0.0.1"},
			trial{name: module.name + "-prefix", kind: "version", lhs: strings.Split(module.path, "/")[0]},
			trial{name: module.name + "-child", kind: "version", lhs: module.path + "/sub"})
	}

	total := 0
	receipts := make([]map[string]any, 0, len(cases)*10)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			complete := 0
			for i := range 10 {
				total++
				work := t.TempDir()
				root := filepath.Join(work, "consumer")
				cache := filepath.Join(work, "modcache")
				proxy := filepath.Join(work, "proxy")
				pkg := fmt.Sprintf("p%d", i)
				const app = "app.example/main"
				const lib = "lib.example/provider"
				const peer = "peer.example/module"
				opt := deps.NeedsOptions{Provider: "lib"}
				manifest := "module " + app + "\n\ngo 1.22\n\nrequire " + lib + " v0.0.0\n"
				replacement := "replace " + lib + " => ./lib\n"
				appImports := "import _ \"" + lib + "/" + pkg + "\"\n"
				libImports := ""
				libModule := lib
				write := func(name, body string) { writeReplaceFixture(t, root, name, body) }
				addPeer := func(module, dir string) {
					manifest += "require " + module + " v0.0.0\nreplace " + module + " => ./" + dir + "\n"
					write(dir+"/go.mod", "module "+module+"\ngo 1.22\n")
					write(dir+"/peer.go", "package peer\n")
					libImports += "import _ \"" + module + "\"\n"
				}
				switch c.name {
				case "self":
					manifest += "replace " + app + " => .\n"
				case "second":
					addPeer(peer, "peer")
				case "nested-stopped":
					addPeer(lib+"/nested", "lib/nested")
				case "different-module-path":
					libModule = "elsewhere.example/declared"
				case "version-on-left":
					replacement = "replace " + lib + " v0.0.0 => ./lib\n"
				case "no-require":
					manifest = "module " + app + "\ngo 1.22\n"
				case "outside", "absolute":
					target := "../outside"
					if c.name == "absolute" {
						target = filepath.ToSlash(filepath.Join(work, "outside"))
					}
					replacement = "replace " + lib + " => " + target + "\n"
					writeReplaceFixture(t, work, "outside/go.mod", "module "+lib+"\ngo 1.22\n")
					writeReplaceFixture(t, work, "outside/"+pkg+"/pkg.go", "package p\n")
				case "backslash":
					replacement = "replace " + lib + " => `./lib\\sub`\n"
				case "drive-letter":
					replacement = "replace " + lib + " => C:/lib\n"
				case "symlink":
					write("lib/go.mod", "module "+lib+"\ngo 1.22\n")
					if err := os.Symlink("lib", filepath.Join(root, "link")); err != nil {
						t.Fatal(err)
					}
					replacement = "replace " + lib + " => ./link\n"
				case "workspace":
					write("go.work", "go 1.22\nuse .\n")
				case "vendor":
					write("vendor/control.txt", "root vendor directory")
				case "consumer":
					opt.Consumer = []string{"."}
				case "native-file":
					write("lib/"+pkg+"/unused.h", "/* companion */\n")
				case "nested-unfollowed":
					write("lib/nested/go.mod", "module "+lib+"/nested\ngo 1.22\n")
					write("lib/nested/peer.go", "package peer\n")
					libImports = "import _ \"" + lib + "/nested\"\n"
				}
				filled := false
				goenv := append(os.Environ(), "GOENV=off", "GOWORK=off", "GOFLAGS=", "GOPROXY=off", "GOSUMDB=off", "GONOPROXY=none", "GOAUTH=off", "GOTOOLCHAIN=local", "GOMODCACHE="+cache)
				if c.kind == "version" {
					if strings.HasPrefix(c.name, "second-") {
						addPeer(peer, "peer")
					}
					replaceFileProxy(t, proxy)
					if c.follow {
						manifest += "require " + c.lhs + " v1.0.0\n"
						appImports += "import _ \"" + c.lhs + "/remote\"\n"
					}
					manifest += "replace " + c.lhs + " => example.org/proxied v1.0.0\n"
					cmd := exec.Command("go", "mod", "download", "-modcacherw", "-json", "example.org/proxied@v1.0.0")
					cmd.Dir = work
					cmd.Env = append(slices.Clone(goenv), "GOPROXY=file://"+filepath.ToSlash(proxy))
					output, err := cmd.Output()
					if err != nil {
						t.Fatalf("file proxy: %v\n%s", err, output)
					}
					var download struct{ Sum, GoModSum string }
					if err := json.Unmarshal(output, &download); err != nil || download.Sum == "" || download.GoModSum == "" {
						t.Fatalf("file proxy checksums: %v\n%s", err, output)
					}
					write("go.sum", "example.org/proxied v1.0.0 "+download.Sum+"\n"+
						"example.org/proxied v1.0.0/go.mod "+download.GoModSum+"\n")
					filled = true
				}
				write("go.mod", manifest+replacement)
				write("app.go", "package app\n"+appImports)
				if c.name != "no-module" {
					write("lib/go.mod", "module "+libModule+"\ngo 1.22\n")
				}
				write("lib/"+pkg+"/pkg.go", "package p\n"+libImports)
				write("lib/unused/unused.go", "package unused\n")

				if c.follow {
					record := filepath.Join(work, "package-record.json")
					prepare := exec.Command(bin, "prepare-package-record", "-root", root, "-provider", opt.Provider, "-go", goTool, "-out", record)
					prepare.Env = goenv
					if output, err := prepare.CombinedOutput(); err != nil {
						t.Fatalf("prepare record: %v\n%s", err, output)
					}
					data, err := os.ReadFile(record)
					if err != nil {
						t.Fatal(err)
					}
					opt.PackageRecord = &deps.NeedsPackageRecordInput{Bytes: data}
				}
				report, readErr := deps.Needs(context.Background(), os.DirFS(root), opt)
				cmd := exec.Command("go", "mod", "vendor")
				cmd.Dir, cmd.Env = root, append(goenv, "GOFLAGS=-mod=mod")
				nativeOut, nativeErr := cmd.CombinedOutput()
				var want []string
				if nativeErr == nil {
					contents, err := os.ReadFile(filepath.Join(root, "vendor", "modules.txt"))
					if err != nil {
						t.Fatal(err)
					}
					own := false
					for line := range strings.SplitSeq(string(contents), "\n") {
						if strings.HasPrefix(line, "# ") {
							fields := strings.Fields(line)
							own = len(fields) >= 2 && fields[1] == lib
						} else if own && strings.HasPrefix(line, lib+"/") {
							want = append(want, opt.Provider+strings.TrimPrefix(line, lib))
						}
					}
				}
				receipts = append(receipts, map[string]any{"kind": c.name, "case": i, "proxy_filled": filled, "native_exit": cmd.ProcessState.ExitCode(),
					"vendored": want, "needed": report.Needed, "complete": report.Complete, "stoppers": report.Stoppers})
				if c.name == "nested-stopped" && !slices.ContainsFunc(report.Stoppers, func(s deps.NeedsStopper) bool {
					return s.Cause == deps.NeedsLocalReplacementUnderProvider
				}) {
					t.Errorf("case %d: missing nested replacement stopper: %v", i, report.Stoppers)
				}
				if nativeErr != nil && report.Complete {
					t.Errorf("case %d: false complete on native refusal: %s", i, nativeOut)
				}
				if c.follow && nativeErr == nil {
					if readErr != nil || !report.Complete || !slices.Equal(report.Needed, want) {
						t.Errorf("case %d: native %v differs from %v, stoppers %v, input error %v", i, want, report.Needed, report.Stoppers, readErr)
					} else {
						complete++
					}
				} else if c.name != "different-module-path" && (readErr != nil || report.Complete || len(report.Stoppers) == 0) {
					t.Errorf("case %d: expected report with stopper, got error %v, complete %v and %+v", i, readErr, report.Complete, report.Stoppers)
				}
			}
			if c.follow && c.name != "different-module-path" && complete != 10 {
				t.Errorf("%d complete cases, want 10", complete)
			}
		})
	}
	if total < 200 {
		t.Fatalf("only %d cases", total)
	}
	lx67Write(t, "lx67c-a4.json", map[string]any{"cases": total, "receipts": receipts})
}
