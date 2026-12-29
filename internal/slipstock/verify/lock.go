// Copied from slipstock. Return a fix with: slipstock back slipstock

// Copyright 2026 Geoff Miller
// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// LockName is the file at the module root that records what was copied.
const LockName = "slipstock.lock"

const lockFormat = 1

// Lock is the content of slipstock.lock. Only slipstock's commands write it.
type Lock struct {
	// Allow lists texts that a public project may show although a rule would report them.
	Allow  []string       `json:"allow,omitempty"`
	Format int            `json:"format"`
	Kits   map[string]Kit `json:"kits"`
	Public bool           `json:"public,omitempty"`
}

// Kit records the copies that came from one kit.
type Kit struct {
	// Asked holds the package folders and parts that the project wants. The rest came along because these need it.
	Asked []string `json:"asked"`
	// Dir is the folder that holds the copies, relative to the module root.
	Dir string `json:"dir"`
	// Files maps each copied file, by its path in the kit, to the hash of what was written.
	Files map[string]string `json:"files"`
	// License is "project" when the copies ship under the project's license instead of carrying the kit's.
	License string `json:"license,omitempty"`
	// Revision is the kit's full commit hash.
	Revision string `json:"revision"`
	// Tests says that the copies include the kit's tests.
	Tests bool `json:"tests,omitempty"`
	// Trim is the leading folder of kit paths that the copies leave out, for example "lib/".
	Trim string `json:"trim,omitempty"`
	// Version is the revision in a form that people can read.
	Version string `json:"version"`
}

// Path returns where a kit's file or folder is in the project, relative to the module root.
func (k Kit) Path(kitPath string) string {
	return path.Join(k.Dir, TrimPath(k.Trim, kitPath))
}

// TrimPath drops the leading folder trim from a path of the kit.
func TrimPath(trim, kitPath string) string {
	if trim != "" {
		if kitPath+"/" == trim {
			return "."
		}
		return strings.TrimPrefix(kitPath, trim)
	}
	return kitPath
}

// ReadLock reads the lock of the module at root.
func ReadLock(root string) (Lock, error) {
	data, err := os.ReadFile(filepath.Join(root, LockName))
	if errors.Is(err, fs.ErrNotExist) {
		return Lock{}, ErrNoLock
	}
	if err != nil {
		return Lock{}, err
	}
	return ParseLock(data)
}

var kitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidName reports whether a kit can have this name. The name is also a folder name.
func ValidName(name string) bool { return kitName.MatchString(name) }

// ParseLock reads and validates the content of a lock. A lock decides which files slipstock writes, so a path
// that could leave the project is an error.
func ParseLock(data []byte) (Lock, error) {
	var lock Lock
	decoder := json.NewDecoder(bytes.NewReader(data))
	// Somebody who writes "public" by hand and misspells it must not believe that the rules apply.
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&lock)
	if _, more := decoder.Token(); err == nil && more != io.EOF {
		err = errors.New("there is text after its closing brace")
	}
	if err != nil {
		return lock, fmt.Errorf("%s cannot be read: %w. If a merge left conflict marks in it, take either side and run: slipstock tidy", LockName, err)
	}
	if lock.Format != lockFormat {
		return lock, fmt.Errorf("%s has format %d and this version of slipstock knows format %d. Install a newer slipstock", LockName, lock.Format, lockFormat)
	}
	dirs := map[string]string{}
	for name, kit := range lock.Kits {
		bad := func(what, value string) error {
			return fmt.Errorf("%s: kit %s has a bad %s %q", LockName, name, what, value)
		}
		if !ValidName(name) {
			return lock, fmt.Errorf("%s: bad kit name %q", LockName, name)
		}
		if err := CheckDir(kit.Dir); err != nil {
			return lock, fmt.Errorf("%s: kit %s: %w", LockName, name, err)
		}
		if kit.Trim != "" && (!strings.HasSuffix(kit.Trim, "/") || !localPath(strings.TrimSuffix(kit.Trim, "/"))) {
			return lock, bad("trim", kit.Trim)
		}
		for other, dir := range dirs {
			if Overlap(dir, kit.Dir) {
				return lock, fmt.Errorf("%s: the folders of kits %s and %s overlap", LockName, other, name)
			}
		}
		dirs[name] = kit.Dir
		seen := map[string]bool{}
		for file, sum := range kit.Files {
			if !localPath(file) || len(sum) != 64 {
				return lock, bad("file", file)
			}
			if place := kit.Path(file); seen[place] {
				return lock, bad("second file at", place)
			} else {
				seen[place] = true
			}
		}
	}
	return lock, nil
}

// Overlap reports whether one of two folders is the other or lies inside it.
func Overlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// CheckDir reports why a folder cannot hold copies.
func CheckDir(dir string) error {
	if !localPath(dir) {
		return fmt.Errorf("the folder %q must be inside the project, written with forward slashes and without . or ..", dir)
	}
	for _, part := range strings.Split(dir, "/") {
		if part == "testdata" || part == "vendor" || part[0] == '.' || part[0] == '_' {
			return fmt.Errorf("the folder %q has a part %q, which Go does not build", dir, part)
		}
	}
	return nil
}

func localPath(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "\\\x00") && filepath.IsLocal(filepath.FromSlash(name))
}
