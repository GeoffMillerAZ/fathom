package javaruntime

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestInventoryIsExactSortedAndClosed(t *testing.T) {
	got := Packages()
	if len(got) == 0 || !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
		t.Fatal("inventory must hold unique sorted packages")
	}
	for _, name := range []string{"java.lang", "java.util", "java.util.concurrent", "javax.annotation.processing"} {
		if !Contains(name) {
			t.Errorf("Contains(%q) = false", name)
		}
	}
	// No prefix rule: javax holds third-party packages, and jdk.* modules
	// differ between builds.
	for _, name := range []string{"", "java", "javax", "javax.servlet", "javax.inject", "javax.annotation",
		"javax.smartcardio", "jdk.incubator.vector", "sun.misc", "com.sun.net.httpserver", "java.util.Map"} {
		if Contains(name) {
			t.Errorf("Contains(%q) = true", name)
		}
	}
}

// Every pinned package is exported by the pinned JDK's default root modules.
func TestInventoryMatchesPinnedNativeJDK(t *testing.T) {
	if os.Getenv("FATHOM_JAVA_RUNTIME_CONTROL") != "1" {
		t.Skip("opt-in native JDK inventory control")
	}
	describe := func(module string) []string {
		out, err := exec.CommandContext(t.Context(), "java", "--describe-module", module).Output()
		if err != nil {
			t.Fatalf("describe %s: %v", module, err)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
	if head := describe("java.se")[0]; head != "java.se@"+Version {
		t.Fatalf("native JDK %s, want %s", head, Version)
	}
	seen, queue, native := map[string]bool{"java.se": true}, []string{"java.se"}, []string{}
	for len(queue) > 0 {
		module := queue[0]
		queue = queue[1:]
		for _, line := range describe(module)[1:] {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == "exports" {
				native = append(native, fields[1])
			}
			if len(fields) == 3 && fields[0] == "requires" && (fields[2] == "transitive" || fields[2] == "mandated") && !seen[fields[1]] {
				seen[fields[1]] = true
				queue = append(queue, fields[1])
			}
		}
	}
	slices.Sort(native)
	if !slices.Equal(slices.Compact(native), Packages()) {
		t.Fatal("pinned inventory differs from the native JDK")
	}
}
