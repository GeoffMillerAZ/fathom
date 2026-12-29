package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

type gitlabReport struct {
	SchemaVersion int `json:"schema_version"`
	*iac.GitLabPipeline
}

// cmdGitLab prints the links and the variable names of one GitLab CI pipeline.
func cmdGitLab(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("gitlab", flag.ContinueOnError)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() > 1 {
		return usageError{errors.New("gitlab takes at most one PATH")}
	}
	file := ".gitlab-ci.yml"
	if flags.NArg() == 1 {
		file = flags.Arg(0)
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	pipeline, err := iac.ReadGitLabCI(ctx, repo.FS(), file)
	if err != nil {
		return lang.PublicReadError(rootAbs, err)
	}
	return writeDocument(out, "gitlab", gitlabReport{SchemaVersion: schemaVersion, GitLabPipeline: pipeline})
}
