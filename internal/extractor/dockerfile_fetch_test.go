package extractor

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func dockerFetched(src string) (facts, unknowns []string) {
	var doc DocResult
	readDockerfileFacts("svc", "Dockerfile", []byte(src), &doc)
	for _, f := range doc.Facts {
		for _, p := range []string{"docker.add.", "docker.download."} {
			if strings.HasPrefix(f.Key, p) {
				facts = append(facts, strings.TrimPrefix(f.Key, "docker.")+"="+f.Value+"@"+strconv.Itoa(f.Line))
			}
		}
	}
	for _, u := range doc.Unresolved {
		if u.Edge == "docker.add" || u.Edge == "docker.run" {
			unknowns = append(unknowns, u.Reason+"@"+strconv.Itoa(u.Line))
		}
	}
	return facts, unknowns
}

func TestReadDockerFetches(t *testing.T) {
	get := func(n, piped, verification, line string) []string {
		return []string{"download." + n + ".piped_to_shell=" + piped + "@" + line, "download." + n + ".verification=" + verification + "@" + line}
	}
	add := func(kind, integrity string) []string {
		return []string{"add.0.kind=" + kind + "@2", "add.0.integrity=" + integrity + "@2"}
	}
	hex := strings.Repeat("a", 40)
	for _, tc := range []struct {
		name, body      string
		facts, unknowns []string
	}{
		{"http", "ADD https://h.test/a /a", add("http", "none"), nil},
		{"digest", "ADD --checksum=sha256:" + strings.Repeat("0", 64) + " https://h.test/a /a", add("http", "checksum"), nil},
		{"bad digest", "ADD --checksum=abc https://h.test/a /a", add("http", "unknown"), []string{"unsupported-form@2"}},
		{"digest variable", "ADD --checksum=${SUM} https://h.test/a /a", add("http", "expression"), nil},
		{"git tag", "ADD https://h.test/r.git#v1 /a", add("git", "none"), nil},
		{"git commit", "ADD git@h.test:o/r.git#" + hex + ":sub /a", add("git", "commit"), nil},
		{"git query", "ADD https://h.test/r.git?commit=" + hex + " /a", add("git", "commit"), nil},
		{"git ref variable", "ADD https://h.test/r.git#${V} /a", add("git", "expression"), nil},
		{"json", `ADD ["https://h.test/a", "/a"]`, add("http", "none"), nil},
		{"variable end", "ADD https://h.test/${F} /a", add("unknown", "none"), []string{"unsupported-form@2"}},
		{"whole variable", "ADD ${URL} /a", nil, []string{"expression@2"}},
		{"local", "ADD a.tgz /a", nil, nil},
		{"pipe", "RUN curl https://h.test/i | sh", get("0", "yes", "absent", "2"), nil},
		{"tee and sudo", "RUN wget -qO- u | tee f | sudo bash -s --", get("0", "yes", "absent", "2"), nil},
		{"not a shell", "RUN curl u | tar xz", get("0", "no", "absent", "2"), nil},
		{"script argument", "RUN curl u | sh install.sh", get("0", "unknown", "absent", "2"), nil},
		{"substitution", `RUN eval "$(curl u)"`, get("0", "unknown", "unknown", "2"), []string{"nested-shell@2"}},
		{"sum", "RUN curl -o f u && echo x | sha256sum -c -", get("0", "no", "present", "2"), nil},
		{"dearmor", "RUN curl u | gpg --dearmor", get("0", "no", "absent", "2"), nil},
		{"gpg2 verifies", "RUN curl u && gpg2 --verify s f", get("0", "no", "present", "2"), nil},
		{"gpgv2 verifies", "RUN curl u && gpgv2 s f", get("0", "no", "present", "2"), nil},
		{"piped to source", "RUN curl u | source /dev/stdin", get("0", "unknown", "absent", "2"), nil},
		{"piped to dot", "RUN curl u | . /dev/stdin", get("0", "unknown", "absent", "2"), nil},
		{"piped to dot in braces", "RUN curl u | { . /dev/stdin; }", get("0", "unknown", "absent", "2"), nil},
		{"piped to command dot", "RUN curl u | command . /dev/stdin", get("0", "unknown", "absent", "2"), nil},
		{"continued", "RUN true && \\\n# note\n\n    curl u \\\n    && wget u", append(get("0", "no", "absent", "5"), get("1", "no", "absent", "6")...), nil},
		{"flags", "RUN --network=none \\\n  curl u", get("0", "no", "absent", "3"), nil},
		{"exec", `RUN ["curl", "u"]`, get("0", "no", "absent", "2"), nil},
		{"exec shell", `RUN ["sh", "-c", "curl u"]`, nil, []string{"nested-shell@2"}},
		{"nested", `RUN bash -c "curl u | sh"`, nil, []string{"nested-shell@2"}},
		{"variable name", "RUN $FETCH u", nil, []string{"variable-command@2"}},
		{"installed", "RUN apt-get install curl wget && command -v curl", nil, nil},
		{"wrapper option", "RUN sudo -u me curl u", get("0", "no", "absent", "2"), nil},
		{"option value before shell", "RUN curl u | sudo -u root sh", get("0", "yes", "absent", "2"), nil},
		{"env value option", "RUN curl u | env -u X sh", get("0", "yes", "absent", "2"), nil},
		{"clustered value option", "RUN curl u | sudo -Eu root sh", get("0", "yes", "absent", "2"), nil},
		{"unknown wrapper option", "RUN curl u | sudo --frob root sh", get("0", "unknown", "unknown", "2"), []string{"wrapped-command@2"}},
		{"sudo shell", "RUN curl u | sudo -s", get("0", "unknown", "unknown", "2"), []string{"wrapped-command@2"}},
		{"unreadable", "RUN curl u && (", nil, []string{"parse-error@2"}},
		{"shell", "SHELL [\"pwsh\"]\nRUN curl u", nil, []string{"shell-instruction@3"}},
		{"heredoc", "RUN <<EOF\nset -e\n\tcurl u | sh\nEOF", get("0", "yes", "absent", "4"), nil},
		{"fed heredoc", "RUN bash <<EOF\ncurl u\nEOF", get("0", "no", "absent", "3"), nil},
		{"data heredoc", "RUN cat <<EOF >f\ncurl u\nEOF", nil, nil},
		{"python", "RUN <<EOF\n#!/usr/bin/env python3\ncurl\nEOF", nil, []string{"script-interpreter@3"}},
		{"unread heredoc", "RUN python3 <<EOF && curl u\nx\nEOF", get("0", "no", "unknown", "2"), []string{"script-interpreter@3"}},
		{"unread script", "RUN <<A <<B\n#!/usr/bin/env python3\nx\nA\ncurl u\nB", get("0", "no", "unknown", "6"), []string{"script-interpreter@3"}},
		{"escape", "RUN echo `\n  && curl u", nil, nil},
	} {
		src := "FROM scratch\n" + tc.body + "\n"
		if tc.name == "escape" {
			src = "# escape=`\nFROM scratch\n" + tc.body + "\n"
			tc.facts = get("0", "no", "absent", "4")
		}
		facts, unknowns := dockerFetched(src)
		if !slices.Equal(facts, tc.facts) || !slices.Equal(unknowns, tc.unknowns) {
			t.Errorf("%s: %q %q, want %q %q", tc.name, facts, unknowns, tc.facts, tc.unknowns)
		}
	}
}

func TestDockerFetchesRemoteTestMatchesDeps(t *testing.T) {
	body := func(path, name string) string {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		_, after, found := strings.Cut(string(src), "func "+name+"(source string) bool {")
		out, _, closed := strings.Cut(after, "\n}\n")
		if !found || !closed {
			t.Fatalf("%s: no %s", path, name)
		}
		return out
	}
	if a, b := body("dockerfile_fetch.go", "dockerRemoteSource"), body("../../pkg/lang/deps/dockerfile.go", "dockerRemote"); a != b {
		t.Errorf("remote tests differ: %q, %q", a, b)
	}
}

// The truth is written by calibration/oracles/lang-library/lp2-55c: ADD by
// BuildKit's parser, RUN commands by mvdan.cc/sh.
func TestDockerFetchesAgreeWithNativeParsers(t *testing.T) {
	const dir = "testdata/dockerfetch"
	recorded, err := os.ReadFile(dir + "/native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native map[string]struct {
		Adds []struct {
			Line            int
			Kind, Integrity string
		}
		Downloads []struct {
			Line         int
			Piped        string `json:"piped_to_shell"`
			Verification string
		}
	}
	if err := json.Unmarshal(recorded, &native); err != nil || len(native) != 2 {
		t.Fatalf("%d recorded: %v", len(native), err)
	}
	// The only native commands that may be missed: a RUN after SHELL.
	missed := map[string]bool{"run.Dockerfile:21": true}
	// Beside an unread command, no check found is not proof of none.
	unsure := map[string]bool{"run.Dockerfile:19": true}
	for name, want := range native {
		src, err := os.ReadFile(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		facts, unknowns := dockerFetched(string(src))
		var expected []string
		for i, a := range want.Adds {
			key, line := "add."+strconv.Itoa(i)+".", "@"+strconv.Itoa(a.Line)
			expected = append(expected, key+"kind="+a.Kind+line, key+"integrity="+a.Integrity+line)
		}
		n := 0
		for _, d := range want.Downloads {
			at := strconv.Itoa(d.Line)
			if id := name + ":" + at; missed[id] {
				delete(missed, id)
				if !slices.Contains(unknowns, "shell-instruction@"+at) {
					t.Errorf("%s is missed without an unknown", id)
				}
				continue
			}
			if unsure[name+":"+at] {
				d.Verification = "unknown"
			}
			key := "download." + strconv.Itoa(n) + "."
			n++
			expected = append(expected, key+"piped_to_shell="+d.Piped+"@"+at, key+"verification="+d.Verification+"@"+at)
		}
		if !slices.Equal(facts, expected) {
			t.Errorf("%s: %q, native %q", name, facts, expected)
		}
	}
	for id := range missed {
		t.Errorf("%s is not native", id)
	}
}
