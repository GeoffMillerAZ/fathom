package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// launcherSource is the one script the main npm package ships. It holds a placeholder for the package name.
//
//go:embed launcher.js
var launcherSource string

// The committed types and readme. A test holds the types equal to the schemas.
//
//go:embed types/fathom_lang.d.ts
var tsTypes string

//go:embed types/schema_types.py
var pyTypes string

//go:embed README.md
var readme string

const (
	launcherPlaceholder = "__PLATFORM_PREFIX__"
	launcherPath        = "bin/" + distName + ".js"
	binaryPath          = "bin/" + distName
	licenceFile         = "LICENSE.md"
	noticeFile          = "THIRD-PARTY-NOTICES.txt"
)

// npmManifest is the subset of package.json the builder writes. Field order fixes the output bytes.
type npmManifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Description          string            `json:"description"`
	OS                   []string          `json:"os,omitempty"`
	CPU                  []string          `json:"cpu,omitempty"`
	Bin                  map[string]string `json:"bin,omitempty"`
	Types                string            `json:"types,omitempty"`
	OptionalDependencies map[string]string `json:"optionalDependencies,omitempty"`
	Scripts              map[string]string `json:"scripts,omitempty"`
}

// npmPackage is one package of the set: its manifest and its files, with paths relative to package/.
type npmPackage struct {
	name     string
	manifest npmManifest
	files    []member
}

var (
	npmNamePattern    = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	npmVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)(\.(0|[1-9][0-9]*))?)?$`)
)

// BuildNPMPackages writes one tarball per platform and one main package into opts.OutDir and returns the
// tarball file names, sorted. The name is the main package name, scope included. The main package lists
// each platform package as an optional dependency at the exact version. The build runs no Node or npm.
func BuildNPMPackages(opts Options, name string) ([]string, error) {
	if opts.BinDir == "" || opts.OutDir == "" {
		return nil, errors.New("binary and output directories are required")
	}
	if !npmNamePattern.MatchString(name) {
		return nil, errors.New("npm package name is empty or not a valid npm name")
	}
	ver, err := npmVersion(opts.Version)
	if err != nil {
		return nil, err
	}
	licence, err := readNonEmpty(opts.License)
	if err != nil {
		return nil, fmt.Errorf("licence: %w", err)
	}
	notice, err := readNonEmpty(opts.Notice)
	if err != nil {
		return nil, fmt.Errorf("third-party notices: %w", err)
	}
	bins := map[target][]byte{}
	for _, t := range targets {
		data, _, err := readTargetBinary(opts.BinDir, t)
		if err != nil {
			return nil, err
		}
		bins[t] = data
	}
	set, err := buildNPMSet(name, ver, licence, notice, bins)
	if err != nil {
		return nil, err
	}
	if err := checkNPMSet(name, ver, set); err != nil {
		return nil, err
	}
	var names []string
	for _, p := range set {
		data, err := npmTarball(p)
		if err != nil {
			return nil, err
		}
		file := npmTarballName(p.name, ver)
		if err := writeFileIn(opts.OutDir, file, data); err != nil {
			return nil, err
		}
		names = append(names, file)
	}
	sort.Strings(names)
	return names, nil
}

// npmVersion strips a leading v and accepts a release or an alpha, beta or rc pre-release.
func npmVersion(v string) (string, error) {
	v = strings.TrimPrefix(v, "v")
	if !npmVersionPattern.MatchString(v) {
		return "", errors.New("version is not a release or an alpha, beta or rc pre-release")
	}
	return v, nil
}

// npmCPU names a Go architecture the way npm and Node do.
func npmCPU(goarch string) string {
	if goarch == "amd64" {
		return "x64"
	}
	return goarch
}

// npmPlatformName is the name of the platform package: the main name, then the system and the cpu.
func npmPlatformName(name string, t target) string {
	return name + "-" + t.goos + "-" + npmCPU(t.goarch)
}

// npmTarballName is the file name npm pack gives a package: the scope becomes a dash.
func npmTarballName(pkg, ver string) string {
	return strings.ReplaceAll(strings.TrimPrefix(pkg, "@"), "/", "-") + "-" + ver + ".tgz"
}

// buildNPMSet assembles the platform packages and the main package in memory. Nothing is written.
func buildNPMSet(name, ver string, licence, notice []byte, bins map[target][]byte) ([]npmPackage, error) {
	launcher, err := npmLauncher(name)
	if err != nil {
		return nil, err
	}
	var set []npmPackage
	optional := map[string]string{}
	for _, t := range targets {
		pkg := npmPlatformName(name, t)
		optional[pkg] = ver
		set = append(set, npmPackage{
			name: pkg,
			manifest: npmManifest{
				Name:        pkg,
				Version:     ver,
				Description: "Provisional. The fathom-lang binary for " + t.goos + " " + npmCPU(t.goarch) + ".",
				OS:          []string{t.goos},
				CPU:         []string{npmCPU(t.goarch)},
			},
			files: []member{
				{name: licenceFile, data: licence},
				{name: noticeFile, data: notice},
				{name: binaryPath, data: bins[t], exec: true},
			},
		})
	}
	set = append(set, npmPackage{
		name: name,
		manifest: npmManifest{
			Name:                 name,
			Version:              ver,
			Description:          "Provisional. The fathom-lang binary, started through a launcher.",
			Bin:                  map[string]string{distName: launcherPath},
			Types:                tsTypesFile,
			OptionalDependencies: optional,
		},
		files: []member{
			{name: licenceFile, data: licence},
			{name: noticeFile, data: notice},
			{name: launcherPath, data: launcher, exec: true},
			{name: tsTypesFile, data: []byte(tsTypes)},
			{name: "README.md", data: []byte(readme)},
		},
	})
	for i := range set {
		data, err := json.MarshalIndent(set[i].manifest, "", "  ")
		if err != nil {
			return nil, err
		}
		set[i].files = append(set[i].files, member{name: "package.json", data: append(data, '\n')})
	}
	sort.Slice(set, func(i, j int) bool { return set[i].name < set[j].name })
	return set, nil
}

// npmLauncher fills the placeholder with the JSON form of the main package name.
func npmLauncher(name string) ([]byte, error) {
	lit, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}
	return []byte(strings.ReplaceAll(launcherSource, launcherPlaceholder, string(lit))), nil
}

// checkNPMSet refuses a set that is not exactly the expected packages: one version, no install scripts,
// the licence and notices in each, an exact pin for each platform package, and one executable binary per
// platform package.
func checkNPMSet(name, ver string, set []npmPackage) error {
	want := map[string]bool{name: true}
	optional := map[string]string{}
	for _, t := range targets {
		want[npmPlatformName(name, t)] = true
		optional[npmPlatformName(name, t)] = ver
	}
	if len(set) != len(want) {
		return fmt.Errorf("npm set holds %d packages, want %d", len(set), len(want))
	}
	for _, p := range set {
		if !want[p.name] || p.manifest.Name != p.name {
			return fmt.Errorf("unexpected npm package %s", p.name)
		}
		if p.manifest.Version != ver {
			return fmt.Errorf("%s is version %s, want %s", p.name, p.manifest.Version, ver)
		}
		if len(p.manifest.Scripts) > 0 {
			return fmt.Errorf("%s declares a script, and no package may have one", p.name)
		}
		for _, f := range []string{licenceFile, noticeFile} {
			if !hasData(p, f) {
				return fmt.Errorf("%s holds no %s", p.name, f)
			}
		}
		if p.name == name {
			if !maps.Equal(p.manifest.OptionalDependencies, optional) {
				return fmt.Errorf("%s does not pin each platform package at version %s", p.name, ver)
			}
			if !hasData(p, launcherPath) || !isExecutable(p, launcherPath) {
				return fmt.Errorf("%s holds no executable launcher", p.name)
			}
			continue
		}
		for _, t := range targets {
			if npmPlatformName(name, t) != p.name {
				continue
			}
			if !slicesEqual(p.manifest.OS, []string{t.goos}) || !slicesEqual(p.manifest.CPU, []string{npmCPU(t.goarch)}) {
				return fmt.Errorf("%s does not state its os and cpu", p.name)
			}
		}
		if !hasData(p, binaryPath) || !isExecutable(p, binaryPath) {
			return fmt.Errorf("%s holds no executable binary", p.name)
		}
	}
	return nil
}

// hasData reports whether the package holds the file with content.
func hasData(p npmPackage, file string) bool {
	for _, m := range p.files {
		if m.name == file {
			return len(m.data) > 0
		}
	}
	return false
}

// isExecutable reports whether the package marks the file executable.
func isExecutable(p npmPackage, file string) bool {
	for _, m := range p.files {
		if m.name == file {
			return m.exec
		}
	}
	return false
}

// writeFileIn writes data as name inside dir, creating dir when needed.
func writeFileIn(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// npmTarball writes one package as a gzip-compressed ustar archive under package/. Entries are sorted and
// carry fixed times, no owner names and the mode of the file.
func npmTarball(p npmPackage) ([]byte, error) {
	files := append([]member(nil), p.files...)
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	tw := tar.NewWriter(zw)
	for _, f := range files {
		mode := int64(0o644)
		if f.exec {
			mode = 0o755
		}
		h := &tar.Header{
			Name:     "package/" + f.name,
			Mode:     mode,
			Size:     int64(len(f.data)),
			Typeflag: tar.TypeReg,
			ModTime:  wheelTime,
			Format:   tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return gz.Bytes(), nil
}
