package extractor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func composeEnvLines(t *testing.T, source string) []string {
	t.Helper()
	var result DocResult
	addComposeFacts(&result, "compose.yaml", []byte(source))
	var lines []string
	for _, f := range result.Facts {
		if strings.HasPrefix(f.Key, "compose.env") {
			lines = append(lines, fmt.Sprintf("%d %s %s=%s", f.Line, f.Entity, f.Key, f.Value))
		}
	}
	for _, u := range result.Unresolved {
		if strings.HasPrefix(u.Edge, "compose.env") {
			lines = append(lines, fmt.Sprintf("%d %s ?%s=%s", u.Line, u.From, u.Edge, u.Reason))
		}
	}
	return lines
}

func TestReadComposeEnvironment(t *testing.T) {
	got := composeEnvLines(t, `x-env: &env
  SHARED: a
services:
  list:
    environment:
      - PLAIN=x
      - BARE
      - EMPTY=
      - SOFT=${A:-hidden}
      - HARD=${A-hidden}
      - NEED=${A:?hidden}
      - USE=$A
      - ESC=$$A
      - NEST=${A:-${B:-hidden}}
      - PART=${A:-hidden}/${B}
      - ALT=${A:+hidden}
      - BAD=${
      - ${A}=x
      - DB_PASSWORD=hidden
    env_file: one.env
  map:
    environment:
      NIL:
      EMPTY: ""
      NUM: 5
      YES: true
      SEQ: [a]
    env_file:
      - a$$b.env
      - path: ${DIR:-.}/b.env
        required: false
      - {required: true}
  merged:
    environment:
      <<: *env
      LOCAL: b
  aliased:
    environment: *env
  extended:
    extends: {service: list}
    environment: [KEEP=1]
  inherits:
    <<: {environment: {A: b}}
`)
	want := []string{
		"6 list compose.env.0.PLAIN.value_class=literal",
		"7 list compose.env.1.BARE.value_class=inherited",
		"8 list compose.env.2.EMPTY.value_class=literal",
		"9 list compose.env.3.SOFT.value_class=defaulted",
		"10 list compose.env.4.HARD.value_class=defaulted",
		"11 list compose.env.5.NEED.value_class=expression",
		"12 list compose.env.6.USE.value_class=expression",
		"13 list compose.env.7.ESC.value_class=literal",
		"14 list compose.env.8.NEST.value_class=defaulted",
		"15 list compose.env.9.PART.value_class=expression",
		"16 list compose.env.10.ALT.value_class=expression",
		"17 list compose.env.11.BAD.value_class=unknown",
		"19 list compose.env.13.DB_PASSWORD.value_class=literal",
		"19 list compose.env.13.DB_PASSWORD.cleartext=true",
		"20 list compose.envfile.0.value_class=literal",
		"20 list compose.envfile.0.path=one.env",
		"23 map compose.env.0.NIL.value_class=inherited",
		"24 map compose.env.1.EMPTY.value_class=literal",
		"25 map compose.env.2.NUM.value_class=literal",
		"26 map compose.env.3.YES.value_class=literal",
		"27 map compose.env.4.SEQ.value_class=unknown",
		"29 map compose.envfile.0.value_class=literal",
		"29 map compose.envfile.0.path=a$b.env",
		"30 map compose.envfile.1.value_class=defaulted",
		"32 map compose.envfile.2.value_class=unknown",
		"2 merged compose.env.0.SHARED.value_class=literal",
		"36 merged compose.env.1.LOCAL.value_class=literal",
		"2 aliased compose.env.0.SHARED.value_class=literal",
		"41 extended compose.env.0.KEEP.value_class=literal",
		"43 inherits compose.env.0.A.value_class=literal",
		"17 list ?compose.env.11.BAD=invalid-interpolation",
		"18 list ?compose.env.12=name-withheld",
		"27 map ?compose.env.4.SEQ=unsupported-source-shape",
		"30 map ?compose.envfile.1.path=interpolation",
		"32 map ?compose.envfile.2.path=unsupported-source-shape",
		"40 extended ?compose.env=merged-configuration",
		"40 extended ?compose.envfile=merged-configuration",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// composeEnvFloorDefinite of composeEnvFloorNative is the definite share these
// fixtures measured. It is a regression floor, not the row's bar.
const composeEnvFloorDefinite, composeEnvFloorNative = 65, 65

// The expected rows are what compose-go reads, written by the lp2-48b oracle's -record.
// An entry may be unknown, or absent under an unknown of its service. It may not
// disagree, be extra or go missing.
func TestComposeEnvironmentAgreesWithComposeGo(t *testing.T) {
	files, err := filepath.Glob("testdata/composeenv/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	got := map[string]string{}
	unknown := map[string]bool{}
	for _, file := range files {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var res DocResult
		addComposeFacts(&res, filepath.Base(file), src)
		prefix := filepath.Base(file) + " "
		for _, u := range res.Unresolved {
			if u.Edge == "compose.env" || u.Edge == "compose.envfile" {
				unknown[prefix+strings.TrimPrefix(u.Edge, "compose.")+" "+u.From] = true
			}
		}
		paths := map[string]string{}
		for _, f := range res.Facts {
			parts := strings.Split(f.Key, ".")
			switch {
			case strings.HasPrefix(f.Key, "compose.env.") && parts[len(parts)-1] == "value_class":
				name := strings.Join(parts[3:len(parts)-1], ".")
				got[prefix+"env "+f.Entity+" "+name] = f.Value // the last entry of a name wins
			case strings.HasPrefix(f.Key, "compose.envfile.") && parts[3] == "value_class":
				got[prefix+"envfile "+f.Entity+" "+parts[2]] = f.Value
			case strings.HasPrefix(f.Key, "compose.envfile."):
				paths[prefix+"envfile "+f.Entity+" "+parts[2]] = " " + strings.SplitN(f.Key, ".", 4)[3] + "=" + f.Value
			}
		}
		for key, path := range paths {
			got[key] += path
		}
	}
	raw, err := os.ReadFile("testdata/composeenv/composego.txt")
	if err != nil {
		t.Fatal(err)
	}
	native, definite := strings.Split(strings.TrimSpace(string(raw)), "\n"), 0
	for _, row := range native {
		fields := strings.SplitN(row, " ", 5) // file, kind, service, name, class and path
		key := strings.Join(fields[:4], " ")
		value, ok := got[key]
		delete(got, key)
		switch {
		case !ok:
			if !unknown[strings.Join(fields[:3], " ")] {
				t.Errorf("absent without an unknown: %s", key)
			}
		case value == "unknown":
		case value != fields[4]:
			t.Errorf("disagrees with compose-go: %s", key)
		default:
			definite++
		}
	}
	for key := range got {
		t.Errorf("extra entry: %s", key)
	}
	if definite*composeEnvFloorNative < composeEnvFloorDefinite*len(native) {
		t.Errorf("definite share %d/%d is under the regression floor %d/%d",
			definite, len(native), composeEnvFloorDefinite, composeEnvFloorNative)
	}
}

// Past the bound, each service that loses entries says so for the set it lost.
func TestReadComposeEnvironmentPastTheBound(t *testing.T) {
	source := "services:\n  first:\n    environment:\n" +
		strings.Repeat("      - A=x\n", maxComposeEnvEntries+2) +
		"  list:\n    environment: [B=x, C=x]\n    env_file: [one.env, two.env]\n" +
		"  map:\n    environment: {D: x}\n" +
		"  none:\n    image: app\n"
	read, lost := 0, []string{}
	for _, line := range composeEnvLines(t, source) {
		if _, unknown, ok := strings.Cut(line, " ?"); ok {
			fields := strings.Fields(line)
			lost = append(lost, fields[1]+" "+unknown)
		} else if strings.Contains(line, ".value_class=") {
			read++
		}
	}
	want := []string{
		"first compose.env=read-limit",
		"list compose.env=read-limit",
		"list compose.envfile=read-limit",
		"map compose.env=read-limit",
	}
	if read != maxComposeEnvEntries || !slices.Equal(lost, want) {
		t.Errorf("read %d, lost %q, want %d, %q", read, lost, maxComposeEnvEntries, want)
	}
}

// A merge is resolved as YAML says, and one the reader cannot resolve is unknown.
func TestReadComposeEnvironmentMerges(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"a source that is not a mapping", `x-a: &a text
services:
  s:
    environment:
      <<: *a
      KEEP: x
`, []string{"6 s compose.env.0.KEEP.value_class=literal", "5 s ?compose.env=merged-configuration"}},
		{"a cycle", `services:
  s:
    environment: &a
      <<: *a
      KEEP: x
`, []string{"5 s compose.env.0.KEEP.value_class=literal", "4 s ?compose.env=merged-configuration"}},
		{"a service merge that cannot be resolved", `services:
  s:
    <<: [text]
    environment: [KEEP=x]
`, []string{"4 s compose.env.0.KEEP.value_class=literal", "3 s ?compose.env=merged-configuration", "3 s ?compose.envfile=merged-configuration"}},
		{"services brought in by a merge", `x-s: &s
  app:
    environment: [A=x]
services:
  <<: *s
`, []string{"3 app compose.env.0.A.value_class=literal"}},
		{"extends brought in by a merge", `x-s: &s
  extends: {service: other}
services:
  app:
    <<: *s
`, []string{"2 app ?compose.env=merged-configuration", "2 app ?compose.envfile=merged-configuration"}},
		{"an aliased env_file entry", `x-f: &f {path: one.env}
x-n: &n two.env
services:
  s:
    env_file:
      - *f
      - *n
      - {<<: *f, required: false}
`, []string{
			"6 s compose.envfile.0.value_class=literal", "6 s compose.envfile.0.path=one.env",
			"7 s compose.envfile.1.value_class=literal", "7 s compose.envfile.1.path=two.env",
			"8 s compose.envfile.2.value_class=literal", "8 s compose.envfile.2.path=one.env",
		}},
		{"a merge past the depth bound", "x-0: &a0 {K: v}\n" + composeMergeChain(maxComposeMergeDepth) +
			"services:\n  s:\n    environment: {<<: *a64}\n",
			[]string{"68 s ?compose.env=read-limit"}},
	} {
		if got := composeEnvLines(t, tc.source); !slices.Equal(got, tc.want) {
			t.Errorf("%s:\ngot:\n%s\nwant:\n%s", tc.name, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

func composeMergeChain(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "x-%d: &a%d {<<: *a%d}\n", i, i, i-1)
	}
	return b.String()
}

func TestComposeEnvironmentUnknownSources(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"include", "include: other.yaml\nservices:\n  app:\n    environment: [KEEP=hidden]\n", []string{"4 app compose.env.0.KEEP.value_class=literal", "1  ?compose.env=merged-configuration", "1  ?compose.envfile=merged-configuration"}},
		{"unresolved service merge may hide extends", "services:\n  app:\n    <<: [invalid]\n    environment: [KEEP=hidden]\n    env_file: local.env\n", []string{"4 app compose.env.0.KEEP.value_class=literal", "5 app compose.envfile.0.value_class=literal", "5 app compose.envfile.0.path=local.env", "3 app ?compose.env=merged-configuration", "3 app ?compose.envfile=merged-configuration"}},
		{"unresolved services merge", "services:\n  <<: [invalid]\n  app:\n    environment: [KEEP=hidden]\n", []string{"4 app compose.env.0.KEEP.value_class=literal", "2  ?compose.env=merged-configuration", "2  ?compose.envfile=merged-configuration"}},
		{"extends with env file", "services:\n  app:\n    extends: {service: base}\n    env_file: local.env\n", []string{"4 app compose.envfile.0.value_class=literal", "4 app compose.envfile.0.path=local.env", "3 app ?compose.env=merged-configuration", "3 app ?compose.envfile=merged-configuration"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := composeEnvLines(t, tc.source)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Native Compose expands these files across extends and include. Every expanded
// slot is either read locally or covered by the appropriate set-level unknown.
func TestComposeEnvironmentNativeExpansionCoverage(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"extends", []string{"app compose.env.0.LOCAL.value_class=literal", "app compose.envfile.0.path=local.env", "app ?compose.env=merged-configuration", "app ?compose.envfile=merged-configuration"}},
		{"include", []string{"app compose.env.0.LOCAL.value_class=literal", " ?compose.env=merged-configuration", " ?compose.envfile=merged-configuration"}},
		{"merge", []string{"app compose.env.0.SHARED.value_class=literal", "app compose.envfile.0.path=one.env", "other compose.env.0.SHARED.value_class=literal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata/composeenv/native", tc.name+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(composeEnvLines(t, string(src)), "\n")
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %s", want, got)
				}
			}
			if strings.Contains(got, "synthetic") {
				t.Errorf("environment value leaked: %s", got)
			}
		})
	}
}
