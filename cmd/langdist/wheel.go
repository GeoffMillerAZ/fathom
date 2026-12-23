package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	distName = "fathom-lang"
	pkgName  = "fathom_lang"
	// pyModule is the one module every wheel installs.
	pyModule = `"""Provisional. Locates the fathom-lang binary installed with this package."""

import os
import shutil
import sysconfig


def find_binary():
    """Return the path to fathom-lang, or None when it is not installed."""
    name = "fathom-lang"
    candidate = os.path.join(sysconfig.get_path("scripts"), name)
    if os.path.isfile(candidate) and os.access(candidate, os.X_OK):
        return candidate
    return shutil.which(name)
`
)

// wheelTime is the one timestamp every wheel member carries.
var wheelTime = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// target is one platform a wheel is built for.
type target struct{ goos, goarch string }

// targets lists the four platforms, one wheel each.
var targets = []target{
	{"darwin", "amd64"},
	{"darwin", "arm64"},
	{"linux", "amd64"},
	{"linux", "arm64"},
}

func (t target) binaryName() string { return "fathom-lang_" + t.goos + "_" + t.goarch }

// Options configures BuildWheels.
type Options struct {
	BinDir  string // directory holding fathom-lang_<goos>_<goarch> for each target
	Version string // release version, converted to PEP 440
	OutDir  string // directory the wheels are written into
	License string // licence text shipped in each wheel
	Notice  string // third-party notices shipped in each wheel
}

// BuildWheels writes one wheel per target into opts.OutDir and returns the wheel file names, sorted.
// It refuses to build without the licence and notices, a version that does not convert to PEP 440, and a
// binary whose header names another platform than its file name.
func BuildWheels(opts Options) ([]string, error) {
	if opts.BinDir == "" || opts.OutDir == "" {
		return nil, errors.New("binary and output directories are required")
	}
	ver, err := pep440Version(opts.Version)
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
	var names []string
	for _, t := range targets {
		data, info, err := readTargetBinary(opts.BinDir, t)
		if err != nil {
			return nil, err
		}
		name, err := writeWheel(opts.OutDir, ver, info.tag, data, licence, notice)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// readTargetBinary reads one target's binary from dir and refuses a header that names another platform.
func readTargetBinary(dir string, t target) ([]byte, binaryInfo, error) {
	data, err := os.ReadFile(filepath.Join(dir, t.binaryName()))
	if err != nil {
		return nil, binaryInfo{}, fmt.Errorf("read %s: %w", t.binaryName(), err)
	}
	info, err := inspectBinary(data)
	if err != nil {
		return nil, binaryInfo{}, fmt.Errorf("%s: %w", t.binaryName(), err)
	}
	if info.goos != t.goos || info.goarch != t.goarch {
		return nil, binaryInfo{}, fmt.Errorf("%s holds a %s/%s binary", t.binaryName(), info.goos, info.goarch)
	}
	return data, info, nil
}

func readNonEmpty(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("file is empty")
	}
	return data, nil
}

// pep440Pattern accepts a numeric release with an optional alpha, beta or release candidate suffix.
var pep440Pattern = regexp.MustCompile(`^v?([0-9]+(?:\.[0-9]+)*)(?:-?(alpha|beta|rc|a|b)\.?([0-9]+)?)?$`)

var pep440Pre = map[string]string{"alpha": "a", "a": "a", "beta": "b", "b": "b", "rc": "rc"}

// pep440Version converts a release version to its PEP 440 form, and refuses what does not convert.
func pep440Version(v string) (string, error) {
	m := pep440Pattern.FindStringSubmatch(v)
	if m == nil {
		return "", errors.New("version does not convert to PEP 440")
	}
	parts := strings.Split(m[1], ".")
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return "", errors.New("version does not convert to PEP 440")
		}
		parts[i] = strconv.Itoa(n)
	}
	out := strings.Join(parts, ".")
	if m[2] != "" {
		num := 0
		if m[3] != "" {
			n, err := strconv.Atoi(m[3])
			if err != nil {
				return "", errors.New("version does not convert to PEP 440")
			}
			num = n
		}
		out += pep440Pre[m[2]] + strconv.Itoa(num)
	}
	return out, nil
}

// binaryInfo is what a binary's header states: its platform and the wheel tag it earns.
type binaryInfo struct {
	goos, goarch string
	tag          string
}

// inspectBinary reads the platform from the header. A Linux binary must be static, and a macOS binary must
// state a minimum version, which becomes its tag.
func inspectBinary(data []byte) (binaryInfo, error) {
	if f, err := elf.NewFile(bytes.NewReader(data)); err == nil {
		return inspectELF(f)
	}
	if f, err := macho.NewFile(bytes.NewReader(data)); err == nil {
		return inspectMachO(f)
	}
	return binaryInfo{}, errors.New("binary is neither ELF nor single-arch Mach-O")
}

func inspectELF(f *elf.File) (binaryInfo, error) {
	var arch string
	switch f.Machine {
	case elf.EM_X86_64:
		arch = "amd64"
	case elf.EM_AARCH64:
		arch = "arm64"
	default:
		return binaryInfo{}, errors.New("ELF machine is not amd64 or arm64")
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			return binaryInfo{}, errors.New("Linux binary is dynamically linked")
		}
	}
	libs, err := f.ImportedLibraries()
	if err != nil {
		return binaryInfo{}, fmt.Errorf("read ELF imports: %w", err)
	}
	if len(libs) > 0 {
		return binaryInfo{}, errors.New("Linux binary is dynamically linked")
	}
	a := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[arch]
	return binaryInfo{goos: "linux", goarch: arch, tag: "manylinux2014_" + a + ".musllinux_1_1_" + a}, nil
}

const (
	lcVersionMinMacOSX = 0x24
	lcBuildVersion     = 0x32
	platformMacOS      = 1
)

func inspectMachO(f *macho.File) (binaryInfo, error) {
	var arch, macArch string
	switch f.Cpu {
	case macho.CpuAmd64:
		arch, macArch = "amd64", "x86_64"
	case macho.CpuArm64:
		arch, macArch = "arm64", "arm64"
	default:
		return binaryInfo{}, errors.New("Mach-O cpu is not amd64 or arm64")
	}
	major, minor, err := machoMinos(f)
	if err != nil {
		return binaryInfo{}, err
	}
	if major == 0 {
		return binaryInfo{}, errors.New("binary states no minimum macOS version")
	}
	tag := fmt.Sprintf("macosx_%d_%d_%s", major, minor, macArch)
	return binaryInfo{goos: "darwin", goarch: arch, tag: tag}, nil
}

// machoMinos reads the minimum macOS version from the load commands: LC_BUILD_VERSION, or the older
// LC_VERSION_MIN_MACOSX. The packed version is xxxx.yy.zz in nibbles of 16, 8 and 8 bits.
func machoMinos(f *macho.File) (major, minor uint32, err error) {
	for _, l := range f.Loads {
		b := l.Raw()
		if len(b) < 16 {
			continue
		}
		switch f.ByteOrder.Uint32(b[0:4]) {
		case lcBuildVersion:
			if f.ByteOrder.Uint32(b[8:12]) != platformMacOS {
				return 0, 0, errors.New("build version command is not macOS")
			}
			v := f.ByteOrder.Uint32(b[12:16])
			return v >> 16, (v >> 8) & 0xff, nil
		case lcVersionMinMacOSX:
			v := f.ByteOrder.Uint32(b[8:12])
			return v >> 16, (v >> 8) & 0xff, nil
		}
	}
	return 0, 0, errors.New("binary has no minimum version command")
}

// member is one file in a wheel.
type member struct {
	name string
	data []byte
	exec bool
}

// writeWheel writes one wheel into dir and returns its file name.
func writeWheel(dir, ver, tag string, bin, licence, notice []byte) (string, error) {
	distInfo := pkgName + "-" + ver + ".dist-info"
	members := []member{
		{name: pkgName + "/__init__.py", data: []byte(pyModule)},
		{name: pkgName + "/" + pyTypesFile, data: []byte(pyTypes)},
		{name: pkgName + "/py.typed"},
		{name: pkgName + "-" + ver + ".data/scripts/" + distName, data: bin, exec: true},
		{name: distInfo + "/METADATA", data: metadata(ver, "LICENSE.md", "THIRD-PARTY-NOTICES.txt")},
		{name: distInfo + "/WHEEL", data: wheelFile(tag)},
		{name: distInfo + "/licenses/LICENSE.md", data: licence},
		{name: distInfo + "/licenses/THIRD-PARTY-NOTICES.txt", data: notice},
	}
	sort.Slice(members, func(i, j int) bool { return members[i].name < members[j].name })
	members = append(members, member{name: distInfo + "/RECORD", data: record(members, distInfo+"/RECORD")})

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range members {
		mode := fs.FileMode(0o644)
		if m.exec {
			mode = 0o755
		}
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate, Modified: wheelTime}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			return "", err
		}
		if _, err := w.Write(m.data); err != nil {
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s-py3-none-%s.whl", pkgName, ver, tag)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644); err != nil {
		return "", err
	}
	return name, nil
}

func metadata(ver, licence, notice string) []byte {
	return []byte("Metadata-Version: 2.1\n" +
		"Name: " + distName + "\n" +
		"Version: " + ver + "\n" +
		"Summary: The fathom-lang binary, with a locator for it\n" +
		"Requires-Python: >=3\n" +
		"License-File: " + licence + "\n" +
		"License-File: " + notice + "\n" +
		"Description-Content-Type: text/markdown\n\n" + readme)
}

// wheelFile lists each compatible tag on its own line, which is how a multi-tag wheel names its tags.
func wheelFile(tag string) []byte {
	var b strings.Builder
	b.WriteString("Wheel-Version: 1.0\nGenerator: langdist\nRoot-Is-Purelib: false\n")
	for _, t := range strings.Split(tag, ".") {
		b.WriteString("Tag: py3-none-" + t + "\n")
	}
	return []byte(b.String())
}

// record lists every member with an unpadded URL-safe base64 SHA-256 and a size. The RECORD line itself
// carries no digest.
func record(members []member, self string) []byte {
	var b strings.Builder
	for _, m := range members {
		sum := sha256.Sum256(m.data)
		b.WriteString(m.name + ",sha256=" + base64.RawURLEncoding.EncodeToString(sum[:]) + "," + strconv.Itoa(len(m.data)) + "\n")
	}
	b.WriteString(self + ",,\n")
	return []byte(b.String())
}
