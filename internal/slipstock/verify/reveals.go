// Copied from slipstock. Return a fix with: slipstock back slipstock

// Copyright 2026 Geoff Miller
// SPDX-License-Identifier: Apache-2.0

package verify

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
)

// Rules decide what a public project must not show.
type Rules struct {
	Module string   // the project's own module path
	Kits   []string // names of the kits it copies from
	Allow  []string // texts that are fine
}

var (
	homePath   = regexp.MustCompile(`(?:^|[^\w./-]|file://)((?:/Users|/home|/Volumes)/([\w.-]+)|[A-Za-z]:\\{1,2}Users\\{1,2}([\w.-]+))`)
	email      = regexp.MustCompile(`([\w.%+-]+)@((?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,})\b`)
	repository = regexp.MustCompile(`((?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,})(?::\d+/|[/:])([\w.-]+)/([\w.-]+)`)
	// The n of a line break in a string can stand right before a file name that starts with an at sign.
	fileName   = regexp.MustCompile(`(?i)\.(md|png|jpe?g|gif|svg|webp|css|js|ts|go|json|ya?ml|html)$`)
	outsideMod = regexp.MustCompile(`=>\s*(\.\.[/\\]\S*|/\S+)`)
)

// Keys and tokens that are known by their shape. In front of one stands the start of the line, a character that
// is not part of a word, or the n, r or t of a break or a tab in a string.
var secrets = []struct {
	what  string
	shape *regexp.Regexp
}{
	{"a private key", regexp.MustCompile(`(-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----)`)},
	{"a GitHub token", secret(`gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}`)},
	{"a GitLab token", secret(`glpat-[A-Za-z0-9_-]{20,}`)},
	{"an AWS access key", secret(`(?:AKIA|ASIA)[0-9A-Z]{16}`)},
	{"a Slack token", secret(`xox[abposr]-[0-9]{6,}-[A-Za-z0-9-]{8,}`)},
	{"a Google API key", secret(`AIza[0-9A-Za-z_-]{35}`)},
	{"a Stripe key", secret(`[rs]k_live_[0-9A-Za-z]{20,}`)},
	{"an API key", secret(`sk-(?:proj|ant)-[A-Za-z0-9_-]{32,}`)},
	{"an npm token", secret(`npm_[A-Za-z0-9]{36}`)},
}

func secret(shape string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9]|\\[nrt])(` + shape + `)`)
}

// Names that documentation uses for a person who does not exist.
var nobody = []string{"user", "username", "me", "you", "name", "example", "someone", "runner", "dev"}

// Scan returns what a file's content reveals: a folder of somebody's machine, an email address, the address of a
// private repository, or a private key or access token of a common shape. A repository counts as private when it
// carries the name of a kit in the lock, or when it belongs to the owner of this project and is not this project.
// Passwords, names and host names have no shape to look for, so Scan does not find them.
func (r Rules) Scan(file string, data []byte) []Problem {
	var problems []Problem
	allowed := func(text string) bool {
		return slices.ContainsFunc(r.Allow, func(allowed string) bool { return strings.EqualFold(allowed, text) })
	}
	report := func(line int, text, what string) {
		if !allowed(text) {
			problems = append(problems, Problem{Kind: Reveals, File: file, Line: line, Text: what + " " + text})
		}
	}
	own := strings.Split(r.Module, "/")
	binary := bytes.IndexByte(data, 0) >= 0
	number := 0
	for raw := range bytes.Lines(data) {
		number++
		at := number
		if binary {
			at = 0
		}
		for _, s := range secrets {
			for _, m := range s.shape.FindAllSubmatch(raw, -1) {
				text := string(m[1])
				// A key that ends in EXAMPLE is one that documentation invented.
				if allowed(text) || strings.HasSuffix(text, "EXAMPLE") {
					continue
				}
				// The report goes into logs, so it shows only how a token starts. A key's first line says nothing.
				if !strings.HasPrefix(text, "-----") {
					text = "that starts with " + text[:8]
				}
				problems = append(problems, Problem{Kind: Reveals, File: file, Line: at, Text: s.what + " " + text})
			}
		}
		for _, m := range homePath.FindAllSubmatch(raw, -1) {
			name := strings.ToLower(string(m[2]) + string(m[3]))
			if !slices.Contains(nobody, name) {
				report(at, string(m[1]), "the path")
			}
		}
		if bytes.IndexByte(raw, '@') >= 0 && !binary {
			for _, m := range email.FindAllSubmatch(raw, -1) {
				if string(m[1]) != "git" && !exampleDomain(strings.ToLower(string(m[2]))) && !fileName.Match(m[2]) {
					report(at, string(m[0]), "the email address")
				}
			}
		}
		for rest := raw; ; {
			m := repository.FindSubmatchIndex(rest)
			if m == nil {
				break
			}
			host, owner, repo := string(rest[m[2]:m[3]]), string(rest[m[4]:m[5]]), strings.TrimSuffix(strings.TrimRight(string(rest[m[6]:m[7]]), "."), ".git")
			rest = rest[m[3]:] // One address can hold another, as in pkg.go.dev/github.com/owner/kit.
			// Something can stand right before the host, such as www. or the t of a tab in a string.
			mine := len(own) >= 3 && strings.HasSuffix(strings.ToLower(host), strings.ToLower(own[0])) && strings.EqualFold(owner, own[1])
			if mine && strings.EqualFold(repo, own[2]) {
				continue
			}
			if mine || slices.ContainsFunc(r.Kits, func(kit string) bool { return strings.EqualFold(kit, repo) }) {
				report(at, host+"/"+owner+"/"+repo, "the repository")
			}
		}
	}
	return problems
}

func (r Rules) scanMod(modFile []byte) []Problem {
	problems := r.Scan("go.mod", modFile)
	number := 0
	for line := range bytes.Lines(modFile) {
		number++
		if m := outsideMod.FindSubmatch(line); m != nil {
			problems = append(problems, Problem{Kind: Reveals, File: "go.mod", Line: number, Text: "that it needs the folder " + string(m[1]) + ", which nobody else has"})
		}
	}
	return problems
}

func exampleDomain(domain string) bool {
	for _, reserved := range []string{"example.com", "example.org", "example.net", "example", "test", "invalid", "localhost", "users.noreply.github.com"} {
		if domain == reserved || strings.HasSuffix(domain, "."+reserved) {
			return true
		}
	}
	return false
}
