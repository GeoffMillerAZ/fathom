// Copied from slipstock. Return a fix with: slipstock back slipstock

// Copyright 2026 Geoff Miller
// SPDX-License-Identifier: Apache-2.0

// Package verify checks a project's copies of kit packages without the kit, the network or slipstock itself.
//
// It uses only the standard library, so a project can copy it and call it from a test:
//
//	report, err := verify.Check(".")
//	if err != nil {
//		t.Fatal(err)
//	}
//	if !report.OK() {
//		t.Error(report)
//	}
package verify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// WorkDir is the folder at the module root that slipstock fills while it changes a project. It is gone when
// a command has finished, so finding it means that a command is running or was interrupted.
const WorkDir = ".slipstock-work"

// The kinds of problem a check can report.
const (
	Edited      = "edited"      // the file differs from what was copied
	Missing     = "missing"     // the lock names a file that does not exist
	Added       = "added"       // the folder holds a file that slipstock did not copy
	Module      = "module"      // a go.mod cuts the copies off from the project's module
	Link        = "link"        // a symbolic link stands where a file or folder should be
	Reveals     = "reveals"     // a public project would show something private
	Interrupted = "interrupted" // an earlier slipstock command did not finish
	Conflict    = "conflict"    // an edited or added file still has conflict marks
)

// Problem is one thing that is wrong, with the file it is in.
type Problem struct {
	Kind string `json:"kind"`
	Kit  string `json:"kit,omitempty"`
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
	Text string `json:"text,omitempty"`
}

func (p Problem) String() string {
	where := p.File
	if p.Line > 0 {
		where = fmt.Sprintf("%s:%d", p.File, p.Line)
	}
	switch p.Kind {
	case Edited:
		return where + " was edited here. Send the change to the kit with: slipstock back " + p.Kit
	case Conflict:
		return where + " still has conflict marks. Settle them first"
	case Missing:
		return where + " is missing. Put it back with: slipstock tidy"
	case Added:
		return where + " was added by hand. Move it out of the kit's folder, or send it to the kit with: slipstock back " + p.Kit
	case Module:
		return where + " makes this folder a separate module, so the project cannot use the copies. Remove it"
	case Link:
		return where + " is a symbolic link. Copies must be ordinary files in ordinary folders"
	case Interrupted:
		return "an earlier slipstock command was interrupted. Put the project back as it was with: slipstock diff"
	}
	return where + " reveals " + p.Text
}

// Report is the result of a check.
type Report struct {
	Kits     int       `json:"kits"`
	Files    int       `json:"files"`
	Public   bool      `json:"public"`
	Problems []Problem `json:"problems"`
	Accepted []Problem `json:"accepted,omitempty"` // what Except set aside
}

// OK reports whether the check found nothing wrong.
func (r Report) OK() bool { return len(r.Problems) == 0 }

// Except returns the report with the problems of the given kinds moved from Problems to Accepted.
func (r Report) Except(kinds ...string) Report {
	kept, accepted := []Problem{}, slices.Clone(r.Accepted)
	for _, p := range r.Problems {
		if slices.Contains(kinds, p.Kind) {
			accepted = append(accepted, p)
		} else {
			kept = append(kept, p)
		}
	}
	r.Problems, r.Accepted = kept, accepted
	return r
}

// String lists the problems, one on each line.
func (r Report) String() string {
	lines := make([]string, len(r.Problems))
	for i, p := range r.Problems {
		lines[i] = p.String()
	}
	return strings.Join(lines, "\n")
}

// ErrNoLock means that the project holds no copies made by slipstock.
var ErrNoLock = errors.New("this project has no " + LockName + ". Copy something first with: slipstock get KIT PACKAGE")

// Root returns the folder of the module that contains dir.
func Root(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for current := dir; ; {
		info, err := os.Stat(filepath.Join(current, "go.mod"))
		if err == nil && info.Mode().IsRegular() {
			return current, nil
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("no go.mod in %s or above it. Run this inside a Go module, or start one with: go mod init MODULE", dir)
		}
		current = parent
	}
}

// Check examines the module that contains dir. An error means that the check could not be made. What it
// found wrong is in the report.
func Check(dir string) (Report, error) {
	report := Report{Problems: []Problem{}}
	root, err := Root(dir)
	if err != nil {
		return report, err
	}
	if _, err := os.Lstat(filepath.Join(root, WorkDir)); err == nil {
		report.Problems = append(report.Problems, Problem{Kind: Interrupted, File: WorkDir})
	}
	lock, err := ReadLock(root)
	if err != nil {
		return report, err
	}
	modFile, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return report, err
	}
	rules := Rules{Module: modulePath(modFile), Allow: lock.Allow}
	for name := range lock.Kits {
		rules.Kits = append(rules.Kits, name)
	}
	slices.Sort(rules.Kits)
	report.Public = lock.Public
	if lock.Public {
		report.Problems = append(report.Problems, rules.scanMod(modFile)...)
	}
	for _, name := range rules.Kits {
		report.Kits++
		if err := checkKit(&report, root, name, lock.Kits[name], rules); err != nil {
			return report, err
		}
	}
	return report, nil
}

func checkKit(report *Report, root, kitName string, kit Kit, rules Rules) error {
	add := func(kind, file string) {
		report.Problems = append(report.Problems, Problem{Kind: kind, Kit: kitName, File: file})
	}
	expected := map[string]string{}
	for file, sum := range kit.Files {
		expected[kit.Path(file)] = sum
	}
	// A link or a module boundary above the folder matters as much as one inside it.
	folder := ""
	for _, part := range strings.Split(kit.Dir, "/") {
		folder = path.Join(folder, part)
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(folder)))
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			add(Link, folder)
			return nil
		}
		if folder != kit.Dir {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(folder), "go.mod")); err == nil {
				add(Module, folder+"/go.mod")
			}
		}
	}
	found := map[string]bool{}
	base := filepath.Join(root, filepath.FromSlash(kit.Dir))
	err := filepath.WalkDir(base, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			if name == base && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		sum, known := expected[rel]
		if !known && entry.Name() == ".DS_Store" {
			return nil
		}
		found[rel] = true
		if !entry.Type().IsRegular() {
			add(Link, rel)
			return nil
		}
		if entry.Name() == "go.mod" && !slices.Contains(strings.Split(rel, "/"), "testdata") {
			add(Module, rel)
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		report.Files++
		if !known || Hash(data) != sum {
			if known {
				add(Edited, rel)
			} else {
				add(Added, rel)
			}
			// What the kit itself wrote is not looked at, so a kit can hold such lines.
			if Marked(data, kitName) {
				add(Conflict, rel)
			}
		}
		if report.Public {
			for _, problem := range rules.Scan(rel, data) {
				report.Problems = append(report.Problems, problem)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	missing := []string{}
	for file := range expected {
		if !found[file] {
			missing = append(missing, file)
		}
	}
	slices.Sort(missing)
	for _, file := range missing {
		add(Missing, file)
	}
	return nil
}

// Marked reports whether a file holds the conflict marks of a merge with the kit.
func Marked(data []byte, kit string) bool {
	for line := range bytes.Lines(data) {
		if bytes.HasPrefix(line, []byte("<<<<<<< this project")) || bytes.HasPrefix(line, []byte(">>>>>>> "+kit+" ")) {
			return true
		}
	}
	return false
}

// Hash is the form in which the lock records a file's content.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func modulePath(modFile []byte) string {
	for line := range bytes.Lines(modFile) {
		fields := strings.Fields(string(line))
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], "\"`")
		}
	}
	return ""
}
