package extractor

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Each variable a service or the file interpolates is named once, with what happens where it is not set.
func TestComposeVariablesNameWhatUnsetDoes(t *testing.T) {
	src := strings.Join([]string{
		"name: ${PROJECT}",
		"x-env: &shared {T: \"${TOKEN}\"}",
		"services:",
		"  web:",
		"    image: repo/${REPO}:${TAG:-latest}",
		"    ports: [\"${PORT-80}:80\"]",
		"    environment:",
		"      - B=${KEY:?secretmessage}",
		"      - A=$KEY",
		"      - F=${NEED:?$MSG}",
		"      - G=secretpass$word",
		"      - C=${FLAG:+secretalternate}",
		"      - D=${OUTER:-${INNER}}",
		"      - E=$$NOT ${BROKEN",
		"    command: |",
		"      echo ${SCRIPT:-secretdefault}",
		"  db:",
		"    image: db:${TAG}",
		"    labels: {\"$KEYNAME\": x}",
		"    environment: *shared",
		"    command: !override \"${OVER}\"",
		"",
	}, "\n")
	res, err := (&ComposeDocExtractor{DocExtractor: loadDockerComposeExtractor(t)}).ExtractDoorDoc("svc", "compose.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Facts {
		if strings.HasPrefix(f.Key, "compose.variable.") {
			got = append(got, fmt.Sprintf("%s %s %s %d", f.Entity, f.Key, f.Value, f.Line))
		}
		if strings.Contains(f.Value, "secret") {
			t.Errorf("a fact carries written text: %+v", f)
		}
	}
	want := []string{
		"compose.yaml compose.variable.PROJECT.unset empty 1",
		"compose.yaml compose.variable.TOKEN.unset empty 2",
		"db compose.variable.OVER.unset empty 21",
		"db compose.variable.TAG.unset empty 18",
		"db compose.variable.TOKEN.unset empty 2",
		"web compose.variable.FLAG.unset alternate 12",
		"web compose.variable.INNER.unset empty 13",
		"web compose.variable.KEY.unset required 8",
		"web compose.variable.MSG.unset empty 10",
		"web compose.variable.NEED.unset required 10",
		"web compose.variable.OUTER.unset defaulted 13",
		"web compose.variable.PORT.unset defaulted 6",
		"web compose.variable.REPO.unset empty 5",
		"web compose.variable.SCRIPT.unset defaulted 15",
		"web compose.variable.TAG.unset defaulted 5",
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("variables = %q, want %q", got, want)
	}
	if !slices.ContainsFunc(res.Unresolved, func(u DocUnresolved) bool {
		return u.Edge == "compose.variable" && u.Reason == "invalid-interpolation" && u.Line == 14
	}) {
		t.Errorf("the unfinished ${ is not an unknown: %+v", res.Unresolved)
	}
	if !slices.ContainsFunc(res.Unresolved, func(u DocUnresolved) bool {
		return u.Edge == "compose.variable" && u.Reason == "unbraced-lowercase-name" && u.Line == 11
	}) {
		t.Errorf("the lower-case unbraced name is not an unknown: %+v", res.Unresolved)
	}
}
