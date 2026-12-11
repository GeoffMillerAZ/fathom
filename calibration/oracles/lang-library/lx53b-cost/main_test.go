package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

func writeFile(t *testing.T, dir, name, body string) planFile {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(body))
	return planFile{Path: name, SHA256: hex.EncodeToString(sum[:])}
}

// twoPoolPlan is a TypeScript pool and a JavaScript pool, with a warm-up file of each grammar.
func twoPoolPlan(t *testing.T) plan {
	t.Helper()
	dir := t.TempDir()
	wts := writeFile(t, dir, "w.ts", "export function w(): number { return 1 }\n")
	wjs := writeFile(t, dir, "w.js", "function w() { return 1 }\n")
	a := writeFile(t, dir, "a.ts", "export class A { m(): void {} }\n")
	b := writeFile(t, dir, "b.js", "export function b() {}\n")
	a.Dialect, b.Dialect = "typescript", "javascript"
	return plan{
		Warmup: []warmFile{
			{Root: dir, Path: wts.Path, Dialect: "typescript", SHA256: wts.SHA256},
			{Root: dir, Path: wjs.Path, Dialect: "javascript", SHA256: wjs.SHA256},
		},
		Pools: []planPool{
			{Pool: "ts", Root: dir, Files: []planFile{a}},
			{Pool: "js", Root: dir, Files: []planFile{b}},
		},
	}
}

// K761 (a): the warm-up set is read again before every pool, and its CPU is recorded apart from the pool's.
func TestEveryPoolIsRewarmedOutsideItsSpan(t *testing.T) {
	out, err := execute(twoPoolPlan(t), tsengine.PooledModules)
	if err != nil {
		t.Fatal(err)
	}
	if out.Grammars != 2 {
		t.Fatalf("grammars %d, want 2", out.Grammars)
	}
	for _, p := range out.Pools {
		if p.Rewarm != 2 || p.RewarmCPUNs <= 0 {
			t.Errorf("%s: rewarm files %d cpu %d, want 2 files and CPU recorded", p.Pool, p.Rewarm, p.RewarmCPUNs)
		}
		if p.ModulesAtSpan < out.Grammars {
			t.Errorf("%s: %d modules at the span, want at least %d", p.Pool, p.ModulesAtSpan, out.Grammars)
		}
	}
}

// K761 (b): a span that would start with fewer pooled modules than the run's grammars refuses the run.
func TestASpanWithFewerModulesThanGrammarsRefusesTheRun(t *testing.T) {
	_, err := execute(twoPoolPlan(t), func() int { return 1 })
	if err == nil || !strings.Contains(err.Error(), "modules") {
		t.Fatalf("err %v, want a refusal naming the modules", err)
	}
}
