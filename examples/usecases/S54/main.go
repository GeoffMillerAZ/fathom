// Command S54 is the readiness probe of use case S54, the negative-answer
// oracle for coding agents: before deleting a file, does anything depend on it?
// It runs on the fixture trees under testdata and exits non-zero when an answer
// is wrong. It is run from its own folder.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type answer struct {
	dependents []string
	// complete says the list is all of them. Without it an empty list is
	// unknown, never "nothing".
	complete bool
	stoppers []string
}

func dependents(ctx context.Context, dir, file string) (answer, error) {
	var a answer
	repo, err := os.OpenRoot(dir)
	if err != nil {
		return a, err
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		return a, err
	}
	_, graph, err := compose.Load(ctx, repo, compose.LoadOptions{ReadOptions: compose.ReadOptions{
		Kinds:  compose.Kinds{Deps: true},
		Reader: reader,
		Limits: compose.Limits{Entries: 100, Files: 100, Bytes: 1 << 20, FileBytes: 1 << 16},
	}})
	if err != nil {
		return a, err
	}
	seed, err := graph.Seed(file)
	if err != nil {
		return a, err
	}
	reach, err := depgraph.Closure(graph.Digraph(), []string{seed}, depgraph.WalkOptions{Reverse: true})
	if err != nil {
		return a, err
	}
	for _, n := range reach.Nodes {
		if n.ID != seed {
			a.dependents = append(a.dependents, graph.Node(n.ID, n.Depth).Path)
		}
	}
	for _, s := range reach.Stoppers {
		a.stoppers = append(a.stoppers, graph.Node(s.ID, 0).Path)
	}
	a.complete = reach.Complete
	return a, nil
}

func check(ctx context.Context) error {
	// Positive: the dependent is named.
	used, err := dependents(ctx, "testdata/closed", "lib.py")
	if err != nil {
		return err
	}
	if !slices.Equal(used.dependents, []string{"app.py"}) {
		return fmt.Errorf("lib.py: dependents %v", used.dependents)
	}
	// Negative, vouched: every file was read in full, so nothing depends on it.
	unused, err := dependents(ctx, "testdata/closed", "orphan.py")
	if err != nil {
		return err
	}
	if !unused.complete || len(unused.dependents) != 0 {
		return fmt.Errorf("closed orphan.py: complete %t, dependents %v", unused.complete, unused.dependents)
	}
	// Negative, bounded: a computed import could load it, so the answer is
	// unknown and names the file that could hide the edge.
	open, err := dependents(ctx, "testdata/open", "orphan.py")
	if err != nil {
		return err
	}
	if open.complete || !slices.Equal(open.stoppers, []string{"plugin.py"}) {
		return fmt.Errorf("open orphan.py: complete %t, stoppers %v", open.complete, open.stoppers)
	}
	// The agent then widens to spellings of the name it wants to delete.
	found := view.ReadOccurrences(ctx, os.DirFS("testdata/open"), "unused", view.TreeOptions{})
	var hits []string
	for _, f := range found.Files {
		if len(f.Ranges) > 0 || f.CommentMatches > 0 || f.StringMatches > 0 {
			hits = append(hits, f.Path)
		}
	}
	if len(found.Skipped) != 0 || found.FilesRead != 4 || !slices.Equal(hits, []string{"orphan.py"}) {
		return errors.New("occurrences of unused: want its definition alone, with all four files read")
	}
	return nil
}

func main() {
	if err := check(context.Background()); err != nil {
		log.Fatal(err)
	}
}
