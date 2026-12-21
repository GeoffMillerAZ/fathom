package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

const t204Manifest = "module example.com/consumer\n\ngo 1.27\nrequire example.com/provider v0.0.0\nreplace example.com/provider => ./lib\n"

func t204Roots(t *testing.T, work, manifest, imports string) string {
	t.Helper()
	root := filepath.Join(work, "consumer")
	recordWrite(t, root, "go.mod", manifest)
	recordWrite(t, root, "main.go", "package main\n"+imports+"\nfunc main() {}\n")
	recordWrite(t, root, "lib/go.mod", "module example.com/provider\n\ngo 1.27\n")
	recordWrite(t, root, "lib/direct/p.go", "package direct\n")
	recordWrite(t, root, "lib/unused/p.go", "package unused\n")
	return root
}

func t204Prepare(t *testing.T, root, provider, tool, output string) error {
	t.Helper()
	return cmdPreparePackageRecord(context.Background(), []string{"-root", root, "-provider", provider, "-go", tool, "-out", output})
}

func t204Peer(t *testing.T, root, dir, module string) {
	t.Helper()
	recordWrite(t, root, dir+"/go.mod", "module "+module+"\n\ngo 1.27\n")
	recordWrite(t, root, dir+"/p.go", "package peer\n")
}

func TestT204ReplacementControls(t *testing.T) {
	tool := goRecordTool(t)
	const providerImport = "import _ \"example.com/provider/direct\"\n"
	for _, shape := range []string{"consumer", "provider", "outside", "two-deep", "unused", "equal", "ancestor", "positive"} {
		for i := range 5 {
			t.Run(fmt.Sprintf("%s/%d", shape, i), func(t *testing.T) {
				work := recordWork(t)
				prepareEnvFixture(t, work)
				module := fmt.Sprintf("example.com/peer%d", i)
				peerImport := fmt.Sprintf("import _ %q\n", module)
				target, provider, imports := fmt.Sprintf("lib/peer%d", i), "lib", providerImport
				switch shape {
				case "consumer":
					imports += peerImport
				case "outside":
					imports += "import _ \"example.com/remote\"\n"
				case "two-deep":
					target = fmt.Sprintf("lib/sub/peer%d", i)
				case "equal":
					target = "lib"
				case "ancestor":
					provider = "lib/direct"
				case "positive":
					target = fmt.Sprintf("peer%d", i)
					imports += peerImport
				}
				manifest := t204Manifest + "require " + module + " v0.0.0\nreplace " + module + " => ./" + target + "\n"
				if shape == "outside" {
					manifest += "require example.com/remote v1.0.0\n"
				}
				root := t204Roots(t, work, manifest, imports)
				if shape != "equal" {
					t204Peer(t, root, target, module)
				}
				if shape == "provider" || shape == "two-deep" {
					recordWrite(t, root, "lib/direct/p.go", "package direct\n"+peerImport)
				}
				if shape == "outside" {
					proxy := filepath.Join(work, "proxy")
					t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: filepath.ToSlash(proxy)}).String())
					recordProxy(t, proxy, "module example.com/remote\n\ngo 1.27\n", "package remote\n"+peerImport)
					runRecordGo(t, tool, root, "", "mod", "download", "-modcacherw", "example.com/remote")
				}
				recordPath := filepath.Join(work, "record.json")
				err := t204Prepare(t, root, provider, tool, recordPath)
				if shape == "equal" || shape == "ancestor" {
					var bad usageError
					if !errors.As(err, &bad) {
						t.Fatalf("preparer accepted ambiguous selector: %v", err)
					}
					if _, err := deps.Needs(context.Background(), os.DirFS(root), deps.NeedsOptions{Provider: provider}); !errors.Is(err, deps.ErrNeedsInput) {
						t.Fatalf("reader accepted ambiguous selector: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				evidence := readNeedsPackageRecord(recordPath)
				if shape == "positive" {
					got, err := deps.Needs(context.Background(), os.DirFS(root), deps.NeedsOptions{Provider: provider, PackageRecord: evidence})
					decoded, decodeErr := needrecord.Decode(evidence.Bytes)
					if decodeErr != nil {
						t.Fatal(decodeErr)
					}
					rows, errRows := needrecord.Rows(decoded.Modules, "example.com/provider")
					if err != nil || errRows != nil || !got.Complete || len(rows) != 1 || rows[0].Dir != "direct" || !slices.Equal(got.Needed, []string{"lib/direct"}) {
						t.Fatalf("positive report: %v, rows %v, %v, report %+v", err, rows, errRows, got)
					}
					reduced := t204Roots(t, filepath.Join(work, "reduced"), manifest, imports)
					t204Peer(t, reduced, target, module)
					if err := os.RemoveAll(filepath.Join(reduced, "lib/unused")); err != nil {
						t.Fatal(err)
					}
					for _, native := range []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64"} {
						full := runRecordGo(t, tool, root, native, "list", "-mod=readonly", "-deps", ".")
						trimmed := runRecordGo(t, tool, reduced, native, "list", "-mod=readonly", "-deps", ".")
						if !bytes.Equal(full, trimmed) {
							t.Fatalf("%s differs after narrowing", native)
						}
					}
					return
				}
				inputs := []*deps.NeedsPackageRecordInput{nil, evidence}
				if shape == "outside" {
					inputs = inputs[1:]
				}
				for _, record := range inputs {
					got, err := deps.Needs(context.Background(), os.DirFS(root), deps.NeedsOptions{Provider: provider, PackageRecord: record})
					if err != nil || got.Complete || !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool {
						return s.Cause == deps.NeedsLocalReplacementUnderProvider && s.Raw == module && s.File == "go.mod" && s.Line > 0
					}) {
						t.Fatalf("record %v, error %v, stoppers %+v", record != nil, err, got.Stoppers)
					}
					for _, dir := range got.Needed {
						if dir == target || strings.HasPrefix(dir, target+"/") {
							t.Fatalf("stopped replacement entered the needed set: %s", dir)
						}
					}
				}
			})
		}
	}
}

func TestT204PreparationFailuresPreservePriorRecord(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Go invocation recorder uses a POSIX shell")
	}
	tool := goRecordTool(t)
	for _, test := range []struct{ name, message string }{
		{"missing-proxy", "module lookup disabled by GOPROXY=off"},
		{"checksum", "checksum mismatch"},
		{"missing-import", "no required module provides package"},
		{"newer-go", "requires go >="},
		{"ambiguous-import", "ambiguous import: found package"},
	} {
		t.Run(test.name, func(t *testing.T) {
			work := recordWork(t)
			prepareEnvFixture(t, work)
			manifest, imports := t204Manifest, "import _ \"example.com/provider/direct\"\n"
			switch test.name {
			case "missing-proxy", "checksum":
				manifest += "require example.com/remote v1.0.0\n"
				imports += "import _ \"example.com/remote\"\n"
			case "missing-import":
				imports += "import _ \"example.net/notprovided\"\n"
			case "newer-go":
				manifest = strings.Replace(manifest, "go 1.27", "go 1.999.0", 1)
			case "ambiguous-import":
				manifest += "require example.com/provider/direct v0.0.0\nreplace example.com/provider/direct => ./peer\n"
			}
			root := t204Roots(t, work, manifest, imports)
			switch test.name {
			case "missing-proxy", "checksum":
				proxy := filepath.Join(work, "proxy")
				recordProxy(t, proxy, "module example.com/remote\n\ngo 1.27\n", "package remote\n")
				t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: filepath.ToSlash(proxy)}).String())
				data := runRecordGo(t, tool, root, "", "mod", "download", "-modcacherw", "-json", "example.com/remote")
				var sum struct{ Sum, GoModSum string }
				if err := json.Unmarshal(data, &sum); err != nil || sum.Sum == "" || sum.GoModSum == "" {
					t.Fatalf("seed checksums: %v", err)
				}
				t.Setenv("GOMODCACHE", filepath.Join(work, "cold-cache"))
				if test.name == "missing-proxy" {
					t.Setenv("GOPROXY", "off")
				} else {
					sum.Sum = "h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
				}
				recordWrite(t, root, "go.sum", "example.com/remote v1.0.0 "+sum.Sum+"\nexample.com/remote v1.0.0/go.mod "+sum.GoModSum+"\n")
			case "ambiguous-import":
				t204Peer(t, root, "peer", "example.com/provider/direct")
			}
			previous := "prior record bytes\x00\n"
			output := filepath.Join(work, "record.json")
			recordWrite(t, work, "record.json", previous)
			recorder := filepath.Join(work, "go-recorder")
			audit := filepath.Join(work, "go-invocations")
			t.Setenv("T204_AUDIT_GO", tool)
			t.Setenv("T204_AUDIT_LOG", audit)
			script := "#!/bin/sh\nprintf '%s\\t%s %s\\n' \"$(pwd -P)\" \"${1-}\" \"${2-}\" >> \"$T204_AUDIT_LOG\"\nexec \"$T204_AUDIT_GO\" \"$@\"\n"
			if err := os.WriteFile(recorder, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			err := t204Prepare(t, root, "lib", recorder, output)
			var toolErr *exec.ExitError
			if !errors.As(err, &toolErr) || !strings.Contains(err.Error(), test.message) {
				t.Fatalf("want Go subprocess failure %q, got %v", test.message, err)
			}
			got, err := os.ReadFile(output)
			if err != nil || string(got) != previous {
				t.Fatalf("prior record changed: %v, %q", err, got)
			}
			invocations, err := os.ReadFile(audit)
			if err != nil {
				t.Fatal(err)
			}
			var copied string
			for line := range strings.SplitSeq(string(invocations), "\n") {
				dir, verb, ok := strings.Cut(line, "\t")
				if ok && verb == "mod vendor" && dir != root && filepath.Base(dir) == "consumer" {
					copied = dir
				}
			}
			if copied == "" {
				t.Fatalf("Go did not run strict vendor in the copy: %s", invocations)
			}
			t.Logf("Go exited %d with %q in %s; prior output preserved", toolErr.ExitCode(), test.message, copied)
		})
	}
}
