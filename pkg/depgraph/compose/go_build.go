package compose

import (
	"context"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// goBuild asks the deps reader whether one build has a Go file. A nil goBuild
// is every build.
type goBuild struct {
	ctx    context.Context
	config deps.GoBuildConfig
}

func newGoBuild(ctx context.Context, config string) (*goBuild, error) {
	if config == "" {
		return nil, nil
	}
	if _, err := deps.WithGoBuildConfig(goMemFS{}, deps.GoBuildConfig(config)); err != nil {
		return nil, InputError{err}
	}
	return &goBuild{ctx, deps.GoBuildConfig(config)}, nil
}

// has says the build has the file. known is false when it cannot be told, and
// the file is then taken to be in.
//
// The deps reader selects the files of a folder and leaves tests out, so the
// file is shown to it alone, under its name without _test, beside a file that
// every build has. The folder then keeps its package name only when the other
// file was decided.
func (b *goBuild) has(name string, src []byte) (in, known bool) {
	if b == nil {
		return true, true
	}
	head, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)
	if err != nil {
		return true, false
	}
	if strings.HasSuffix(string(b.config), "/cgo0") {
		for _, spec := range head.Imports {
			if spec.Path.Value == `"C"` {
				return false, true
			}
		}
	}
	base := path.Base(name)
	if stem, ok := strings.CutSuffix(base, "_test.go"); ok {
		base = stem + ".go"
	}
	always := "d/always.go"
	if base == "always.go" {
		always = "d/other.go"
	}
	shown := "d/" + base
	view, err := deps.WithGoBuildConfig(goMemFS{
		shown:  src,
		always: []byte("package " + head.Name.Name + "\n"),
	}, b.config)
	if err != nil {
		return true, false
	}
	members := deps.GoDirectoryMembers(b.ctx, view, "d")
	if slices.Contains(members.Members, shown) {
		return true, true
	}
	if members.Package == "" {
		return true, false
	}
	return false, true
}
