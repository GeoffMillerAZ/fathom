package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// npmTestName is a scoped main package name for the tests. The real name is chosen by the owner.
const npmTestName = "@example/fathom-lang"

// npmTestVersion is the version the wheelOpts fixture converts to.
const npmTestVersion = "0.5.0"

// tarFile is one entry of a read tarball.
type tarFile struct {
	mode    int64
	data    []byte
	modTime time.Time
	uname   string
	gname   string
}

// readTarball reads a gzip-compressed tar archive into its entries by name.
func readTarball(t *testing.T, path string) map[string]tarFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	files := map[string]tarFile{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		files[h.Name] = tarFile{mode: h.Mode, data: data, modTime: h.ModTime, uname: h.Uname, gname: h.Gname}
	}
	return files
}

// npmTestParts returns a licence, notices and the fixture binary of each target.
func npmTestParts(t *testing.T) ([]byte, []byte, map[target][]byte) {
	t.Helper()
	bins := map[target][]byte{}
	for _, tg := range targets {
		data, err := os.ReadFile(filepath.Join(fixtureDir, "bin", tg.binaryName()))
		if err != nil {
			t.Fatal(err)
		}
		bins[tg] = data
	}
	return []byte("licence text\n"), []byte("notices text\n"), bins
}

// npmTestSet builds the in-memory set over the fixtures.
func npmTestSet(t *testing.T) []npmPackage {
	t.Helper()
	lic, notice, bins := npmTestParts(t)
	set, err := buildNPMSet(npmTestName, npmTestVersion, lic, notice, bins)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// mainAt and platformAt find the main package and the first platform package of a set.
func mainAt(set []npmPackage) int {
	for i, p := range set {
		if p.name == npmTestName {
			return i
		}
	}
	return -1
}

func platformAt(set []npmPackage) int {
	for i, p := range set {
		if p.name != npmTestName {
			return i
		}
	}
	return -1
}

// npmManifestOf reads the package.json of a read tarball as a generic map.
func npmManifestOf(t *testing.T, files map[string]tarFile) map[string]any {
	t.Helper()
	f, ok := files["package/package.json"]
	if !ok {
		t.Fatal("tarball holds no package/package.json")
	}
	var m map[string]any
	if err := json.Unmarshal(f.data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestNPMTarballsByteEqual checks two builds of the same input write the same bytes.
func TestNPMTarballsByteEqual(t *testing.T) {
	opts := wheelOpts(t)
	firstDir := opts.OutDir
	first, err := BuildNPMPackages(opts, npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	opts.OutDir = t.TempDir()
	second, err := BuildNPMPackages(opts, npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first, second) {
		t.Fatalf("names differ: %v and %v", first, second)
	}
	for _, n := range first {
		a, err := os.ReadFile(filepath.Join(firstDir, n))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(opts.OutDir, n))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("tarball %s differs between builds", n)
		}
	}
}

// TestNPMTarballLayout checks five tarballs, the package/ prefix, executable binaries, fixed times and no owners.
func TestNPMTarballLayout(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildNPMPackages(opts, npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != len(targets)+1 {
		t.Fatalf("got %d tarballs, want %d", len(names), len(targets)+1)
	}
	wantBinaries := 0
	for _, n := range names {
		files := readTarball(t, filepath.Join(opts.OutDir, n))
		for name, f := range files {
			if !strings.HasPrefix(name, "package/") {
				t.Errorf("%s: entry %s lacks the package/ prefix", n, name)
			}
			if !f.modTime.Equal(wheelTime) {
				t.Errorf("%s: entry %s has a moving timestamp", n, name)
			}
			if f.uname != "" || f.gname != "" {
				t.Errorf("%s: entry %s names an owner", n, name)
			}
			if strings.HasSuffix(name, "/bin/fathom-lang") {
				wantBinaries++
				if f.mode != 0o755 {
					t.Errorf("%s: binary mode is %o, want 755", n, f.mode)
				}
			}
		}
		if n == npmTarballName(npmTestName, npmTestVersion) {
			launcher, ok := files["package/bin/fathom-lang.js"]
			if !ok || launcher.mode != 0o755 {
				t.Errorf("%s: main package holds no executable launcher", n)
			}
		}
	}
	if wantBinaries != len(targets) {
		t.Errorf("found %d binaries, want %d", wantBinaries, len(targets))
	}
}

// TestNPMVersionsAgree checks the five manifests share one version and the main package pins each platform exactly.
func TestNPMVersionsAgree(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildNPMPackages(opts, npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, n := range names {
		m := npmManifestOf(t, readTarball(t, filepath.Join(opts.OutDir, n)))
		if m["version"] != npmTestVersion {
			t.Errorf("%s: version %v, want %s", n, m["version"], npmTestVersion)
		}
		if _, ok := m["scripts"]; ok {
			t.Errorf("%s declares scripts", n)
		}
		if deps, ok := m["optionalDependencies"].(map[string]any); ok {
			seen++
			if len(deps) != len(targets) {
				t.Errorf("%s lists %d platform packages, want %d", n, len(deps), len(targets))
			}
			for pkg, v := range deps {
				if v != npmTestVersion {
					t.Errorf("%s pins %s to %v, want the exact version", n, pkg, v)
				}
			}
		}
		if _, ok := m["os"]; ok {
			if _, ok := m["cpu"]; !ok {
				t.Errorf("%s states an os without a cpu", n)
			}
		}
	}
	if seen != 1 {
		t.Errorf("%d manifests list optional dependencies, want 1", seen)
	}
}

// TestNPMLauncherIsStatic checks the launcher is filled in and requires only the path and child process modules.
func TestNPMLauncherIsStatic(t *testing.T) {
	launcher, err := npmLauncher(npmTestName)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(launcher), launcherPlaceholder) {
		t.Error("the launcher keeps its placeholder")
	}
	if !strings.Contains(string(launcher), `"`+npmTestName+`"`) {
		t.Error("the launcher does not name its main package")
	}
	allowed := []string{"path", "child_process"}
	for _, m := range regexp.MustCompile(`require\("([^"]+)"\)`).FindAllStringSubmatch(string(launcher), -1) {
		if !slices.Contains(allowed, m[1]) {
			t.Errorf("the launcher requires %s", m[1])
		}
	}
}

// TestNPMRefusesInstallScript refuses a package that declares a script, and accepts the clean set.
func TestNPMRefusesInstallScript(t *testing.T) {
	set := npmTestSet(t)
	if err := checkNPMSet(npmTestName, npmTestVersion, set); err != nil {
		t.Fatalf("clean set refused: %v", err)
	}
	set[0].manifest.Scripts = map[string]string{"postinstall": "node setup.js"}
	if err := checkNPMSet(npmTestName, npmTestVersion, set); err == nil {
		t.Error("a seeded install script was accepted")
	}
}

// TestNPMRefusesMissingNoticeInPackage refuses a package whose notices are gone, and a build with no notice file.
func TestNPMRefusesMissingNoticeInPackage(t *testing.T) {
	set := npmTestSet(t)
	p := platformAt(set)
	kept := set[p].files[:0:0]
	for _, f := range set[p].files {
		if f.name != noticeFile {
			kept = append(kept, f)
		}
	}
	set[p].files = kept
	if err := checkNPMSet(npmTestName, npmTestVersion, set); err == nil {
		t.Error("a package without notices was accepted")
	}
	opts := wheelOpts(t)
	opts.Notice = filepath.Join(t.TempDir(), "missing.txt")
	if _, err := BuildNPMPackages(opts, npmTestName); err == nil {
		t.Error("a missing notice was accepted")
	}
}

// TestNPMRefusesVersionMismatch refuses a platform package at another version and a main package that pins a range.
func TestNPMRefusesVersionMismatch(t *testing.T) {
	set := npmTestSet(t)
	set[platformAt(set)].manifest.Version = "0.5.1"
	if err := checkNPMSet(npmTestName, npmTestVersion, set); err == nil {
		t.Error("a platform package at another version was accepted")
	}
	set = npmTestSet(t)
	main := mainAt(set)
	for k := range set[main].manifest.OptionalDependencies {
		set[main].manifest.OptionalDependencies[k] = "^" + npmTestVersion
		break
	}
	if err := checkNPMSet(npmTestName, npmTestVersion, set); err == nil {
		t.Error("a range pin was accepted")
	}
}

// TestNPMRefusesInvalidNameAndVersion refuses a name that is not an npm name and a version that is not a release.
func TestNPMRefusesInvalidNameAndVersion(t *testing.T) {
	for _, n := range []string{"", "Fathom", "@x", "@/fathom-lang"} {
		opts := wheelOpts(t)
		if _, err := BuildNPMPackages(opts, n); err == nil {
			t.Errorf("name %q was accepted", n)
		}
	}
	for _, v := range []string{"", "v", "dev", "0.5", "0.5.0-SNAPSHOT"} {
		opts := wheelOpts(t)
		opts.Version = v
		if _, err := BuildNPMPackages(opts, npmTestName); err == nil {
			t.Errorf("version %q was accepted", v)
		}
	}
}

// TestNPMRefusesSwappedPlatform refuses a binary whose header is another platform than its name.
func TestNPMRefusesSwappedPlatform(t *testing.T) {
	linux, err := os.ReadFile(filepath.Join(fixtureDir, "bin", "fathom-lang_linux_amd64"))
	if err != nil {
		t.Fatal(err)
	}
	opts := wheelOpts(t)
	opts.BinDir = stageBins(t, map[string][]byte{"fathom-lang_darwin_arm64": linux})
	if _, err := BuildNPMPackages(opts, npmTestName); err == nil {
		t.Error("a linux binary under a darwin name was accepted")
	}
}
