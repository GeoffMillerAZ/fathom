package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
)

// maxSetEntries bounds the walk of one set. A walk that reaches it has not read the set whole.
const maxSetEntries = 100000

type claimSetReport struct {
	SchemaVersion int `json:"schema_version"`
	claim.ClaimSetAnswer
}

func citeClaimSet(ctx context.Context, root, document string, out io.Writer) error {
	data, err := readClaimDocument(document)
	if err != nil {
		return fmt.Errorf("reading claims: %w", lang.PublicReadError(".", err))
	}
	set, err := claim.ParseClaimSet(data)
	if err != nil {
		return usageError{err}
	}
	repo, err := openTreeRoot(root)
	if err != nil {
		return err
	}
	defer repo.Close()
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	members := map[string]claim.Members{}
	for name, spec := range set.Sets() {
		members[name] = readClaimMembers(ctx, repo, rootAbs, spec)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	claims, err := set.Claims(members)
	if err != nil {
		return usageError{err}
	}
	files, err := readCited(ctx, root, claims)
	if err != nil {
		return err
	}
	answer, err := claim.EvaluateClaimSet(set, members, files)
	if err != nil {
		return err
	}
	return writeDocument(out, "claim-set", claimSetReport{SchemaVersion: schemaVersion, ClaimSetAnswer: answer})
}

func readClaimDocument(name string) ([]byte, error) {
	// Opening an idle FIFO before checking its mode can block.
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, claim.MaxClaimSetBytes+1))
}

// readClaimMembers lists the files of a set. Whole is lost by anything that may hide a file: a folder that is missing,
// empty or not listed, a link that is not to a file, a sparse checkout, or a name that cannot be printed.
func readClaimMembers(ctx context.Context, repo *os.Root, rootAbs string, spec claim.SetSpec) claim.Members {
	out := claim.Members{Whole: true}
	if spec.Under != "." {
		// The name is matched exactly, also on a filesystem that folds case.
		if found, _ := findExact(repo, spec.Under); !found {
			return claim.Members{}
		}
	}
	if info, err := repo.Stat(filepath.FromSlash(spec.Under)); err != nil || !info.IsDir() || sparseCheckout(filepath.Join(rootAbs, filepath.FromSlash(spec.Under))) {
		out.Whole = false
	}
	entries := 0
	err := fs.WalkDir(repo.FS(), spec.Under, func(name string, entry fs.DirEntry, err error) error {
		if entries++; entries > maxSetEntries || ctx.Err() != nil {
			out.Whole = false
			return fs.SkipAll
		}
		switch {
		case err != nil || !utf8.ValidString(name):
			out.Whole = false
		case entry.IsDir():
			if entry.Name() == ".git" {
				return fs.SkipDir
			}
			// Git keeps no empty folder, so one may stand for a submodule that was not checked out.
			listed, err := fs.ReadDir(repo.FS(), name)
			if err != nil || len(listed) == 0 {
				out.Whole = false
				return fs.SkipDir
			}
			if _, err := repo.Lstat(filepath.FromSlash(path.Join(name, ".git"))); err == nil && sparseCheckout(filepath.Join(rootAbs, filepath.FromSlash(name))) {
				out.Whole = false
			}
		default:
			info, err := repo.Stat(filepath.FromSlash(name))
			switch {
			case err != nil || !info.Mode().IsRegular():
				// A link to a folder, a broken link or a pipe.
				if entry.Type()&fs.ModeSymlink != 0 || strings.HasSuffix(name, spec.Suffix) {
					out.Whole = false
				}
			case strings.HasSuffix(name, spec.Suffix):
				out.Files = append(out.Files, name)
			}
		}
		return nil
	})
	if err != nil {
		out.Whole = false
	}
	return out
}
