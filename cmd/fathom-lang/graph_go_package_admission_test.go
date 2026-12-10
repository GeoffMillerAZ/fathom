package main

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type goPackageDirectoryResolver struct{}

func (goPackageDirectoryResolver) Resolve(context.Context, deps.ResolveRequest) deps.ResolveResult {
	return deps.ResolveResult{Edges: []deps.Edge{{Kind: deps.KindImport, To: "dep", Resolution: deps.ResolvedDirectory}}}
}

func TestGoPackageExpansionRequiresEveryIncomingEdge(t *testing.T) {
	for _, fixture := range goPackageClosureFixtures(t) {
		if fixture.Name != "supplied resolver" && fixture.Name != "pack reference also names directory" {
			continue
		}
		t.Run(fixture.Name, func(t *testing.T) {
			root, err := os.OpenRoot(writeTree(t, fixture.Files))
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			var options []deps.Option
			if fixture.Name == "supplied resolver" {
				options = []deps.Option{deps.WithResolver("go", goPackageDirectoryResolver{}), deps.TrustUnmeasured("go")}
			}
			reader, err := deps.New(options...)
			if err != nil {
				t.Fatal(err)
			}
			files, err := reader.ReadFiles(t.Context(), root.FS(), []deps.Input{{Path: "p.go"}})
			if err != nil || len(files) != 1 {
				t.Fatalf("fixture read: %+v, %v", files, err)
			}
			if !slices.ContainsFunc(files[0].Edges, func(edge deps.Edge) bool {
				return edge.Resolution == deps.ResolvedDirectory && edge.To == "dep"
			}) {
				t.Fatal("fixture failed to produce a directory import")
			}
			if fixture.Name == "supplied resolver" {
				if !files[0].SuppliedResolver {
					t.Fatal("fixture did not invoke the Go resolver")
				}
			} else {
				files = append(files, deps.FileDeps{Path: "plan.task", Dialect: "task-spec", Edges: []deps.Edge{{
					Kind: deps.KindImport, To: "dep", Resolution: deps.ResolvedDirectory, Provenance: deps.ProvenancePack,
				}}})
			}
			kinds := graphKinds{Deps: true, DepsKinds: []string{"embed", "import"}}
			if got := goPackageExpansions(t.Context(), root, files, kinds); len(got) != 0 {
				t.Fatalf("unproved importer expanded a directory: %+v", got)
			}
		})
	}
}

func TestGoPackageMemberOutsideReadKeepsNotReadStop(t *testing.T) {
	tree := graphTree{Deps: []deps.FileDeps{{Path: "p.go", Complete: true,
		Edges: []deps.Edge{{Kind: deps.KindImport, To: "dep", Resolution: deps.ResolvedDirectory}},
	}}, GoPackageMembers: map[string][]string{"dep": {"dep/missing.go"}}}
	b := buildGraph(tree, graphKinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	reach, err := depgraph.Closure(b.g, []string{"f:p.go"}, depgraph.WalkOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if reach.Complete || len(reach.Stoppers) != 1 || reach.Stoppers[0].ID != "f:dep/missing.go" ||
		!slices.ContainsFunc(reach.Stoppers[0].Stops, func(stop depgraph.Stop) bool { return stop.Code == depgraph.StopNotRead }) {
		t.Fatalf("unread member did not stop closure: %+v", reach)
	}
}
