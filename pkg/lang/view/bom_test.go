package view_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestByteOrderMarkChangesNoAnswer(t *testing.T) {
	files := map[string]string{
		"package.json":             "{\"name\":\"a\",\"license\":\"MIT\",\"dependencies\":{\"x\":\"1.0.0\"}}\n",
		"Cargo.toml":               "[package]\nname = \"a\"\nlicense = \"MIT\"\n",
		"a.md":                     "---\ntitle: x\n---\n# H\n\n[l](b.md)\n",
		".mcp.json":                "{\"mcpServers\":{\"a\":{\"command\":\"x\"}}}\n",
		".claude/settings.json":    "{\"hooks\":{}}\n",
		"AGENTS.md":                "`a.md`\n",
		"compose.yaml":             "services:\n  web:\n    image: a:1\n",
		"sub/Dockerfile":           "FROM a:1\n",
		".devcontainer.json":       "{\"image\":\"a:1\"}\n",
		".vscode/tasks.json":       "{\"tasks\":[{\"label\":\"a\",\"command\":\"x\"}]}\n",
		"sub/templates/pod.yaml":   "apiVersion: v1\nkind: Pod\n",
		"sub/.cursor/rules/a.mdc":  "`../../../a.md`\n",
		".github/workflows/ci.yml": "on: push\njobs:\n  a:\n    steps:\n      - uses: a/b@v1\n",
	}
	answer := func(mark string) string {
		fsys := fstest.MapFS{}
		reader, err := lang.New()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		var read []view.FileResult
		for name, src := range files {
			fsys[name] = &fstest.MapFile{Data: []byte(mark + src)}
			body := view.WithoutByteOrderMark(name, fsys[name].Data)
			r, err := reader.Extract(context.Background(), lang.File{Path: name, Src: body})
			if err != nil {
				t.Fatal(err)
			}
			read = append(read, view.FileResult{Path: name, Src: body, Result: r})
		}
		licences := view.ReadLicences(context.Background(), fsys, view.TreeOptions{})
		var manifests []any
		for _, f := range licences.Files {
			manifests = append(manifests, f.Path, f.Manifest, f.Expressions)
		}
		out, err := json.Marshal([]any{manifests, view.ReadMCPServers(fsys), view.ReadOpenCommands(fsys),
			view.ReadInstructionPaths(fsys), view.Inventory(read)})
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if want, got := answer(""), answer("\ufeff"); got != want {
		t.Errorf("with a byte order mark:\n%s\nwithout:\n%s", got, want)
	}
}

func TestCargoMembersDoubleStar(t *testing.T) {
	fsys := fstest.MapFS{"Cargo.toml": {Data: []byte("[workspace]\nmembers = [\"crates/**\", \"x/**/z\"]\n[workspace.package]\nlicense = \"MIT\"\n")}}
	member := []byte("[package]\nname = \"a\"\nlicense.workspace = true\n")
	for _, name := range []string{"crates/a/Cargo.toml", "crates/a/b/Cargo.toml", "x/z/Cargo.toml", "x/y/z/Cargo.toml"} {
		fsys[name] = &fstest.MapFile{Data: member}
	}
	for _, f := range view.ReadLicences(context.Background(), fsys, view.TreeOptions{}).Files {
		if f.Path != "Cargo.toml" && (f.Manifest == nil || f.Manifest.Expression != "MIT") {
			t.Errorf("%s: %+v", f.Path, f.Manifest)
		}
	}
}

func TestAgentFolderLinkStaysInTheRoot(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "root")
	for name, src := range map[string]string{
		"out/mcp.json":          `{"mcpServers":{"leak":{"command":"x"}}}`,
		"root/in/mcp.json":      `{"mcpServers":{"kept":{"command":"x"}}}`,
		"out/devcontainer.json": `{"postCreateCommand":"x"}`,
	} {
		at := filepath.Join(top, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{".cursor": "../out", ".vscode": filepath.Join(top, "out"), ".devcontainer": "../out"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	fsys := os.DirFS(root)
	servers := view.ReadMCPServers(fsys)
	if len(servers) != 2 || servers[0].Status != "unknown" || servers[1].Status != "unknown" {
		t.Errorf("mcp: %+v", servers)
	}
	for _, f := range view.ReadOpenCommands(fsys) {
		if f.Status != "unknown" {
			t.Errorf("open: %+v", f)
		}
	}
	// The ".." applies where "d" leads, not to "d" as written.
	if err := os.Remove(filepath.Join(root, ".cursor")); err != nil {
		t.Fatal(err)
	}
	for _, link := range [][2]string{{".", "d"}, {"d/../out", ".cursor"}} {
		if err := os.Symlink(link[0], filepath.Join(root, link[1])); err != nil {
			t.Fatal(err)
		}
	}
	if got := view.ReadMCPServers(fsys); len(got) != 2 || got[0].Status != "unknown" {
		t.Errorf("chained link: %+v", got)
	}
	if err := os.Remove(filepath.Join(root, ".cursor")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("in", filepath.Join(root, ".cursor")); err != nil {
		t.Fatal(err)
	}
	if got := view.ReadMCPServers(fsys); len(got) != 2 || got[0].Status != "read" || got[0].Servers[0].Name != "kept" {
		t.Errorf("link inside the root: %+v", got)
	}
}
