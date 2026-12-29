package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

type treeCacheKey struct{}

type treeSettings func(context.Context) (context.Context, error)

// treeCacheFlag opens the cache after parsing, when all inputs are known.
// A nested verb with no flag inherits its caller's cache.
func treeCacheFlag(flags *flag.FlagSet) treeSettings {
	dir := flags.String("result-cache", "", "private absolute directory outside the input trees for reusing file readings")
	return func(ctx context.Context) (context.Context, error) {
		if *dir == "" {
			return ctx, nil
		}
		if err := checkCacheLocation(*dir, flags); err != nil {
			return ctx, usageError{err}
		}
		cache, err := openFileCache(*dir)
		if err != nil {
			return ctx, usageError{err}
		}
		return lang.WithResultCache(context.WithValue(ctx, treeCacheKey{}, *dir), cache), nil
	}
}

// checkCacheLocation keeps a tree from reading its own cached results.
// Compare directory identities so an alias of a root counts as that root.
func checkCacheLocation(dir string, flags *flag.FlagSet) error {
	if !filepath.IsAbs(dir) {
		return errors.New("-result-cache needs an absolute directory")
	}
	if f := flags.Lookup("supervised-child"); f != nil && f.Value.String() == "true" {
		// The parent passes bytes, not a directory to walk.
		return nil
	}
	var roots []string
	if f := flags.Lookup("root"); f != nil {
		if list, ok := f.Value.(*rootList); ok {
			named, err := list.named()
			if err != nil {
				return err
			}
			if named == nil {
				roots = append(roots, list.last())
			}
			for _, r := range named {
				roots = append(roots, r.dir)
			}
		} else {
			roots = append(roots, f.Value.String())
		}
	} else if git := flags.Lookup("git"); git == nil || git.Value.String() == "" {
		roots = flags.Args()
	}
	if base := flags.Lookup("base"); base != nil && base.Value.String() != "" {
		roots = append(roots, base.Value.String())
	}
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			continue
		} // the verb reports an unreadable root
		path := filepath.Clean(dir)
		for {
			actual, err := filepath.EvalSymlinks(path)
			if errors.Is(err, os.ErrNotExist) && filepath.Dir(path) != path {
				path = filepath.Dir(path)
				continue
			}
			if err != nil {
				return err
			}
			for {
				parent, err := os.Stat(actual)
				if err != nil {
					return err
				}
				if os.SameFile(info, parent) {
					return errors.New("-result-cache must be outside the input trees")
				}
				if filepath.Dir(actual) == actual {
					break
				}
				actual = filepath.Dir(actual)
			}
			break
		}
	}
	return nil
}

// A served overlay stays in memory, including reads made in child processes.
func treeResultCache(ctx context.Context) string {
	if supervise.OverlayTree(ctx) != nil {
		return ""
	}
	dir, _ := ctx.Value(treeCacheKey{}).(string)
	return dir
}

func openFileCache(dir string) (*lang.ResultCache, error) {
	identity, err := readerIdentity(map[string]string{"verb": "extract"})
	if err != nil {
		return nil, err
	}
	return lang.OpenResultCache(dir, identity)
}
