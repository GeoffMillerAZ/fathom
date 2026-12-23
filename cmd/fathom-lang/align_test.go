package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAlignGolden(t *testing.T) {
	side := func(name string) string { return filepath.Join("testdata", "align", name+".go") }
	out, errw, code := runCmd(t, "align", "-path", "shop.go", side("base"), side("ours"), side("theirs"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "align")([]byte(out)); err != nil {
		t.Error(err)
	}
	golden := filepath.Join("testdata", "golden", "align.json")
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
		t.Errorf("align differs from %s:\n%s", golden, out)
	}
}

func TestAlignAbsentUnknownAndMisuse(t *testing.T) {
	base := filepath.Join("testdata", "align", "base.go")
	out, errw, code := runCmd(t, "align", "-path", "shop.go", os.DevNull, base, base)
	if err := validator(t, "align")([]byte(out)); code != 0 || err != nil {
		t.Errorf("added on both sides: exit %d, %v %s", code, err, errw)
	}
	out, _, code = runCmd(t, "align", "-path", "shop.txt", base, base, base)
	if err := validator(t, "align")([]byte(out)); code != 1 || err != nil {
		t.Errorf("unread dialect: exit %d, %v", code, err)
	}
	if _, _, code := runCmd(t, "align", "-path", "shop.go", base, base, filepath.Join("testdata", "align", "none.go")); code != 1 {
		t.Errorf("missing file: exit %d", code)
	}
	for _, args := range [][]string{{"align"}, {"align", base, base, base}, {"align", "-path", "shop.go", base, base}} {
		if _, _, code := runCmd(t, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
