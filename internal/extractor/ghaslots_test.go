package extractor

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const ghaSlotsFixtures = "testdata/ghaslots"

func ghaSlotsRead(t *testing.T, rel string, src []byte) DocResult {
	t.Helper()
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	got, err := x.ExtractDoorDoc("test", rel, src)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func ghaSlotKey(key string) bool {
	return strings.HasPrefix(key, "gha.workflow.env") || strings.HasPrefix(key, "gha.job.env") || strings.HasPrefix(key, "gha.step.")
}

func TestGHASlotsRead(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(ghaSlotsFixtures, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	got := ghaSlotsRead(t, ".github/workflows/ci.yml", src)
	var lines []string
	for _, f := range got.Facts {
		if ghaSlotKey(f.Key) {
			lines = append(lines, fmt.Sprintf("%s %s=%s", f.Entity, f.Key, f.Value))
		}
	}
	for _, u := range got.Unresolved {
		if ghaSlotKey(u.Edge) {
			lines = append(lines, fmt.Sprintf("%s %s ? %s", u.From, u.Edge, u.Reason))
		}
	}
	slices.Sort(lines)
	want := []string{
		"build gha.job.env.AUTO.references=github.token",
		"build gha.job.env.AUTO.value_class=secret-reference",
		"build gha.job.env.AUTO_INDEX.references=github.token",
		"build gha.job.env.AUTO_INDEX.value_class=secret-reference",
		"build gha.job.env.BOTH.mixed=true",
		"build gha.job.env.BOTH.references=A,B",
		"build gha.job.env.BOTH.value_class=secret-reference",
		"build gha.job.env.COMPUTED ? computed-secret-name",
		"build gha.job.env.COMPUTED.value_class=unknown",
		"build gha.job.env.COUNT.value_class=literal",
		"build gha.job.env.DB_PASSWORD.cleartext=true",
		"build gha.job.env.DB_PASSWORD.value_class=literal",
		"build gha.job.env.EMPTY_SECRET.value_class=literal",
		"build gha.job.env.EVENT.value_class=expression",
		"build gha.job.env.EXPR.value_class=expression",
		"build gha.job.env.FLAG.value_class=literal",
		"build gha.job.env.GITHUB_ALL ? whole-github-context",
		"build gha.job.env.GITHUB_ALL.value_class=unknown",
		"build gha.job.env.HEADER.mixed=true",
		"build gha.job.env.HEADER.references=API",
		"build gha.job.env.HEADER.value_class=secret-reference",
		"build gha.job.env.JOINED.value_class=expression",
		"build gha.job.env.NOTHING.value_class=literal",
		"build gha.job.env.QUOTED.value_class=expression",
		"build gha.job.env.STAR ? whole-secrets-context",
		"build gha.job.env.STAR.value_class=unknown",
		"build gha.job.env.WHOLE ? whole-secrets-context",
		"build gha.job.env.WHOLE.value_class=unknown",
		"build gha.step.0.with.path.value_class=literal",
		"build gha.step.0.with.token.references=PAT",
		"build gha.step.0.with.token.value_class=secret-reference",
		"build gha.step.1.env.TOKEN.cleartext=true",
		"build gha.step.1.env.TOKEN.value_class=literal",
		"build gha.step.2.env ? env-expression",
		"ci gha.workflow.env.REGION.value_class=literal",
		"ci gha.workflow.env.TOKEN.references=TOP",
		"ci gha.workflow.env.TOKEN.value_class=secret-reference",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("got\n%s", strings.Join(lines, "\n"))
	}
	out, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "WITHHELD") {
		t.Error("a written value is in the result")
	}
}

// GitHub's parser rejects the whole file for these, so no fixture holds them.
func TestGHASlotsUnparsedIsUnknown(t *testing.T) {
	for _, value := range []string{"${{ secrets. }}", "${{ matrix.os", "${{ a b }}", "${{ secrets.A }} ${{ ) }}"} {
		got := ghaSlotsRead(t, ".github/workflows/ci.yml", []byte("name: ci\non: push\njobs:\n  build:\n    runs-on: x\n    env:\n      V: '"+value+"'\n"))
		var facts, reasons []string
		for _, f := range got.Facts {
			if ghaSlotKey(f.Key) {
				facts = append(facts, f.Key+"="+f.Value)
			}
		}
		for _, u := range got.Unresolved {
			if ghaSlotKey(u.Edge) {
				reasons = append(reasons, u.Reason)
			}
		}
		if !slices.Equal(facts, []string{"gha.job.env.V.value_class=unknown"}) || !slices.Equal(reasons, []string{"unparsed-expression"}) {
			t.Errorf("%s: %v %v", value, facts, reasons)
		}
	}
}

// Every map that loses an entry to the limit says so, not only the first.
func TestGHASlotsReadLimitNamesEveryMap(t *testing.T) {
	var src strings.Builder
	src.WriteString("name: ci\non: push\nenv:\n")
	for i := range maxGHASlots + 1 {
		fmt.Fprintf(&src, "  V%d: x\n", i)
	}
	src.WriteString("jobs:\n  build:\n    runs-on: x\n    env: {A: x}\n    steps:\n      - run: x\n        with: {B: x}\n")
	var edges []string
	for _, u := range ghaSlotsRead(t, ".github/workflows/ci.yml", []byte(src.String())).Unresolved {
		if u.Reason == "read-limit" {
			edges = append(edges, u.Edge)
		}
	}
	slices.Sort(edges)
	if want := []string{"gha.job.env", "gha.step.0.with", "gha.workflow.env"}; !slices.Equal(edges, want) {
		t.Errorf("read-limit on %v, want %v", edges, want)
	}
}

type ghaNativeSlot struct {
	Entity string `json:"entity"`
	Slot   string `json:"slot"`
	Class  string `json:"class"`
}

// The truth is written by calibration/oracles/lang-library/lp2-48c: the
// entries by GitHub's workflow parser, the contexts by actionlint's.
func TestGHASlotsAgreeWithNativeParsers(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join(ghaSlotsFixtures, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var native map[string][]ghaNativeSlot
	if err := json.Unmarshal(recorded, &native); err != nil {
		t.Fatal(err)
	}
	var files []string
	err = filepath.WalkDir(ghaSlotsFixtures, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".yml") {
			files = append(files, filepath.ToSlash(strings.TrimPrefix(path, ghaSlotsFixtures+string(filepath.Separator))))
		}
		return err
	})
	if err != nil || len(files) != len(native) {
		t.Fatalf("%d fixtures, %d recorded: %v", len(files), len(native), err)
	}
	// The only fixture entries that may read unknown.
	expected := map[string]bool{
		"build gha.job.env.WHOLE": true, "build gha.job.env.STAR": true,
		"build gha.job.env.COMPUTED": true, "build gha.job.env.GITHUB_ALL": true,
	}
	for _, rel := range files {
		src, err := os.ReadFile(filepath.Join(ghaSlotsFixtures, rel))
		if err != nil {
			t.Fatal(err)
		}
		got := ghaSlotsRead(t, rel, src)
		ours := map[string]string{}
		for _, f := range got.Facts {
			if slot, ok := strings.CutSuffix(f.Key, ".value_class"); ok && ghaSlotKey(f.Key) {
				ours[f.Entity+" "+slot] = f.Value
			}
		}
		unknown := map[string]bool{}
		for _, u := range got.Unresolved {
			unknown[u.From+" "+u.Edge] = true
		}
		for _, n := range native[rel] {
			id := n.Entity + " " + n.Slot
			class, read := ours[id]
			delete(ours, id)
			switch {
			case !read:
				if !unknown[id[:strings.LastIndexByte(id, '.')]] {
					t.Errorf("%s: %s is absent without an unknown", rel, id)
				}
			case expected[id]:
				delete(expected, id)
				if class != "unknown" || !unknown[id] {
					t.Errorf("%s: %s reads %s, want unknown with its reason", rel, id, class)
				}
			case class != n.Class:
				t.Errorf("%s: %s reads %s, native %s", rel, id, class, n.Class)
			}
		}
		for id := range ours {
			t.Errorf("%s: %s is not a native entry", rel, id)
		}
	}
	for id := range expected {
		t.Errorf("%s: an expected unknown is in no fixture", id)
	}
}
