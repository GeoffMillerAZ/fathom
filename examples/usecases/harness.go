// Package usecases is provisional: it runs the readiness probes of the use
// case atlas and renders the Ready column from their results.
//
// A probe is a main package in a folder named for its use case. It imports only
// public packages, is at most 150 lines and exits zero when its positive answer
// and its coverage-bounded negative answer both hold.
package usecases

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	module        = "github.com/geoffmilleraz/fathom"
	maxProbeLines = 150
)

var probeID = regexp.MustCompile(`^(S|LV-X)[0-9]+$`)

// Result is the outcome of one probe.
type Result struct {
	ID     string
	Passed bool
	// Reason is why it did not pass: "imports", "length" or "run".
	Reason string
	// Log is the toolchain or probe output of a failed run, for a test log.
	Log string
}

// CollectProbeResults runs every probe folder under dir, sorted by ID. The
// flags are passed to go run.
func CollectProbeResults(ctx context.Context, dir string, flags ...string) ([]Result, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var results []Result
	for _, e := range entries {
		if !e.IsDir() || !probeID.MatchString(e.Name()) {
			continue
		}
		r, err := runProbe(ctx, filepath.Join(dir, e.Name()), flags)
		if err != nil {
			return nil, fmt.Errorf("probe %s: %w", e.Name(), err)
		}
		r.ID = e.Name()
		results = append(results, r)
	}
	return results, nil
}

func runProbe(ctx context.Context, dir string, flags []string) (Result, error) {
	reason, err := checkSource(dir)
	if err != nil || reason != "" {
		return Result{Reason: reason}, err
	}
	args := append(append([]string{"run"}, flags...), ".")
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{Reason: "run", Log: string(out)}, nil
	}
	return Result{Passed: true}, nil
}

// checkSource holds the Go files of a probe to the length and import rules.
func checkSource(dir string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return "", err
	}
	lines := 0
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		lines += strings.Count(string(src), "\n")
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			return "", err
		}
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return "", err
			}
			if !publicImport(path) {
				return "imports", nil
			}
		}
	}
	if lines > maxProbeLines {
		return "length", nil
	}
	return "", nil
}

// publicImport admits the standard library and the public packages of this
// module.
func publicImport(path string) bool {
	if first, _, _ := strings.Cut(path, "/"); !strings.Contains(first, ".") {
		return path != "C"
	}
	rest, ok := strings.CutPrefix(path, module+"/pkg/")
	return ok && !strings.Contains("/"+rest+"/", "/internal/")
}

// RenderReady returns the atlas with its Ready column, after "Ready at", set
// from the results: "yes", "failing" or "no probe". A probe whose use case has
// no row is an error.
func RenderReady(doc string, results []Result) (string, error) {
	state := map[string]string{}
	for _, r := range results {
		state[r.ID] = "failing"
		if r.Passed {
			state[r.ID] = "yes"
		}
	}
	lines := strings.Split(doc, "\n")
	at, width, seen := -1, 0, map[string]bool{}
	for i, line := range lines {
		if !strings.HasPrefix(line, "|") {
			at = -1
			continue
		}
		cells := strings.Split(line, "|")
		for c, cell := range cells {
			if strings.TrimSpace(cell) != "Ready at" {
				continue
			}
			at, width = c+1, len(cells)
			if at >= len(cells) || strings.TrimSpace(cells[at]) != "Ready" {
				width++
			}
		}
		if at < 0 {
			continue
		}
		value := ""
		switch id := strings.TrimSpace(cells[1]); {
		case id == "Id":
			value = " Ready "
		case strings.HasPrefix(id, "---"):
			value = "---"
		case probeID.MatchString(id):
			value = " no probe "
			if s, ok := state[id]; ok {
				value, seen[id] = " "+s+" ", true
			}
		default:
			return "", fmt.Errorf("line %d: a row with no use case id", i+1)
		}
		switch len(cells) {
		case width:
			cells[at] = value
		case width - 1:
			cells = append(cells[:at], append([]string{value}, cells[at:]...)...)
		default:
			return "", fmt.Errorf("line %d: the row does not match its header", i+1)
		}
		lines[i] = strings.Join(cells, "|")
	}
	for _, r := range results {
		if !seen[r.ID] {
			return "", fmt.Errorf("probe %s has no atlas row", r.ID)
		}
	}
	return strings.Join(lines, "\n"), nil
}
