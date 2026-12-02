//go:build ignore

// Regenerate packages.txt from a pinned JDK on PATH:
//
//	go run generate.go
//
// The inventory is every package exported without qualification by java.se
// and the modules it requires transitively: the modules an unnamed module
// reads by default (JEP 261), with no build-specific jdk.* module.
package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const pinnedVersion = "21.0.13.1"

func describe(module string) []string {
	out, err := exec.CommandContext(context.Background(), "java", "--describe-module", module).Output()
	if err != nil {
		log.Fatalf("describe %s: %v", module, err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func main() {
	head := describe("java.se")
	if !strings.HasSuffix(head[0], "@"+pinnedVersion) {
		log.Fatalf("JDK %s, want %s", head[0], pinnedVersion)
	}
	seen := map[string]bool{"java.se": true}
	queue := []string{"java.se"}
	var packages []string
	for len(queue) > 0 {
		module := queue[0]
		queue = queue[1:]
		for _, line := range describe(module)[1:] {
			fields := strings.Fields(line)
			switch {
			case len(fields) == 2 && fields[0] == "exports":
				packages = append(packages, fields[1])
			case len(fields) == 3 && fields[0] == "requires" && (fields[2] == "transitive" || fields[2] == "mandated"):
				if !seen[fields[1]] {
					seen[fields[1]] = true
					queue = append(queue, fields[1])
				}
			}
		}
	}
	slices.Sort(packages)
	packages = slices.Compact(packages)
	if err := os.WriteFile("packages.txt", []byte(strings.Join(packages, "\n")+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}
}
