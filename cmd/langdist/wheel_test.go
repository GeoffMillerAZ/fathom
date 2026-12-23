package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// fixtureDir holds one static hello binary per target, built once for the package.
var fixtureDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "langdist-fixture-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fixtureDir = dir
	code := 1
	if err := buildFixtures(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

// buildFixtures cross-compiles a no-op main for each target into dir/bin with the standard library only.
func buildFixtures(dir string) error {
	src := filepath.Join(dir, "src")
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(src, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		return err
	}
	for _, t := range targets {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, t.binaryName()), "main.go")
		cmd.Dir = src
		cmd.Env = append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=", "GOPROXY=off", "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("build fixture %s: %v\n%s", t.binaryName(), err, out)
		}
	}
	return nil
}

// stageBins copies the fixture binaries into a fresh directory, replacing the named ones with the given bytes.
func stageBins(t *testing.T, replace map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for _, tg := range targets {
		data, ok := replace[tg.binaryName()]
		if !ok {
			var err error
			data, err = os.ReadFile(filepath.Join(fixtureDir, "bin", tg.binaryName()))
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, tg.binaryName()), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// wheelOpts returns valid options over the fixture binaries, with notices written to a temp dir.
func wheelOpts(t *testing.T) Options {
	t.Helper()
	dir := t.TempDir()
	license := filepath.Join(dir, "LICENSE.md")
	notice := filepath.Join(dir, "THIRD-PARTY-NOTICES.txt")
	if err := os.WriteFile(license, []byte("licence text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notice, []byte("notices text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Options{
		BinDir:  stageBins(t, nil),
		Version: "v0.5.0",
		OutDir:  t.TempDir(),
		License: license,
		Notice:  notice,
	}
}

func readWheel(t *testing.T, path string) map[string]*zip.File {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { zr.Close() })
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	return files
}

func memberBytes(t *testing.T, f *zip.File) []byte {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestWheelBuildsAreByteEqual builds twice into separate directories and compares every file.
func TestWheelBuildsAreByteEqual(t *testing.T) {
	opts := wheelOpts(t)
	first, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	opts2 := opts
	opts2.OutDir = t.TempDir()
	second, err := BuildWheels(opts2)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first, second) || len(first) != len(targets) {
		t.Fatalf("wheel names differ or count is wrong: %v vs %v", first, second)
	}
	for _, name := range first {
		a, err := os.ReadFile(filepath.Join(opts.OutDir, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(opts2.OutDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between two builds", name)
		}
	}
}

// TestWheelRecordDigestsMatch recounts every member digest and size and checks RECORD lists each one.
func TestWheelRecordDigestsMatch(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		files := readWheel(t, filepath.Join(opts.OutDir, name))
		recFile := ""
		for n := range files {
			if strings.HasSuffix(n, ".dist-info/RECORD") {
				recFile = n
			}
		}
		if recFile == "" {
			t.Fatalf("%s has no RECORD", name)
		}
		listed := map[string]bool{}
		for _, line := range strings.Split(strings.TrimSpace(string(memberBytes(t, files[recFile]))), "\n") {
			fields := strings.Split(line, ",")
			if len(fields) != 3 {
				t.Fatalf("%s: malformed RECORD line", name)
			}
			if fields[0] == recFile {
				if fields[1] != "" || fields[2] != "" {
					t.Errorf("%s: RECORD must not digest itself", name)
				}
				continue
			}
			f, ok := files[fields[0]]
			if !ok {
				t.Errorf("%s: RECORD lists missing member", name)
				continue
			}
			data := memberBytes(t, f)
			sum := sha256.Sum256(data)
			if want := "sha256=" + base64.RawURLEncoding.EncodeToString(sum[:]); fields[1] != want {
				t.Errorf("%s: digest mismatch for a member", name)
			}
			if fields[2] != fmt.Sprint(len(data)) {
				t.Errorf("%s: size mismatch for a member", name)
			}
			listed[fields[0]] = true
		}
		for n := range files {
			if n != recFile && !listed[n] {
				t.Errorf("%s: member not listed in RECORD", name)
			}
		}
	}
}

// TestWheelBinaryIsExecutable checks the binary's zip mode is 0755.
func TestWheelBinaryIsExecutable(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		files := readWheel(t, filepath.Join(opts.OutDir, name))
		found := false
		for n, f := range files {
			if strings.HasSuffix(n, ".data/scripts/fathom-lang") {
				found = true
				if f.Mode().Perm() != 0o755 {
					t.Errorf("%s: binary mode is %o, want 755", name, f.Mode().Perm())
				}
			}
		}
		if !found {
			t.Errorf("%s: no scripts/fathom-lang member", name)
		}
	}
}

// TestWheelHoldsOnlyLocator checks the module defines find_binary and nothing else, and that the licence and notices ship.
func TestWheelHoldsOnlyLocator(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	topLevel := regexp.MustCompile(`(?m)^(?:def|class) (\w+)|^(\w+) *=`)
	for _, name := range names {
		files := readWheel(t, filepath.Join(opts.OutDir, name))
		mod, ok := files["fathom_lang/__init__.py"]
		if !ok {
			t.Fatalf("%s: no module", name)
		}
		var defs []string
		for _, m := range topLevel.FindAllStringSubmatch(string(memberBytes(t, mod)), -1) {
			defs = append(defs, m[1]+m[2])
		}
		if !slices.Equal(defs, []string{"find_binary"}) {
			t.Errorf("%s: module defines %v, want only find_binary", name, defs)
		}
		var licenceSeen, noticeSeen bool
		for n, f := range files {
			if strings.HasSuffix(n, "/licenses/LICENSE.md") {
				licenceSeen = string(memberBytes(t, f)) == "licence text\n"
			}
			if strings.HasSuffix(n, "/licenses/THIRD-PARTY-NOTICES.txt") {
				noticeSeen = string(memberBytes(t, f)) == "notices text\n"
			}
		}
		if !licenceSeen || !noticeSeen {
			t.Errorf("%s: licence or third-party notices missing or altered", name)
		}
	}
}

// TestWheelMacTagFromMinos checks the macOS tag is the minimum version the binary states.
func TestWheelMacTagFromMinos(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range targets {
		if tg.goos != "darwin" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(fixtureDir, "bin", tg.binaryName()))
		if err != nil {
			t.Fatal(err)
		}
		info, err := inspectBinary(data)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(info.tag, "macosx_0_") {
			t.Fatalf("%s states no minimum version", tg.binaryName())
		}
		if want := "-py3-none-" + info.tag + ".whl"; !slices.ContainsFunc(names, func(n string) bool { return strings.HasSuffix(n, want) }) {
			t.Errorf("no wheel tagged %s for %s", info.tag, tg.binaryName())
		}
	}
}

// TestWheelLinuxTagsCoverBothFamilies checks each Linux wheel carries the manylinux and musllinux tags together.
func TestWheelLinuxTagsCoverBothFamilies(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"x86_64", "aarch64"} {
		want := "manylinux2014_" + arch + ".musllinux_1_1_" + arch + ".whl"
		if !slices.ContainsFunc(names, func(n string) bool { return strings.HasSuffix(n, want) }) {
			t.Errorf("no linux wheel ending %s", want)
		}
	}
	for _, name := range names {
		if !strings.Contains(name, "linux") {
			continue
		}
		files := readWheel(t, filepath.Join(opts.OutDir, name))
		for n, f := range files {
			if strings.HasSuffix(n, ".dist-info/WHEEL") {
				body := string(memberBytes(t, f))
				if strings.Count(body, "Tag: py3-none-") != 2 {
					t.Errorf("%s: WHEEL does not list both linux tags", name)
				}
			}
		}
	}
}

// TestWheelRefusesMissingNotice refuses a build whose third-party notices do not exist or are empty.
func TestWheelRefusesMissingNotice(t *testing.T) {
	opts := wheelOpts(t)
	opts.Notice = filepath.Join(t.TempDir(), "missing.txt")
	if _, err := BuildWheels(opts); err == nil {
		t.Error("a missing notice was accepted")
	}
	empty := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	opts.Notice = empty
	if _, err := BuildWheels(opts); err == nil {
		t.Error("an empty notice was accepted")
	}
}

// TestWheelRefusesMissingLicence refuses a build with no licence text.
func TestWheelRefusesMissingLicence(t *testing.T) {
	opts := wheelOpts(t)
	opts.License = filepath.Join(t.TempDir(), "missing")
	if _, err := BuildWheels(opts); err == nil {
		t.Error("a missing licence was accepted")
	}
}

// TestWheelRefusesSwappedPlatform refuses a binary whose header is another platform than its name.
func TestWheelRefusesSwappedPlatform(t *testing.T) {
	linux, err := os.ReadFile(filepath.Join(fixtureDir, "bin", "fathom-lang_linux_amd64"))
	if err != nil {
		t.Fatal(err)
	}
	opts := wheelOpts(t)
	opts.BinDir = stageBins(t, map[string][]byte{"fathom-lang_darwin_arm64": linux})
	if _, err := BuildWheels(opts); err == nil {
		t.Error("a linux binary under a darwin name was accepted")
	}
}

// TestWheelRefusesInvalidVersion refuses versions that do not convert to PEP 440.
func TestWheelRefusesInvalidVersion(t *testing.T) {
	for _, v := range []string{"", "v", "0.5.0-SNAPSHOT", "0.5.0-1", "dev"} {
		opts := wheelOpts(t)
		opts.Version = v
		if _, err := BuildWheels(opts); err == nil {
			t.Errorf("version %q was accepted", v)
		}
	}
}

// TestWheelVersionConvertsToPEP440 checks the normalised forms of release and pre-release versions.
func TestWheelVersionConvertsToPEP440(t *testing.T) {
	cases := map[string]string{
		"0.5.0":        "0.5.0",
		"v0.5.0":       "0.5.0",
		"v01.2":        "1.2",
		"0.5.0-rc.1":   "0.5.0rc1",
		"1.0.0-beta.2": "1.0.0b2",
		"1.0.0-alpha":  "1.0.0a0",
	}
	for in, want := range cases {
		got, err := pep440Version(in)
		if err != nil || got != want {
			t.Errorf("pep440Version(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// TestWheelFilesHaveFixedTimes checks every member carries the fixed timestamp, so the build reads no clock.
func TestWheelFilesHaveFixedTimes(t *testing.T) {
	opts := wheelOpts(t)
	names, err := BuildWheels(opts)
	if err != nil {
		t.Fatal(err)
	}
	files := readWheel(t, filepath.Join(opts.OutDir, names[0]))
	for n, f := range files {
		if !f.Modified.Equal(wheelTime) {
			t.Errorf("member %s has a moving timestamp", n)
		}
	}
}
