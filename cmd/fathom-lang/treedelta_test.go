package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// deltaTree writes one fixture root. A value names its kind: "file:TEXT",
// "exec:TEXT", "link:TARGET" or "gitlink:" (a directory with a .git
// marker), and every entry is asserted with Lstat before any read.
func deltaTree(t *testing.T, entries map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, spec := range entries {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		kind, text, _ := strings.Cut(spec, ":")
		var want fs.FileMode
		switch kind {
		case "file", "exec":
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if kind == "exec" {
				if err := os.Chmod(full, 0o755); err != nil {
					t.Fatal(err)
				}
			}
		case "link":
			if err := os.Symlink(text, full); err != nil {
				t.Fatal(err)
			}
			want = fs.ModeSymlink
		case "gitlink":
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(full, ".git"), []byte("gitdir: marker\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			want = fs.ModeDir
		default:
			t.Fatalf("fixture kind %q", kind)
		}
		info, err := os.Lstat(full)
		if err != nil || info.Mode().Type() != want {
			t.Fatalf("%s is %v on disk, want %v (%v)", name, info.Mode().Type(), want, err)
		}
		if kind == "exec" && info.Mode().Perm()&0o100 == 0 || kind == "file" && info.Mode().Perm()&0o100 != 0 {
			t.Fatalf("%s: executable bit %v on disk", name, info.Mode().Perm())
		}
	}
	return root
}

func runTreeDelta(t *testing.T, oldRoot, newRoot string, extra ...string) (treeDeltaReport, int) {
	t.Helper()
	var out, errw bytes.Buffer
	code := run(context.Background(), append(append([]string{"treedelta"}, extra...), oldRoot, newRoot), strings.NewReader(""), &out, &errw)
	var report treeDeltaReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("treedelta output (exit %d, %s): %v\n%s", code, errw.String(), err, out.String())
	}
	return report, code
}

func deltaClasses(r treeDeltaReport) map[string]string {
	out := map[string]string{}
	for _, e := range r.Entries {
		out[e.Path] = e.Status
	}
	for _, m := range r.Moves {
		out[m.From], out[m.To] = "moved-from", "moved-to"
	}
	return out
}

func TestLX42TreeDeltaFixtures(t *testing.T) {
	big := strings.Repeat("x", int(lang.DefaultMaxFileBytes)+1)
	for _, tc := range []struct {
		name      string
		old, new  map[string]string
		classes   map[string]string
		residuals []view.DeltaResidual
		moves     int
		groups    int
		complete  bool
	}{
		{name: "mode-only change", old: map[string]string{"run.sh": "file:x"}, new: map[string]string{"run.sh": "exec:x"},
			classes: map[string]string{"run.sh": "changed"}, complete: true},
		{name: "file to symlink", old: map[string]string{"a": "file:b", "b": "file:x"}, new: map[string]string{"a": "link:b", "b": "file:x"},
			classes: map[string]string{"a": "changed"}, complete: true},
		{name: "symlink target edit", old: map[string]string{"l": "link:a"}, new: map[string]string{"l": "link:b"},
			classes: map[string]string{"l": "changed"}, complete: true},
		{name: "gitlink with .git marker", old: map[string]string{"vendor/mod": "gitlink:", "a": "file:x"}, new: map[string]string{"vendor/mod": "gitlink:", "a": "file:y"},
			classes:   map[string]string{"a": "changed"},
			residuals: []view.DeltaResidual{{Path: "vendor/mod", Reason: view.ResidualNestedRepo, Side: "both"}}},
		{name: "rename with edit", old: map[string]string{"a.go": "file:one"}, new: map[string]string{"b.go": "file:one!"},
			classes: map[string]string{"a.go": "removed", "b.go": "added"}, complete: true},
		{name: "rename with chmod", old: map[string]string{"a.sh": "file:one"}, new: map[string]string{"b.sh": "exec:one"},
			classes: map[string]string{"a.sh": "removed", "b.sh": "added"}, complete: true},
		{name: "rename", old: map[string]string{"a.go": "file:one"}, new: map[string]string{"dir/a.go": "file:one"},
			classes: map[string]string{"a.go": "moved-from", "dir/a.go": "moved-to"}, moves: 1, complete: true},
		{name: "exact copy of an unchanged file", old: map[string]string{"a": "file:one"}, new: map[string]string{"a": "file:one", "b": "file:one"},
			classes: map[string]string{"b": "added"}, complete: true},
		{name: "copy beside a move", old: map[string]string{"a": "file:one", "keep": "file:one"}, new: map[string]string{"b": "file:one", "keep": "file:one"},
			classes: map[string]string{"a": "removed", "b": "added"}, groups: 1, complete: true},
		{name: "identical group 2x2", old: map[string]string{"a": "file:one", "b": "file:one"}, new: map[string]string{"c": "file:one", "d": "file:one"},
			classes: map[string]string{"a": "removed", "b": "removed", "c": "added", "d": "added"}, groups: 1, complete: true},
		{name: "bracket and brace names", old: map[string]string{"[id]/x.ts": "file:a", "{a,b}.txt": "file:a", "(group)/#hash.md": "file:a"},
			new:     map[string]string{"[id]/x.ts": "file:b", "{a,b}.txt": "file:b", "(group)/#hash.md": "file:b"},
			classes: map[string]string{"[id]/x.ts": "changed", "{a,b}.txt": "changed", "(group)/#hash.md": "changed"}, complete: true},
		{name: "control-character name", old: map[string]string{"bad\tname": "file:a", "ok": "file:a"}, new: map[string]string{"ok": "file:b"},
			classes:   map[string]string{"ok": "changed"},
			residuals: []view.DeltaResidual{{Path: `"bad\tname"`, Reason: view.ResidualNameInvalid, Side: "old"}}},
		{name: "oversize file", old: map[string]string{"big": "file:" + big}, new: map[string]string{"big": "file:" + big + "y"},
			residuals: []view.DeltaResidual{{Path: "big", Reason: view.ResidualOversize, Side: "both"}}},
		{name: "both sides, one oversize", old: map[string]string{"big": "file:" + big}, new: map[string]string{"big": "file:small"},
			residuals: []view.DeltaResidual{{Path: "big", Reason: view.ResidualOversize, Side: "old"}}},
		{name: "nested repository", old: map[string]string{"sub/.git/HEAD": "file:ref", "sub/a": "file:x"}, new: map[string]string{"sub/a": "file:y"},
			residuals: []view.DeltaResidual{{Path: "sub", Reason: view.ResidualNestedRepo, Side: "old"}, {Path: "sub/a", Reason: view.ResidualNestedRepo, Side: "old"}}},
		{name: "CRLF and export-ignore attributes", old: map[string]string{".gitattributes": "file:* text eol=crlf\nskip export-ignore\n", "a.txt": "file:one\r\ntwo\r\n", "skip": "file:s"},
			new:     map[string]string{".gitattributes": "file:* text eol=crlf\nskip export-ignore\n", "a.txt": "file:one\ntwo\n", "skip": "file:s"},
			classes: map[string]string{"a.txt": "changed"}, complete: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, code := runTreeDelta(t, deltaTree(t, tc.old), deltaTree(t, tc.new))
			if tc.classes == nil {
				tc.classes = map[string]string{}
			}
			if got := deltaClasses(report); !reflect.DeepEqual(got, tc.classes) {
				t.Errorf("classes %v, want %v", got, tc.classes)
			}
			if tc.residuals == nil {
				tc.residuals = []view.DeltaResidual{}
			}
			if !reflect.DeepEqual(report.Residuals, tc.residuals) {
				t.Errorf("residuals %+v, want %+v", report.Residuals, tc.residuals)
			}
			if len(report.Moves) != tc.moves || len(report.Groups) != tc.groups {
				t.Errorf("moves %+v groups %+v", report.Moves, report.Groups)
			}
			if report.Complete != tc.complete || (code == 0) != tc.complete {
				t.Errorf("complete %v exit %d, want complete %v", report.Complete, code, tc.complete)
			}
		})
	}
}

func TestLX42TreeDeltaRefusesRoots(t *testing.T) {
	small := deltaTree(t, map[string]string{"a": "file:x"})
	many := map[string]string{}
	for i := range 4097 {
		many[fmt.Sprintf("f%04d", i)] = "file:x"
	}
	link := filepath.Join(t.TempDir(), "root")
	if err := os.Symlink(small, link); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode().Type() != fs.ModeSymlink {
		t.Fatalf("root link on disk: %v %v", info, err)
	}
	for _, tc := range []struct {
		name, old, new, side, reason string
	}{
		{"file budget", deltaTree(t, many), small, "old", "file-limit"},
		{"symlink root", small, link, "new", "not-directory"},
		{"missing root", small, filepath.Join(t.TempDir(), "absent"), "new", "unreadable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, code := runTreeDelta(t, tc.old, tc.new, "-max-files", "4096")
			refused := report.Old.Refused
			if tc.side == "new" {
				refused = report.New.Refused
			}
			if code != 1 || report.Complete || refused != tc.reason || len(report.Entries) != 0 || report.Counts.Unchanged != 0 {
				t.Fatalf("exit %d report %+v", code, report)
			}
		})
	}
}

func TestLX42TreeDeltaListUnchanged(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"a": "file:x", "b": "file:y"})
	newRoot := deltaTree(t, map[string]string{"a": "file:x", "b": "file:z"})
	plain, _ := runTreeDelta(t, oldRoot, newRoot)
	listed, _ := runTreeDelta(t, oldRoot, newRoot, "--list-unchanged")
	if plain.Old.Unchanged != nil || plain.Counts.Unchanged != 1 {
		t.Fatalf("default output counts unchanged paths only: %+v", plain)
	}
	if !reflect.DeepEqual(listed.Old.Unchanged, []string{"a"}) || !reflect.DeepEqual(listed.New.Unchanged, []string{"a"}) {
		t.Fatalf("listed %+v", listed)
	}
	var out bytes.Buffer
	if code := run(context.Background(), []string{"treedelta", oldRoot}, strings.NewReader(""), io.Discard, &out); code != 2 {
		t.Fatalf("one root is a usage error, exit %d", code)
	}
}
