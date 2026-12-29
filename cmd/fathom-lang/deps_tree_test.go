package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestDepsTreeMatchesExplicitValuesAndBindsCompanion(t *testing.T) {
	root := filepath.Join("testdata", "deps-tree")
	companionPath := filepath.Join(t.TempDir(), "companion.json")
	args := []string{"deps", "-tree", "-root", root, "-commit", "caller-commit", "-companion", companionPath}
	transport, stderr, code := runCmd(t, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("deps -tree exit %d: %s", code, stderr)
	}
	var doc struct {
		SchemaVersion int             `json:"schema_version"`
		Files         []deps.FileDeps `json:"files"`
	}
	if err := json.Unmarshal([]byte(transport), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != 1 || len(doc.Files) != 4 {
		t.Fatalf("tree document schema/files = %d/%d, want 1/4", doc.SchemaVersion, len(doc.Files))
	}
	companionBytes, err := os.ReadFile(companionPath)
	if err != nil {
		t.Fatal(err)
	}
	checkOutputID(t, "deps", transport, true)
	checkOutputID(t, "deps-tree", string(companionBytes), true)
	if err := validator(t, "deps-tree")(companionBytes); err != nil {
		t.Fatalf("companion schema: %v", err)
	}
	var companion struct {
		SchemaVersion int    `json:"schema_version"`
		Root          string `json:"root"`
		Commit        struct {
			State  string `json:"state"`
			Value  string `json:"value"`
			Source string `json:"source"`
		} `json:"commit"`
		TransportKind   string   `json:"transport_kind"`
		TransportSHA256 string   `json:"transport_sha256"`
		Files           []string `json:"files"`
		Skipped         []struct {
			Path    string `json:"path"`
			Reason  string `json:"reason"`
			Subtree bool   `json:"subtree"`
		} `json:"skipped"`
		Readers []struct {
			ID       string      `json:"id"`
			Measured bool        `json:"measured"`
			Kinds    []deps.Kind `json:"kinds"`
		} `json:"readers"`
	}
	if err := json.Unmarshal(companionBytes, &companion); err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "deps-tree-companion.json", companionBytes)
	wantDigest := sha256.Sum256([]byte(transport))
	if companion.SchemaVersion != 1 || companion.Root != root || companion.TransportKind != "deps" ||
		companion.TransportSHA256 != hex.EncodeToString(wantDigest[:]) {
		t.Fatalf("tree companion header/digest mismatch: %+v", companion)
	}
	if companion.Commit.State != "asserted" || companion.Commit.Source != "caller" || companion.Commit.Value != "caller-commit" {
		t.Fatalf("tree companion commit assertion = %+v", companion.Commit)
	}
	if len(companion.Skipped) != 0 || !reflect.DeepEqual(companion.Files, []string{"README.md", "go.mod", "lib/lib.go", "main.go"}) {
		t.Fatalf("tree companion files/skips = %v/%v", companion.Files, companion.Skipped)
	}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	wantReaders := reader.Dialects()
	if len(companion.Readers) != len(wantReaders) {
		t.Fatalf("reader table has %d dialects, want %d", len(companion.Readers), len(wantReaders))
	}
	for i, got := range companion.Readers {
		want := wantReaders[i]
		if got.ID != want.ID || got.Measured != want.Measured || !reflect.DeepEqual(got.Kinds, want.Kinds) {
			t.Errorf("reader table row %d = %+v, want Reader.Dialects row %+v", i, got, want)
		}
	}
	for _, file := range doc.Files {
		explicit, errw, status := runCmd(t, "deps", "-root", root, file.Path)
		if status != 0 || errw != "" {
			t.Fatalf("explicit deps read %q exit %d: %s", file.Path, status, errw)
		}
		var explicitDoc struct {
			Files []deps.FileDeps `json:"files"`
		}
		if err := json.Unmarshal([]byte(explicit), &explicitDoc); err != nil {
			t.Fatal(err)
		}
		if len(explicitDoc.Files) != 1 || !reflect.DeepEqual(file, explicitDoc.Files[0]) {
			t.Errorf("tree value for %q differs from explicit deps value\ntree: %+v\nexplicit: %+v", file.Path, file, explicitDoc.Files)
		}
	}
	againPath := filepath.Join(t.TempDir(), "companion.json")
	again, againErr, againCode := runCmd(t, "deps", "-tree", "-root", root, "-commit", "caller-commit", "-companion", againPath)
	if againCode != 0 || againErr != "" || again != transport {
		t.Fatalf("repeat tree transport differs (exit %d): %s", againCode, againErr)
	}
	againCompanion, err := os.ReadFile(againPath)
	if err != nil || !reflect.DeepEqual(againCompanion, companionBytes) {
		t.Fatalf("repeat tree companion differs (%v)", err)
	}
}

func TestDepsTreeExportsEveryLimitSkip(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"a.go":  "package a\nfunc A() {}\n",
		"b.go":  "package a\nfunc B() {}\n",
		"c.txt": "more than one byte\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name   string
		limits linkLimits
		cancel bool
		want   string
	}{
		{"file", linkLimits{entries: 100, files: 1, bytes: 1 << 20, fileBytes: 1 << 20}, false, "file-limit"},
		{"byte", linkLimits{entries: 100, files: 10, bytes: 1, fileBytes: 1 << 20}, false, "byte-limit"},
		{"inventory", linkLimits{entries: 1, files: 10, bytes: 1 << 20, fileBytes: 1 << 20}, false, "inventory-limit"},
		{"canceled", linkLimits{entries: 100, files: 10, bytes: 1 << 20, fileBytes: 1 << 20}, true, "canceled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var afterInventory func()
			if tc.cancel {
				afterInventory = cancel
			}
			companionPath := filepath.Join(t.TempDir(), "companion.json")
			var transport bytes.Buffer
			err := cmdDepsTreeWithLimits(ctx, root, "", false, companionPath, "", false, tc.limits, afterInventory, &transport)
			if err == nil {
				t.Fatal("incomplete tree unexpectedly succeeded")
			}
			var companion struct {
				Skipped []linkSkip `json:"skips"`
			}
			b, err := os.ReadFile(companionPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(b, &companion); err != nil {
				t.Fatal(err)
			}
			if err := validator(t, "deps-tree")(b); err != nil {
				t.Fatalf("companion schema: %v", err)
			}
			if !slices.ContainsFunc(companion.Skipped, func(skip linkSkip) bool { return skip.Reason == tc.want }) {
				t.Errorf("companion skips %v do not include %q", companion.Skipped, tc.want)
			}
		})
	}
}

func TestDepsTreeCanceledAfterInventoryKeepsRootSkipBesideVCSkip(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	companionPath := filepath.Join(t.TempDir(), "companion.json")
	var transport bytes.Buffer
	err := cmdDepsTreeWithLimits(ctx, root, "", false, companionPath, "", false,
		linkLimits{entries: 100, files: 10, bytes: 1 << 20, fileBytes: 1 << 20}, cancel, &transport)
	if err == nil {
		t.Fatal("canceled tree unexpectedly succeeded")
	}
	b, err := os.ReadFile(companionPath)
	if err != nil {
		t.Fatal(err)
	}
	var companion struct {
		Skipped []linkSkip `json:"skips"`
	}
	if err := json.Unmarshal(b, &companion); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(companion.Skipped, linkSkip{Path: ".", Reason: "canceled", Subtree: true}) {
		t.Errorf("canceled inventory has no root skip: %+v", companion.Skipped)
	}
	if !slices.Contains(companion.Skipped, linkSkip{Path: ".git", Reason: "vcs-metadata", Subtree: true}) {
		t.Errorf("canceled inventory lost its existing VCS skip: %+v", companion.Skipped)
	}
}

type deadlineErrorContext struct {
	context.Context
	done chan struct{}
	err  error
}

func (c *deadlineErrorContext) Done() <-chan struct{} { return c.done }
func (c *deadlineErrorContext) Err() error            { return c.err }

func (c *deadlineErrorContext) expire() {
	c.err = context.DeadlineExceeded
	close(c.done)
}

func TestDepsTreeDeadlineAfterInventoryKeepsRootTimeLimitBesideVCSkip(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	ctx := &deadlineErrorContext{Context: t.Context(), done: make(chan struct{})}
	tree, err := compose.ReadTree(ctx, repo, compose.ReadOptions{Kinds: compose.Kinds{Deps: true}, Reader: reader, Limits: compose.Limits{Entries: 100, Files: 10, Bytes: 1 << 20, FileBytes: 1 << 20}, AfterInventory: ctx.expire, CanceledRoot: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tree.Skipped, linkSkip{Path: ".", Reason: "time-limit", Subtree: true}) {
		t.Errorf("deadline inventory has no root time-limit skip: %+v", tree.Skipped)
	}
	if !slices.Contains(tree.Skipped, linkSkip{Path: ".git", Reason: "vcs-metadata", Subtree: true}) {
		t.Errorf("deadline inventory lost its existing VCS skip: %+v", tree.Skipped)
	}
}

func TestDepsTreeRowsCarryCompanionSkipsAndRebuild(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	companionPath := filepath.Join(t.TempDir(), "companion.json")
	var transport bytes.Buffer
	err := cmdDepsTreeWithLimits(t.Context(), root, "", true, companionPath, "", false,
		linkLimits{entries: 100, files: 1, bytes: 1 << 20, fileBytes: 1 << 20}, nil, &transport)
	if err == nil {
		t.Fatal("file limit unexpectedly succeeded")
	}
	var companion struct {
		Skipped []linkSkip `json:"skips"`
	}
	b, err := os.ReadFile(companionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &companion); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(transport.String()), "\n")
	var gotSkips []linkSkip
	for _, line := range lines {
		var row struct {
			Row     string `json:"row"`
			Path    string `json:"path"`
			Reason  string `json:"reason"`
			Subtree bool   `json:"subtree"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if err := validator(t, "deps-rows")([]byte(line)); err != nil {
			t.Fatalf("row schema: %v", err)
		}
		if row.Row == "skip" {
			gotSkips = append(gotSkips, linkSkip{Path: row.Path, Reason: row.Reason, Subtree: row.Subtree})
		}
	}
	if !reflect.DeepEqual(gotSkips, companion.Skipped) {
		t.Fatalf("skip rows differ from companion: %v != %v", gotSkips, companion.Skipped)
	}
	rebuilt, err := rebuildDeps(lines)
	if err != nil {
		t.Fatalf("skip rows prevented nested rebuild: %v", err)
	}
	var nested bytes.Buffer
	if err := cmdDepsTreeWithLimits(t.Context(), root, "", false, filepath.Join(t.TempDir(), "nested-companion.json"), "", false,
		linkLimits{entries: 100, files: 1, bytes: 1 << 20, fileBytes: 1 << 20}, nil, &nested); err == nil {
		t.Fatal("file limit unexpectedly succeeded on nested transport")
	}
	if !bytes.Equal(rebuilt, nested.Bytes()) {
		t.Fatalf("rebuilding rows changed nested transport\nrows: %s\nnested: %s", rebuilt, nested.Bytes())
	}
}

func TestDepsTreeImportChangeChangesTransportDigest(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	write := func(pkg string) {
		t.Helper()
		body := "package p\nimport \"" + pkg + "\"\nfunc f() { _ = " + pkg + ".Println }\n"
		if err := os.WriteFile(mainPath, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("fmt")
	digest := func() string {
		t.Helper()
		companionPath := filepath.Join(t.TempDir(), "companion.json")
		var transport bytes.Buffer
		if err := cmdDepsTree(t.Context(), root, "", false, companionPath, "", false, &transport); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(companionPath)
		if err != nil {
			t.Fatal(err)
		}
		var companion struct {
			Digest string `json:"transport_sha256"`
		}
		if err := json.Unmarshal(b, &companion); err != nil {
			t.Fatal(err)
		}
		return companion.Digest
	}
	first := digest()
	write("log")
	if second := digest(); second == first {
		t.Fatalf("changing one import kept transport digest %s", first)
	}
}

func TestDepsTreeMissingCommitIsUnknown(t *testing.T) {
	companionPath := filepath.Join(t.TempDir(), "companion.json")
	_, stderr, code := runCmd(t, "deps", "-tree", "-root", filepath.Join("testdata", "deps-tree"), "-companion", companionPath)
	if code != 0 || stderr != "" {
		t.Fatalf("deps -tree without asserted commit exit %d: %s", code, stderr)
	}
	b, err := os.ReadFile(companionPath)
	if err != nil {
		t.Fatal(err)
	}
	var companion struct {
		Commit struct {
			State string `json:"state"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(b, &companion); err != nil {
		t.Fatal(err)
	}
	if companion.Commit.State != "unknown" {
		t.Errorf("missing commit state = %q, want unknown", companion.Commit.State)
	}
}

func TestDepsTreeRejectsExplicitEmptyCommit(t *testing.T) {
	companionPath := filepath.Join(t.TempDir(), "companion.json")
	_, _, code := runCmd(t, "deps", "-tree", "-root", filepath.Join("testdata", "deps-tree"), "-commit", "", "-companion", companionPath)
	if code != 2 {
		t.Fatalf("explicit empty commit exit %d, want usage exit 2", code)
	}
	if _, err := os.Stat(companionPath); !os.IsNotExist(err) {
		t.Fatalf("empty commit wrote companion (stat error %v)", err)
	}
}

func TestDepsTreeSchemaCoversCompanionTags(t *testing.T) {
	doc := loadSchemaDoc(t, "deps-tree")
	properties := func(raw any) []string {
		t.Helper()
		m, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("schema properties has type %T", raw)
		}
		props, ok := m["properties"].(map[string]any)
		if !ok {
			t.Fatalf("schema properties map has type %T", m["properties"])
		}
		keys := make([]string, 0, len(props))
		for key := range props {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		return keys
	}
	if got, want := properties(doc), append(jsonTags(depsTreeCompanion{}), "schema", "tier"); !sameSet(got, want) {
		t.Errorf("deps-tree companion schema properties %v, want JSON tags %v", got, want)
	}
	props := doc["properties"].(map[string]any)
	defs := doc["$defs"].(map[string]any)
	if got, want := properties(defs["Reader"]), jsonTags(depsTreeReader{}); !sameSet(got, want) {
		t.Errorf("deps-tree reader schema properties %v, want JSON tags %v", got, want)
	}
	if got, want := properties(defs["Skip"]), jsonTags(linkSkip{}); !sameSet(got, want) {
		t.Errorf("deps-tree skip schema properties %v, want JSON tags %v", got, want)
	}
	commitSchema := props["commit"].(map[string]any)["oneOf"].([]any)
	if got, want := properties(commitSchema[1]), jsonTags(depsTreeCommit{}); !sameSet(got, want) {
		t.Errorf("deps-tree asserted commit schema properties %v, want JSON tags %v", got, want)
	}
}

func TestDepsTreeRefusesPathsAndIncompatibleFlags(t *testing.T) {
	companion := filepath.Join(t.TempDir(), "companion.json")
	cases := [][]string{
		{"-tree", "-root", ".", "-companion", companion, "file.go"},
		{"-tree", "-root", ".", "-companion", companion, "-dialect", "go"},
		{"-tree", "-root", ".", "-companion", companion, "-export"},
		{"-tree"},
		{"-root", ".", "-companion", companion},
	}
	for _, args := range cases {
		all := append([]string{"deps"}, args...)
		if _, _, code := runCmd(t, all...); code != 2 {
			t.Errorf("runCmd(%q) exit %d, want usage exit 2", args, code)
		}
	}
}
