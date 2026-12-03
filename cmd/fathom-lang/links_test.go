package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"testing/iotest"
	"time"
)

func TestLinksJSONGolden(t *testing.T) {
	const root = "testdata/links"
	out, errw, code := runCmd(t, "links", "-root", root, "-family", "docker-compose")
	if code != 0 || errw != "" {
		t.Fatalf("links exit %d: %s", code, errw)
	}
	checkGolden(t, "links.json", []byte(out))
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
	again, _, code := runCmd(t, "links", "-root", root)
	if code != 0 || again != out {
		t.Fatalf("unfiltered exit %d: %s", code, again)
	}
	if out, _, code := runCmd(t, "links", "-family", "invalid"); code != 2 || out != "" {
		t.Fatalf("unknown family exit %d: %s", code, out)
	}
	if _, _, code := runCmd(t, "links", "compose.yaml"); code != 2 {
		t.Fatalf("positional argument exit %d", code)
	}
}

func TestLinksChecksSchema(t *testing.T) {
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	check := schemaChecker(t, "links", []byte(schema))
	const start = `{"schema_version":1,"files_read":2,"skipped":[],"links":[{
		"family":"github-actions","edge":"calls_workflow","strategy":"repo-root","line":3,
		"from":{"path":"caller.yml","key":"caller.run"},`
	const end = `}]}`
	const linked = `"status":"linked","to":{"path":"callee.yml","key":"callee.Callee"},`
	const checks = `"checks":[{"subject":"input","name":"example","outcome":"matched"}]`
	if err := check([]byte(start + linked + checks + end)); err != nil {
		t.Fatalf("linked check: %v", err)
	}
	for _, row := range []string{
		`"status":"unknown","to":null,"reason":"remote",` + checks,
		linked + strings.Replace(checks, "matched", "unsupported", 1),
		linked + strings.Replace(checks, `"subject":"input"`, `"subject":"input","value":"forbidden"`, 1),
	} {
		if err := check([]byte(start + row + end)); err == nil {
			t.Errorf("schema accepted %s", row)
		}
	}
}

func TestLinksWalkLimitsAreDisclosed(t *testing.T) {
	tree := fstest.MapFS{
		"b.yaml":   &fstest.MapFile{Data: []byte("b")},
		"a.yaml":   &fstest.MapFile{Data: []byte("aaaa")},
		"z.yaml":   &fstest.MapFile{Data: []byte("zz")},
		"link":     &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("a.yaml")},
		".git/obj": &fstest.MapFile{},
	}
	paths, skipped := inventoryLinks(context.Background(), tree, 5)
	if len(paths) != 3 || strings.Join(paths, ",") != "a.yaml,b.yaml,z.yaml" ||
		len(skipped) != 2 || skipped[0].Reason != "vcs-metadata" || skipped[1].Reason != "not-regular" {
		t.Fatalf("paths %v, skipped %+v", paths, skipped)
	}
	paths, skipped = inventoryLinks(context.Background(), tree, 4)
	if len(paths) != 0 || len(skipped) != 1 || skipped[0].Reason != "inventory-limit" || !skipped[0].Subtree {
		t.Fatalf("cap plus one: paths %v, skipped %+v", paths, skipped)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if paths, skipped = inventoryLinks(cancelled, tree, 5); len(paths) != 0 || len(skipped) != 1 ||
		skipped[0].Reason != "canceled" || !skipped[0].Subtree {
		t.Fatalf("cancelled: paths %v, skipped %+v", paths, skipped)
	}

	root := t.TempDir()
	for name, file := range tree {
		if file.Mode.IsRegular() && !strings.Contains(name, "/") {
			if err := os.WriteFile(filepath.Join(root, name), file.Data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	_, skips, filesRead := readTreeFiles(context.Background(), repo, linkLimits{entries: 5, files: 2, bytes: 5, fileBytes: 4}, 4<<30)
	if filesRead != 2 || len(skips) != 3 || skips[2].Path != "z.yaml" || skips[2].Reason != "file-limit" {
		t.Fatalf("file limit: read %d, skipped %+v", filesRead, skips)
	}
	_, skips, filesRead = readTreeFiles(context.Background(), repo, linkLimits{entries: 5, files: 5, bytes: 4, fileBytes: 4}, 4<<30)
	if filesRead != 1 || len(skips) != 3 || skips[1].Reason != "byte-limit" || skips[2].Reason != "byte-limit" {
		t.Fatalf("byte limit: read %d, skipped %+v", filesRead, skips)
	}
}

func TestLinksDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside.yaml"), filepath.Join(root, "compose.yaml")); err != nil {
		t.Fatal(err)
	}
	out, _, code := runCmd(t, "links", "-root", root)
	var report linksReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || code != 1 || report.FilesRead != 0 ||
		len(report.Skipped) != 1 || report.Skipped[0].Reason != "not-regular" {
		t.Fatalf("symlink exit %d, report %s (decode: %v)", code, out, err)
	}
}

func TestLinksCLIComposeIncludeSourcePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the relative colon control is a valid Unix filename")
	}
	root := t.TempDir()
	write(t, root, "compose.yaml", `include:
  - ../outside/compose.yaml
  - '\nested\compose.extra.yaml'
  - ./nested/compose.release:qa.yaml
services:
  worker:
    image: example/worker:1
`)
	const callee = "services:\n  helper:\n    image: example/helper:1\n"
	write(t, root, "nested/compose.extra.yaml", callee)
	write(t, root, "nested/compose.release:qa.yaml", callee)
	out, stderr, code := runCmd(t, "links", "-root", root)
	if code != 0 {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	var report linksReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Links) != 3 {
		t.Fatalf("links output %s (decode: %v)", out, err)
	}
	for i := 0; i < 2; i++ {
		link := report.Links[i]
		if link.Line != i+2 || link.Status != "unknown" || link.Reason != "target-not-in-tree" || link.To != nil {
			t.Errorf("out-of-tree include: %+v", link)
		}
	}
	if link := report.Links[2]; link.Line != 4 || link.Status != "linked" || link.To == nil ||
		link.To.Path != "nested/compose.release:qa.yaml" {
		t.Errorf("relative colon include: %+v", link)
	}
}

func TestLinksDeadlineDisclosesStalledParser(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package a\n")
	write(t, root, "fault-hang.txt", "x\n")
	write(t, root, "z.go", "package z\n")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var out, stderr bytes.Buffer
	code := run(ctx, []string{"links", "-root", root}, strings.NewReader(""), &out, &stderr)
	var report linksReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || code != 1 || report.FilesRead != 1 ||
		len(report.Skipped) != 2 || report.Skipped[0] != (linkSkip{Path: "fault-hang.txt", Reason: "time-limit"}) ||
		report.Skipped[1] != (linkSkip{Path: "z.go", Reason: "time-limit"}) {
		t.Fatalf("links exit %d: %s\n%s (decode: %v)", code, stderr.String(), out.String(), err)
	}
}

func TestLinksRootErrorOmitsHostPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing-root")
	_, err := os.OpenRoot(root)
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("root fixture: %v", err)
	}
	out, stderr, code := runCmd(t, "links", "-root", root)
	if code != 1 || out != "" || strings.Contains(stderr, root) || !strings.Contains(stderr, pathErr.Err.Error()) {
		t.Fatalf("links exit %d: %s\n%s", code, stderr, out)
	}
}

func TestLinksByteBudgetChargesDiscardedReads(t *testing.T) {
	budget := linkByteBudget{remaining: 11, perFile: 4}
	grown := strings.NewReader("abcdef")
	stat := func() (int64, error) { return 6, nil }
	if data, err := budget.read(grown, stat); data != nil || !errors.Is(err, errPathFilterSize) ||
		budget.remaining != 6 || grown.Len() != 1 {
		t.Fatalf("growing file: %q, %v, budget %d, unread %d", data, err, budget.remaining, grown.Len())
	}

	broken := errors.New("read failed")
	partial := io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(broken))
	if data, err := budget.read(partial, stat); data != nil || !errors.Is(err, broken) || budget.remaining != 4 {
		t.Fatalf("partial read: %q, %v, budget %d", data, err, budget.remaining)
	}

	next := strings.NewReader("12345")
	stat = func() (int64, error) { return 5, nil }
	if data, err := budget.read(next, stat); data != nil || !errors.Is(err, errLinksByteLimit) ||
		budget.remaining != 0 || next.Len() != 1 {
		t.Fatalf("tree cap: %q, %v, budget %d, unread %d", data, err, budget.remaining, next.Len())
	}

	budget.remaining = 4
	stat = func() (int64, error) { return 4, nil }
	if data, err := budget.read(strings.NewReader("1234"), stat); string(data) != "1234" || err != nil || budget.remaining != 0 {
		t.Fatalf("exact fit: %q, %v, budget %d", data, err, budget.remaining)
	}
}
