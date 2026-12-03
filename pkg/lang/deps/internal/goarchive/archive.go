// Package goarchive owns the portable grammar for versioned Go edge targets.
package goarchive

import (
	"regexp"
	"strings"

	"golang.org/x/mod/module"
)

//go:generate go run generate.go

const (
	host    = `[a-z0-9]+(-[a-z0-9]+)*(\.[a-z0-9]+(-[a-z0-9]+)*)+`
	segment = `[A-Za-z0-9]+([._-][A-Za-z0-9]+)*`
	// PathPattern and ExcludedPathPattern also generate the CUE path constraint.
	PathPattern = "^" + host + "(/" + segment + ")*$"
	// Only terminal vendor is permitted. Windows reserves the basename
	// before the first dot, regardless of case.
	ExcludedPathPattern = `(^|/)vendor/|(?i:(^|/)(con|prn|aux|nul|com[1-9]|lpt[1-9])([.]|/|$))`

	decimal                 = `(0|[1-9][0-9]*)`
	prereleaseID            = `(` + decimal + `|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`
	CanonicalVersionPattern = `^v` + decimal + `[.]` + decimal + `[.]` + decimal +
		`(-` + prereleaseID + `([.]` + prereleaseID + `)*)?([+]incompatible)?$`
	SlashVersionPattern = `/v[0-9.]+$`
	SlashMajorPattern   = `/v([2-9]|[1-9][0-9]+)$`
	GopkgMajorPattern   = `[.]v(0|[1-9][0-9]*(-unstable)?)$`
)

var (
	pathPattern  = regexp.MustCompile(PathPattern)
	excludedPath = regexp.MustCompile(ExcludedPathPattern)
)

// IsPinnedTarget identifies versioned external identities in the Go namespace.
func IsPinnedTarget(target, version string) bool {
	return version != "" && strings.HasPrefix(target, "go:")
}

// AdmitsImport accepts the same closed portable path grammar for a single
// package or either component of a module and package identity.
func AdmitsImport(operand string) bool {
	return len(operand) <= 512 && pathPattern.MatchString(operand) && !excludedPath.MatchString(operand)
}

// AdmitsTarget checks the archive identity. A legacy single-path attestation
// names just the package. A pair also names its governing module and version.
func AdmitsTarget(target, version string) bool {
	operand, hasNamespace := strings.CutPrefix(target, "go:")
	if !hasNamespace || version == "" {
		return false
	}
	mod, pkg, paired := strings.Cut(operand, "+")
	if !paired {
		return AdmitsImport(operand)
	}
	return AdmitsImport(mod) && AdmitsImport(pkg) && (pkg == mod || strings.HasPrefix(pkg, mod+"/")) &&
		module.CanonicalVersion(version) == version && module.Check(mod, version) == nil
}
