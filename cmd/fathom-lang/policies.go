package main

// policies.go -- fathom-lang resources -policies: the IAM policy statements of policy documents and
// CloudFormation templates (pkg/lang/iac, LP2-48d), read in the supervised child resources uses.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

type policyResult = entry[*iac.PolicySet]

func cmdPolicies(ctx context.Context, cfg resourcesConfig, rootAbs string, memory uint64, inProcess bool, items []string, out io.Writer) error {
	files := []policyResult{}
	if inProcess {
		for _, it := range items {
			fr, err := readPolicies(ctx, cfg, rootAbs, it)
			if err != nil {
				return err
			}
			files = append(files, fr)
		}
	} else {
		ctx, stop := supervisedInterrupt(ctx)
		defer stop()
		var err error
		files, _, err = superviseAll(ctx, &supervisor[*iac.PolicySet]{deadline: cfg.deadline, root: rootAbs, memory: memory, task: policiesTask(cfg)}, items)
		if err != nil {
			return err
		}
	}
	unreadable := false
	for _, fr := range files {
		unreadable = unreadable || fr.Error != ""
	}
	res := struct {
		SchemaVersion int            `json:"schema_version"`
		Files         []policyResult `json:"files"`
	}{SchemaVersion: schemaVersion, Files: files}
	if err := writeDocument(out, "resources-policies", res); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}

// readPolicies reads one file. A read that fails is a result of its own; the error returned is only for a
// cancelled run.
func readPolicies(ctx context.Context, cfg resourcesConfig, rootAbs, item string) (policyResult, error) {
	readPath, shown, classified := resolvePath(rootAbs, item)
	if beforeRead != nil {
		beforeRead(shown)
	}
	src, err := os.ReadFile(readPath)
	if err != nil {
		return policyResult{Path: shown, Error: lang.PublicReadError(rootAbs, err).Error()}, nil
	}
	set, err := iac.ReadPolicyStatements(ctx, classified, src, cfg.options()...)
	if err != nil {
		if ctx.Err() != nil {
			return policyResult{}, fmt.Errorf("%s: %w", shown, err)
		}
		return policyResult{Path: shown, Error: lang.PublicReadError(rootAbs, err).Error()}, nil
	}
	return policyResult{Path: shown, Result: set}, nil
}

func policiesTask(cfg resourcesConfig) task[*iac.PolicySet] {
	return task[*iac.PolicySet]{
		childArgs: func(root string, memory uint64) []string {
			return []string{"resources", "-policies", "-supervised-child", "-root", root, "-deadline", cfg.deadline.String(), "-max-memory", strconv.FormatUint(memory, 10)}
		},
		killed: func(path, why string) policyResult {
			return policyResult{Path: path, Error: killedNotePrefix + why + ", so none of its facts are returned"}
		},
		abandoned: func(fr policyResult) bool {
			return strings.HasPrefix(fr.Error, "read-deadline:") || strings.HasPrefix(fr.Error, "read-busy:")
		},
		shown: func(root, item string) string {
			_, shown, _ := resolvePath(root, item)
			return shown
		},
	}
}

func runPoliciesChild(ctx context.Context, cfg resourcesConfig, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(childHeader) (func(context.Context, string) (policyResult, error), func(), error) {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, item string) (policyResult, error) {
			return readPolicies(ctx, cfg, rootAbs, item)
		}
		return read, func() {}, nil
	})
}
