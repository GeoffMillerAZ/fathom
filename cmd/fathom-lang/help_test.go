package main

import (
	"slices"
	"strings"
	"testing"
)

func TestHelpNamesEveryVerb(t *testing.T) {
	names := append(dispatchVerbs(readMain(t)), "version")
	for _, v := range registeredVerbs() {
		names = append(names, v.Name)
	}
	short, _, code := runCmd(t, "help")
	if code != 0 || len(short) > 6000 {
		t.Fatalf("help: exit %d, %d bytes", code, len(short))
	}
	for _, args := range [][]string{{"-h"}, {"-help"}, {"--help"}} {
		if got, _, code := runCmd(t, args...); code != 0 || got != short {
			t.Errorf("%v: exit %d, differs from help", args, code)
		}
	}
	if _, errw, code := runCmd(t); code != 2 || errw != short {
		t.Errorf("no argument: exit %d, %q", code, errw)
	}
	lines := strings.Split(short, "\n")
	for _, name := range names {
		var found []string
		for _, l := range lines {
			if f := strings.Fields(l); strings.HasPrefix(l, "  ") && len(f) > 0 && f[0] == name {
				found = append(found, l)
			}
		}
		if len(found) != 1 || len(found[0]) > 100 || len(strings.Fields(found[0])) < 3 {
			t.Errorf("%s: want one described line of at most 100 bytes, got %q", name, found)
		}
		got, errw, code := runCmd(t, "help", name)
		if code != 0 || !strings.Contains(got, "fathom-lang "+name) || len(got) >= len(usageText())/2 {
			t.Errorf("help %s: exit %d, %d bytes %s", name, code, len(got), errw)
		}
	}
	for name := range verbSummaries {
		if !slices.Contains(names, name) {
			t.Errorf("summary for %q, which is no verb", name)
		}
	}
	if got, _, code := runCmd(t, "help", "-all"); code != 0 || got != usageText()+"\n" {
		t.Errorf("help -all: exit %d, differs from the usage text", code)
	}
	for _, args := range [][]string{{strings.Repeat("x", 5000)}, {"help", "nosuch"}} {
		out, errw, code := runCmd(t, args...)
		if code != 2 || out != "" || len(errw) > 600 || !strings.Contains(errw, "unknown command") {
			t.Errorf("unknown: exit %d, %d bytes %q", code, len(errw), errw)
		}
	}
	for _, arg := range []string{"version", "--version"} {
		if out, errw, code := runCmd(t, arg); code != 0 || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: exit %d, %q %s", arg, code, out, errw)
		}
	}
}

func TestHelpVerbHoldsSynopsisAndParagraph(t *testing.T) {
	got := verbHelp("occurrences")
	for _, want := range []string{"  fathom-lang occurrences [-root DIR] [-brief] -of PATH#NAME\n", "\nfathom-lang occurrences (provisional)", "With -of PATH#NAME"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "fathom-lang roles") {
		t.Errorf("runs into the next verb:\n%s", got)
	}
	if got := verbHelp("review"); !strings.Contains(got, "With -base DIR -diff FILE") {
		t.Errorf("review lacks its -base paragraph:\n%s", got)
	}
	if got := verbHelp("sbom"); strings.Contains(got, "With -base DIR") {
		t.Errorf("sbom holds a review paragraph:\n%s", got)
	}
}

func TestHelpFolderGivenAsFile(t *testing.T) {
	const want = "read testdata: is a directory; name files, or use find, links or closure with -root"
	for _, args := range [][]string{{"outline", "testdata"}, {"at", "testdata:1"}, {"check", "testdata"}, {"extract", "testdata"}} {
		if out, _, _ := runCmd(t, args...); !strings.Contains(out, want) {
			t.Errorf("%v: %s", args, out)
		}
	}
}
