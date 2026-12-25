package iac_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func TestTofuFileThatReplacesTerraformFileReadsUnknown(t *testing.T) {
	v := &fstest.MapFile{Data: []byte("variable \"a\" {}\n")}
	read := func(files fstest.MapFS) *iac.ModuleInterface {
		m, err := iac.ReadModuleInterface(context.Background(), files, ".")
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	base := read(fstest.MapFS{"main.tf": v})
	for name, c := range map[string]struct {
		head  fstest.MapFS
		paths []string
	}{
		"shadows":  {fstest.MapFS{"main.tf": v, "main.tofu": v}, []string{"main.tf", "main.tofu"}},
		"replaces": {fstest.MapFS{"main.tofu": v}, []string{"main.tofu"}},
	} {
		d := iac.DiffModuleInterface(base, read(c.head))
		if d.Class != iac.InterfaceUnknown || len(d.Partial) != len(c.paths) {
			t.Errorf("%s: %s %+v", name, d.Class, d.Partial)
			continue
		}
		for i, p := range c.paths {
			if d.Partial[i].Path != p {
				t.Errorf("%s: %+v, want %s", name, d.Partial, p)
			}
		}
	}
	tofu := read(fstest.MapFS{"main.tofu": v})
	if d := iac.DiffModuleInterface(tofu, tofu); d.Class != iac.InterfaceCompatible {
		t.Errorf("a .tofu module against itself: %s %+v", d.Class, d.Partial)
	}
}
