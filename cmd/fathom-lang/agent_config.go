package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type agentConfigReport struct {
	SchemaVersion int             `json:"schema_version"`
	Files         []view.MCPFile  `json:"files"`
	OpenFiles     []view.OpenFile `json:"open_files"`
	// InstructionFiles are the instruction files and the paths they name.
	InstructionFiles []view.InstructionFile `json:"instruction_files"`
}

var errIncompleteAgentConfig = errors.New("agent-config read incomplete; see the files that read unknown")

var _ = registerVerb(verbRecord{
	Name:        "agent-config",
	Usage:       "  fathom-lang agent-config [-root DIR]",
	Schemas:     []string{"agent-config"},
	Provisional: true,
	Run:         cmdAgentConfig,
})

func cmdAgentConfig(_ context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("agent-config", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("agent-config takes no argument; name the tree with -root")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	report := agentConfigReport{SchemaVersion: schemaVersion, Files: view.ReadMCPServers(repo.FS()), OpenFiles: view.ReadOpenCommands(repo.FS()), InstructionFiles: view.ReadInstructionPaths(repo.FS())}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return err
	}
	for _, file := range report.Files {
		if file.Status != "read" {
			return errIncompleteAgentConfig
		}
	}
	for _, file := range report.OpenFiles {
		if file.Status != "read" {
			return errIncompleteAgentConfig
		}
	}
	for _, file := range report.InstructionFiles {
		if file.Status != "read" {
			return errIncompleteAgentConfig
		}
	}
	return nil
}
