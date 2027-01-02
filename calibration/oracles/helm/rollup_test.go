package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/loader"
)

// LX-41 uses Helm only for acceptance. ownChart supplies the location rule,
// independently of the loader's .helmignore, dependency and render behavior.
type locationUnit struct {
	ID, Kind, Key, Dir string
	Members            []string
	Complete           bool
	Incomplete         []struct{ Code string }
}

func checkLocations(units []locationUnit, want map[string][]string) error {
	seen := map[string]bool{}
	for _, u := range units {
		if u.Kind != "helm-chart" {
			continue
		}
		paths, ok := want[u.Dir]
		if !ok || seen[u.Dir] || u.Key != u.Dir || u.ID != "helm-chart:"+u.Dir {
			return fmt.Errorf("unexpected chart %q", u.ID)
		}
		if u.Complete || len(u.Incomplete) != 1 || u.Incomplete[0].Code != "chart-loads-not-read" {
			return fmt.Errorf("load claim for %q", u.ID)
		}
		if !slices.Equal(paths, u.Members) {
			return fmt.Errorf("membership mismatch for %q (%d expected, %d reported)", u.ID, len(paths), len(u.Members))
		}
		seen[u.Dir] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf("wanted %d charts, got %d", len(want), len(seen))
	}
	return nil
}

func TestLocationComparator(t *testing.T) {
	u := func(dir, name string) locationUnit {
		return locationUnit{ID: "helm-chart:" + dir, Kind: "helm-chart", Dir: dir, Key: dir, Members: []string{name}, Incomplete: []struct{ Code string }{{"chart-loads-not-read"}}}
	}
	a, b := u(".", "Chart.yaml"), u("sub", "sub/Chart.yaml")
	want := map[string][]string{".": a.Members, "sub": b.Members}
	if err := checkLocations([]locationUnit{a, b}, want); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]locationUnit{{a}, {a, a}, {a, b, b}} {
		if checkLocations(bad, want) == nil {
			t.Error("missing or duplicate chart accepted")
		}
	}
	a.Members, b.Members = b.Members, a.Members
	if checkLocations([]locationUnit{a, b}, want) == nil {
		t.Error("wrong membership accepted")
	}
}

// Copy only regular, pinned Git blobs below a chart. No checkout filters,
// links, working tree content, dependency downloads or template execution.
func projectLocations(t *testing.T, repo, revision, root string) map[string][]string {
	t.Helper()
	git := func(args ...string) []byte {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		b, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	files := map[string]string{}
	var dirs []string
	for _, row := range bytes.Split(git("ls-tree", "-rz", revision), []byte{0}) {
		if len(row) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(row), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || !fs.ValidPath(name) {
			t.Fatal("bad tree entry")
		}
		if fields[0] != "100644" && fields[0] != "100755" {
			continue
		}
		files[name] = fields[2]
		if path.Base(name) == "Chart.yaml" {
			dirs = append(dirs, path.Dir(name))
		}
	}
	if len(dirs) == 0 {
		t.Fatal("empty chart population")
	}
	want := map[string][]string{}
	var requests strings.Builder
	var names []string
	for name, oid := range files {
		if dir := ownChart(name, dirs); dir != "" {
			want[dir] = append(want[dir], name)
			names = append(names, name)
			fmt.Fprintln(&requests, oid)
		}
	}
	for _, members := range want {
		slices.Sort(members)
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = repo
	cmd.Stdin = strings.NewReader(requests.String())
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(bytes.NewReader(data))
	for _, name := range names {
		header, err := r.ReadString('\n')
		var oid, kind string
		var n int
		_, scan := fmt.Sscan(header, &oid, &kind, &n)
		if err != nil || scan != nil || kind != "blob" || oid != files[name] || n < 0 || n >= len(data) {
			t.Fatalf("bad object for %s", name)
		}
		body := make([]byte, n+1)
		if _, err := io.ReadFull(r, body); err != nil || body[n] != '\n' {
			t.Fatalf("truncated %s", name)
		}
		local, err := filepath.Localize(name)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, local)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.Write(body[:n])
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatalf("write %s: %v %v", name, err, closeErr)
		}
	}
	return want
}

func TestRollupLocations(t *testing.T) {
	repos, cli := os.Getenv("FATHOM_LX41_HELM_SUBJECTS"), os.Getenv("FATHOM_LX41_CLI")
	if repos == "" || cli == "" {
		t.Skip("requires pinned LP2-165 repositories and a standalone CLI")
	}
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
	grade := func(t *testing.T, root string, want map[string][]string, control bool) {
		t.Helper()
		accepted, graded, held := 0, 0, 0
		for dir, files := range want {
			// Dispatch on apiVersion before entering a version-specific loader.
			_, err := loader.LoadDir(filepath.Join(root, dir))
			if control && dir == "v99" && (err == nil || err.Error() != "unsupported chart version") {
				t.Fatalf("expected unsupported chart version, got %v", err)
			}
			if err == nil {
				accepted++
				graded += len(files)
			} else {
				held += len(files)
				t.Logf("refused %s", dir)
			}
		}
		t.Logf("accepted %d/%d, graded paths %d, refused paths %d", accepted, len(want), graded, held)
		if control && (accepted != 1 || held != 2) {
			t.Fatal("invalid refusal control")
		}
		b, err := exec.Command(cli, "rollup", "-root", root).Output()
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Units   []locationUnit
			Skipped []any
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc.Skipped) > 0 {
			t.Fatalf("skipped %d paths", len(doc.Skipped))
		}
		if err := checkLocations(doc.Units, want); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("refusal", func(t *testing.T) {
		root := t.TempDir()
		want := map[string][]string{}
		for _, v := range []string{"v2", "v99"} {
			if err := os.Mkdir(filepath.Join(root, v), 0700); err != nil {
				t.Fatal(err)
			}
			for file, body := range map[string]string{"Chart.yaml": "apiVersion: " + v + "\nname: same\nversion: 1.0.0\n", "values.yaml": "{}\n"} {
				if err := os.WriteFile(filepath.Join(root, v, file), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				want[v] = append(want[v], path.Join(v, file))
			}
			slices.Sort(want[v])
		}
		grade(t, root, want, true)
	})
	raw, err := os.ReadFile("../lang-library/lp2-165/subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins []struct{ Subject, Revision string }
	if err := json.Unmarshal(raw, &pins); err != nil || len(pins) != 6 {
		t.Fatal("expected the six LP2-165 pins")
	}
	for _, pin := range pins {
		t.Run(pin.Subject, func(t *testing.T) {
			root := t.TempDir()
			want := projectLocations(t, filepath.Join(repos, pin.Subject), pin.Revision, root)
			grade(t, root, want, false)
		})
	}
}
