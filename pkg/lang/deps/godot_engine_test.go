package deps

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// The record holds, per file of pinned public projects, its ext_resource lines
// and what ResourceLoader.get_dependencies of headless Godot 4.8 returned.
// calibration/oracles/lang-library/lp2-60c writes it.
func TestGodotScenesAgreeWithEngine(t *testing.T) {
	packed, err := os.Open("testdata/godot/record.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(unpacked)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []struct {
		Repo, Rev         string
		Projects, Present []string
		Claims            map[string]string
		Files             []struct {
			P string
			E [][3]any
			N []string
		}
	}
	if err := json.Unmarshal(raw, &subjects); err != nil {
		t.Fatal(err)
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	files, natives, scripts, definite, unknown := 0, 0, 0, 0, 0
	for _, s := range subjects {
		if len(s.Files) == 0 {
			t.Errorf("%s has no graded file", s.Repo)
		}
		repo := fstest.MapFS{}
		for _, p := range s.Present {
			repo[p] = &fstest.MapFile{}
		}
		for _, p := range s.Projects {
			repo[path.Join(p, "project.godot")] = &fstest.MapFile{}
		}
		for owner, uid := range s.Claims {
			repo[owner+".uid"] = &fstest.MapFile{Data: []byte(uid)}
		}
		var inputs []Input
		native := map[string][]string{}
		for _, f := range s.Files {
			lines := []string{"[gd_scene format=3]"}
			for _, e := range f.E {
				for len(lines) < int(e[0].(float64))-1 {
					lines = append(lines, "")
				}
				attrs := ""
				if e[1] != "" {
					attrs += fmt.Sprintf(" path=%q", e[1])
				}
				if e[2] != "" {
					attrs += fmt.Sprintf(" uid=%q", e[2])
				}
				lines = append(lines, "[ext_resource"+attrs+"]")
			}
			repo[f.P] = &fstest.MapFile{Data: []byte(strings.Join(lines, "\n") + "\n")}
			inputs = append(inputs, Input{Path: f.P})
			native[f.P] = f.N
		}
		got, err := r.ReadFiles(context.Background(), repo, inputs)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range got {
			want := native[f.Path]
			files++
			natives += len(want)
			for _, target := range want {
				if ext := path.Ext(target); ext == ".gd" || ext == ".cs" {
					scripts++
				}
			}
			named := []string{}
			for _, e := range f.Edges {
				named = append(named, e.To)
				if !slices.Contains(want, e.To) {
					t.Errorf("%s %s:%d names %s, the engine does not", s.Repo, f.Path, e.Line, e.To)
				}
			}
			absent := 0
			for _, target := range want {
				if !slices.Contains(named, target) {
					absent++
				}
			}
			if absent > len(f.Unknowns) {
				t.Errorf("%s %s: %d native dependencies absent, %d unknowns", s.Repo, f.Path, absent, len(f.Unknowns))
			}
			definite += len(f.Edges)
			unknown += len(f.Unknowns)
		}
	}
	share := float64(unknown) / float64(definite+unknown)
	t.Logf("subjects=%d files=%d native=%d scripts=%d definite=%d unknown=%d share=%.4f", len(subjects), files, natives, scripts, definite, unknown, share)
	if len(subjects) < 3 || files < 300 || natives < 1500 || scripts < 200 || share > 0.05 {
		t.Fatal("under the bar")
	}
}
