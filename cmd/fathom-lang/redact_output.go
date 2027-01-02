package main

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"slices"
)

// The LP2-31 rule: cloud keys, forge tokens and URL passwords print from no verb but annotate, which returns the
// caller's own input. It is applied to the text on the way out, in a value position and a reference position alike,
// so no verb has to remember it. Only known shapes match, and every other byte is written as it was.

// The text before a shape is kept. It may be a JSON escape, such as the \n before a key on a new line.
var cloudKeyRe = regexp.MustCompile(`(^|[^A-Za-z0-9]|\\[nrt])((?:AKIA|ASIA)[0-9A-Z]{16})\b`)

var forgeTokenRe = regexp.MustCompile(`(^|[^A-Za-z0-9]|\\[nrt])(gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,}|glpat-[A-Za-z0-9_\-]{20,})`)

// A password character. JSON writes &, < and > as a \u escape, which is part of the password.
const passwordChar = `(?:[^/\\?#\s"'<>@]|\\u00(?:26|3c|3e))`

// urlPasswordRe is scheme://user:password@, and :/ where a path join collapsed the slashes.
var urlPasswordRe = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://?[^/\\?#\s"'<>@:]*:)(` + passwordChar + `+)@(sha(?:256|384|512):[0-9A-Fa-f]+)?`)

// barePasswordRe is user:password@host with no scheme, as an image reference writes it. The host must look like one,
// so a package alias (npm:name@1.0.0) does not match.
var barePasswordRe = regexp.MustCompile(`((?:^|[\s"'=,(\[{>|;]|\\[nrt])([A-Za-z0-9._%+\-]+):)(` + passwordChar + `+)@` +
	`((?:[A-Za-z0-9\-]+\.)+[A-Za-z]{2,}|localhost|(?:[0-9]{1,3}\.){3}[0-9]{1,3})`)

// Every match of a rule holds one of its marks. No match holds a newline, so a line without a mark is written as it is.
var (
	cloudKeyMarks   = [][]byte{[]byte("AKIA"), []byte("ASIA")}
	forgeTokenMarks = [][]byte{
		[]byte("ghp_"), []byte("gho_"), []byte("ghu_"), []byte("ghs_"), []byte("ghr_"), []byte("github_pat_"), []byte("glpat-"),
	}
	passwordMarks = [][]byte{[]byte("@")}
)

func holdsMark(b []byte, marks [][]byte) bool {
	return slices.ContainsFunc(marks, func(m []byte) bool { return bytes.Contains(b, m) })
}

// redactSecrets replaces each credential of a known shape with a marker that names its kind. It returns b itself when
// nothing in it can match.
func redactSecrets(b []byte) []byte {
	cloud, forge, password := holdsMark(b, cloudKeyMarks), holdsMark(b, forgeTokenMarks), holdsMark(b, passwordMarks)
	if !cloud && !forge && !password {
		return b
	}
	out := make([]byte, 0, len(b))
	for line := range bytes.Lines(b) {
		if cloud && holdsMark(line, cloudKeyMarks) {
			line = cloudKeyRe.ReplaceAll(line, []byte("${1}[redacted:cloud-key]"))
		}
		if forge && holdsMark(line, forgeTokenMarks) {
			line = forgeTokenRe.ReplaceAll(line, []byte("${1}[redacted:forge-token]"))
		}
		if password && holdsMark(line, passwordMarks) {
			line = redactPasswords(line)
		}
		out = append(out, line...)
	}
	return out
}

func redactPasswords(b []byte) []byte {
	b = urlPasswordRe.ReplaceAllFunc(b, func(m []byte) []byte {
		sub := urlPasswordRe.FindSubmatch(m)
		// docker://alpine:3.19@sha256:... is an image pinned by digest, not a user and a password.
		image := bytes.HasPrefix(sub[1], []byte("docker://")) || bytes.HasPrefix(sub[1], []byte("oci://"))
		if image && len(sub[3]) > 0 {
			return m
		}
		return []byte(string(sub[1]) + "[redacted:url-password]@" + string(sub[3]))
	})
	return barePasswordRe.ReplaceAllFunc(b, func(m []byte) []byte {
		sub := barePasswordRe.FindSubmatch(m)
		// A scoped rollup id such as "ext:npm:@example.test/pkg" looks
		// like userinfo. Only the literal npm: occupies the password slot.
		// Keep masking other ext: values and URLs, including in the suffix.
		if bytes.HasPrefix(m, []byte(`"ext:npm:@`)) {
			return m
		}
		switch string(sub[2]) {
		case "npm", "jsr", "workspace", "catalog", "patch", "file", "link", "portal", "mailto", "sip", "sips", "xmpp",
			"redacted": // the last is a marker of this file
			return m
		}
		return []byte(string(sub[1]) + "[redacted:url-password]@" + string(sub[4]))
	})
}

// redactEntry applies the rule inside an archive child, since the archive's frames cannot be rewritten after it.
func redactEntry(entry fileResult) (fileResult, error) {
	data, err := json.Marshal(entry)
	if err != nil {
		return fileResult{}, err
	}
	clean := redactSecrets(data)
	if bytes.Equal(clean, data) {
		return entry, nil
	}
	var out fileResult
	return out, json.Unmarshal(clean, &out)
}

// unredacted is out without the rule, for output that is frames another reader takes apart.
func unredacted(out io.Writer) io.Writer {
	if r, ok := out.(*redactingWriter); ok {
		return r.w
	}
	return out
}

// redactingWriter writes whole lines through redactSecrets, so a credential split over two writes is still seen. No
// shape holds a newline. flush writes the line that has no end.
type redactingWriter struct {
	w    io.Writer
	rest []byte
	err  error
}

func (r *redactingWriter) Write(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	at := bytes.LastIndexByte(p, '\n')
	if at < 0 {
		r.rest = append(r.rest, p...)
		return len(p), nil
	}
	r.rest = append(r.rest, p[:at+1]...)
	r.flush()
	r.rest = append(r.rest, p[at+1:]...)
	return len(p), r.err
}

func (r *redactingWriter) flush() {
	if len(r.rest) == 0 || r.err != nil {
		return
	}
	_, r.err = r.w.Write(redactSecrets(r.rest))
	r.rest = r.rest[:0]
}
