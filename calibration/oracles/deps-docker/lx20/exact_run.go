package main

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
)

// The DEP-M3 pins contain two reviewed wget forms. BuildKit supplies
// instruction boundaries, not shell semantics. Check the physical lines
// inside a single RUN, without evaluating any script or reading a URL.
// Outside these forms a new product row still fails the comparison.
var archiveFetch = regexp.MustCompile(`^wget -O python\.tar\.xz(\.asc)? "https://[^"[:space:]]+";$`)

func (p *exactProjection) run(stage string, cmd *instructions.RunCommand, src []string, customShell bool, next int) int {
	span := cmd.Location()
	start, end := span[0].Start.Line, span[len(span)-1].End.Line
	if customShell {
		p.add("unknown", stage, "docker.run", "shell-instruction", start)
		return next
	}
	if !cmd.PrependShell || len(cmd.Files) > 0 || start < 1 || end > len(src) {
		return next
	}
	var downloads []int
	check := false
	for line := start + 1; line <= end; line++ {
		written := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(src[line-1]), "\\"))
		switch {
		case archiveFetch.MatchString(written):
			downloads = append(downloads, line)
		case written == `echo "$PYTHON_SHA256 *python.tar.xz" | sha256sum -c -;`:
			check = true
		}
	}
	if check {
		for _, line := range downloads {
			key := "docker.download." + strconv.Itoa(next) + "."
			p.add("fact", stage, key+"piped_to_shell", "no", line)
			p.add("fact", stage, key+"verification", "present", line)
			next++
		}
	}
	return next
}
