package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSegmentGolden(t *testing.T) {
	src := filepath.Join("testdata", "segment", "src")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"segment", "-root", src}
	for _, e := range entries {
		args = append(args, e.Name())
	}
	out, errw, code := runCmd(t, append([]string{args[0], "-in-process"}, args[1:]...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "segment")([]byte(out)); err != nil {
		t.Error(err)
	}
	golden := filepath.Join("testdata", "golden", "segment.json")
	if *updateGolden {
		if err := os.WriteFile(golden, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if out != string(want) {
		t.Errorf("segment differs from %s:\n%s", golden, out)
	}
}

func TestSegmentSupervisedAndMisuse(t *testing.T) {
	src := filepath.Join("testdata", "outline", "src")
	in, _, _ := runCmd(t, "segment", "-in-process", "-root", src, "doc.go")
	out, errw, code := runCmd(t, "segment", "-root", src, "doc.go")
	if code != 0 || out != in {
		t.Errorf("supervised exit %d differs from in-process: %s%s", code, errw, out)
	}
	abs, err := filepath.Abs(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"segment", "-in-process", "-root", src, "missing.go"}, {"segment", "-root", src, "missing.go"}} {
		out, _, code = runCmd(t, args...)
		if err := validator(t, "segment")([]byte(out)); code != 1 || err != nil {
			t.Errorf("missing file: exit %d, %v", code, err)
		}
		if strings.Contains(out, abs) {
			t.Errorf("missing file output holds the absolute root: %s", out)
		}
	}
	if _, _, code := runCmd(t, "segment"); code != 2 {
		t.Errorf("no PATH: exit %d", code)
	}
}

// A path written inside the root that a link takes out of it is not read, as resolve refuses it. A path written
// outside the root is read as given.
func TestSegmentAndDeltaRefuseALinkOutOfTheRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	for name, body := range map[string]string{
		"root/in.go": "package p\n", "out/o.go": "package p\n\nfunc Outside() {}\n",
	} {
		if err := os.MkdirAll(filepath.Join(base, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"file.go": "../out/o.go", "dir": "../out", "inner.go": "in.go"} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	for _, path := range []string{"file.go", "dir/o.go"} {
		for _, args := range [][]string{
			{"segment", "-root", root, path},
			{"segment", "-in-process", "-root", root, path},
			{"delta", "-root", root, "in.go", path},
			{"delta", "-root", root, path, "in.go"},
		} {
			out, stderr, code := runCmd(t, args...)
			if code == 0 || strings.Contains(out, "Outside") || !strings.Contains(out, "escapes") {
				t.Errorf("%v: exit %d %s %s", args, code, out, stderr)
			}
		}
	}
	for _, args := range [][]string{
		{"segment", "-root", root, "inner.go"},
		{"segment", "-root", root, "../out/o.go"},
		{"segment", "-root", root, filepath.Join(base, "out", "o.go")},
		{"delta", "-root", root, "in.go", "../out/o.go"},
	} {
		if out, stderr, code := runCmd(t, args...); code != 0 {
			t.Errorf("%v: exit %d %s %s", args, code, out, stderr)
		}
	}
}
