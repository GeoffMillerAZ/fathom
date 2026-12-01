package depbench

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

func TestGODNativeImportScoring(t *testing.T) {
	target := deps.Edge{Kind: deps.KindImport, Raw: "example.org/lib/pkg", To: "go:example.org/lib+example.org/lib/pkg", Resolution: deps.ResolvedExternal, Version: "v1.2.3"}
	standard := deps.Edge{Kind: deps.KindImport, Raw: "fmt", To: "go:fmt", Resolution: "runtime"}
	truth := []TruthEdge{
		{Kind: deps.KindImport, Raw: target.Raw, Resolution: deps.ResolvedExternal, To: "go:" + target.Raw,
			NativeImport: &GoImport{Package: target.Raw, Module: "example.org/lib", Version: "v1.2.3"}},
		{Kind: deps.KindImport, Raw: standard.Raw, Resolution: deps.ResolvedExternal, To: "go:fmt",
			NativeImport: &GoImport{Package: "fmt", Standard: true}},
	}
	test := func(t *testing.T, edges []deps.Edge, wantWrong, wantInconclusive int) {
		t.Helper()
		o := Observation{
			Files: []deps.FileDeps{{Path: "a.go", Complete: true, Edges: edges}},
			Truth: []TruthFile{{Path: "a.go", Edges: truth}},
		}
		got := GODScore(o, nil)
		if got.Wrong != wantWrong || got.B2Inconclusive != wantInconclusive || got.B2 != (wantWrong == 0 && wantInconclusive == 0) {
			t.Fatalf("B2=%t wrong=%d inconclusive=%d, want %d wrong and %d inconclusive",
				got.B2, got.Wrong, got.B2Inconclusive, wantWrong, wantInconclusive)
		}
	}
	t.Run("agree", func(t *testing.T) { test(t, []deps.Edge{target, standard}, 0, 0) })
	t.Run("wrong-version", func(t *testing.T) {
		wrong := target
		wrong.Version = "v1.2.4"
		test(t, []deps.Edge{wrong, standard}, 1, 0)
	})
	t.Run("wrong-module", func(t *testing.T) {
		wrong := target
		wrong.To = "go:example.org/lib/pkg+example.org/lib/pkg"
		test(t, []deps.Edge{wrong, standard}, 1, 0)
	})
	t.Run("wrong-package", func(t *testing.T) {
		wrong := standard
		wrong.To = "go:strings"
		test(t, []deps.Edge{target, wrong}, 1, 0)
	})
	t.Run("missing-runtime", func(t *testing.T) { test(t, []deps.Edge{target}, 1, 0) })
	t.Run("native-identity-missing", func(t *testing.T) {
		truth[0].NativeImport = nil
		test(t, []deps.Edge{target, standard}, 0, 1)
	})
}

func TestGODNativeReleasedSiblingRemainsExternal(t *testing.T) {
	if os.Getenv("FATHOM_COV_GO_CONTROL") != "1" {
		t.Skip("opt-in Go native sibling control")
	}
	const (
		modPath = "example.org/sibling"
		version = "v1.0.0"
		operand = modPath + "/pkg"
	)
	repo := t.TempDir()
	tree := map[string][]byte{
		"main/go.mod":          []byte("module example.org/main\ngo 1.26\nrequire " + modPath + " " + version + "\n"),
		"main/app.go":          []byte("package app\nimport _ \"" + operand + "\"\n"),
		"sibling/go.mod":       []byte("module " + modPath + "\ngo 1.26\n"),
		"sibling/pkg/local.go": []byte("package pkg\n"),
	}
	for name, data := range tree {
		godWriteFixtureFile(t, repo, name, data)
	}
	release := t.TempDir()
	godWriteFixtureFile(t, release, "go.mod", tree["sibling/go.mod"])
	godWriteFixtureFile(t, release, "pkg/released.go", []byte("package pkg\n"))
	proxy, cache := t.TempDir(), t.TempDir()
	proxyKey := modPath + "/@v/" + version
	godWriteFixtureFile(t, proxy, proxyKey+".mod", tree["sibling/go.mod"])
	godWriteFixtureFile(t, proxy, proxyKey+".info", []byte(`{"Version":"v1.0.0","Time":"2025-01-01T00:00:00Z"}`))
	archive, err := os.Create(filepath.Join(proxy, filepath.FromSlash(proxyKey+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	if err := zip.CreateFromDir(archive, module.Version{Path: modPath, Version: version}, release); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	goCommand := func(proxy string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = filepath.Join(repo, "main")
		cmd.Env = append(os.Environ(), "GOENV=off", "GOFLAGS=-mod=readonly -modcacherw", "GOWORK=off", "GOTOOLCHAIN=local",
			"GOPROXY="+proxy, "GOSUMDB=off", "GOTELEMETRY=off", "GOPRIVATE=", "GONOPROXY=none",
			"GOVCS=*:off", "GOMODCACHE="+cache, "CGO_ENABLED=0")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		body, err := cmd.Output()
		if err != nil {
			t.Fatalf("synthetic Go command %v failed: %v\n%s", args, err, &stderr)
		}
		return body
	}
	// Fetch a synthetic release from a file proxy, then collect truth offline.
	goCommand((&url.URL{Scheme: "file", Path: proxy}).String(), "mod", "download", modPath+"@"+version)
	decoder := json.NewDecoder(bytes.NewReader(goCommand("off", "list", "-deps", "-json", "./...")))
	var native *GoImport
	for {
		var pkg struct {
			ImportPath, Dir string
			Standard        bool
			GoFiles         []string
			Module          *struct{ Path, Version string }
		}
		err := decoder.Decode(&pkg)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if pkg.ImportPath != operand {
			continue
		}
		rel, err := filepath.Rel(cache, pkg.Dir)
		if err != nil || !filepath.IsLocal(rel) || pkg.Module == nil ||
			!slices.Contains(pkg.GoFiles, "released.go") || slices.Contains(pkg.GoFiles, "local.go") {
			t.Fatal("native listing did not bind the released package in the isolated cache")
		}
		native = &GoImport{Package: pkg.ImportPath, Standard: pkg.Standard, Module: pkg.Module.Path, Version: pkg.Module.Version}
	}
	if native == nil || native.Standard || native.Module != modPath || native.Version != version {
		t.Fatalf("native module identity = %+v", native)
	}
	o := Observation{
		Files: []deps.FileDeps{{Path: "main/app.go", Complete: true, Edges: []deps.Edge{{
			Kind: deps.KindImport, Raw: operand, To: "go:" + modPath + "+" + operand,
			Resolution: deps.ResolvedExternal, Version: version,
		}}}},
		Truth: []TruthFile{{Path: "main/app.go", Edges: []TruthEdge{{
			Kind: deps.KindImport, Raw: operand, To: "go:" + operand, Resolution: deps.ResolvedExternal,
			NativeImport: native,
		}}}},
	}
	got := GODScore(o, tree)
	if !got.B1 || !got.B2 || got.ExternalAsLocal != 0 {
		t.Fatalf("released sibling must pass B1 and B2: B1=%t B2=%t external-as-local=%d",
			got.B1, got.B2, got.ExternalAsLocal)
	}
}

func godWriteFixtureFile(t *testing.T, root, name string, data []byte) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGODInventoryRejectsPinnedLocalImportWithoutNativeTruth(t *testing.T) {
	o := Observation{Files: []deps.FileDeps{{
		Path: "a.go", Complete: true,
		Edges: []deps.Edge{{
			Kind: deps.KindImport, Raw: "example.org/owned/pkg",
			To: "go:example.org/owned+example.org/owned/pkg", Resolution: deps.ResolvedExternal, Version: "v1.0.0",
		}},
	}}}
	tree := map[string][]byte{
		"go.mod":   []byte("module example.org/owned\n"),
		"pkg/p.go": []byte("package pkg\n"),
	}
	if got := GODScore(o, tree); got.ExternalAsLocal != 1 {
		t.Fatalf("inventory-refuted external claims = %d, want 1", got.ExternalAsLocal)
	}
}
