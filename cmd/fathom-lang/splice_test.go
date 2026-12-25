package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpliceGolden(t *testing.T) {
	side := func(name string) string { return filepath.Join("testdata", "splice", name+".go") }
	out, errw, code := runCmd(t, "splice", "-path", "shop.go", side("base"), side("ours"), side("theirs"))
	if code != 0 || errw != "" {
		t.Fatalf("exit %d: %s", code, errw)
	}
	golden := filepath.Join("testdata", "golden", "splice.go.txt")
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
		t.Errorf("splice differs from %s:\n%s", golden, out)
	}
}

func TestSplicePythonGolden(t *testing.T) {
	side := func(name string) string { return filepath.Join("testdata", "splice", name+".py") }
	out, errw, code := runCmd(t, "splice", "-path", "shop.py", side("base"), side("ours"), side("theirs"))
	if code != 0 || errw != "" {
		t.Fatalf("exit %d: %s", code, errw)
	}
	golden := filepath.Join("testdata", "golden", "splice.py.txt")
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
		t.Errorf("splice differs from %s:\n%s", golden, out)
	}
}

func TestSpliceRefusalAndMisuse(t *testing.T) {
	side := func(name string) string { return filepath.Join("testdata", "align", name+".go") }
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-path", "shop.go", side("base"), side("ours"), side("theirs")}, "splice refused: changed-twice at shop.go#shop.price"},
		{[]string{"-path", "shop.go", side("base"), os.DevNull, side("theirs")}, "splice refused: absent-side"},
		{[]string{"-path", "shop.ts", side("base"), side("ours"), side("theirs")}, "splice refused: not-go"},
		{[]string{"-path", "shop.go", side("base"), side("ours"), side("none")}, "no such file"},
	} {
		out, errw, code := runCmd(t, append([]string{"splice"}, c.args...)...)
		if code != 1 || out != "" || !strings.Contains(errw, c.want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", c.args, code, out, errw, c.want)
		}
	}
	base := side("base")
	for _, args := range [][]string{{"splice"}, {"splice", base, base, base}, {"splice", "-path", "shop.go", base, base}} {
		if out, _, code := runCmd(t, args...); code != 2 || out != "" {
			t.Errorf("%v: exit %d, stdout %q", args, code, out)
		}
	}
}
