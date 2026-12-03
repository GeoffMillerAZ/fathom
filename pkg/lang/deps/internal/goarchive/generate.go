//go:build ignore

package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"cuelang.org/go/cue/format"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
)

func main() {
	const schema = "../../../../../schema/dependency-edges/schema.cue"
	const start = "// BEGIN generated Go archive patterns\n"
	const end = "// END generated Go archive patterns\n"

	data, err := os.ReadFile(schema)
	if err != nil {
		log.Fatal(err)
	}
	before, block, foundStart := strings.Cut(string(data), start)
	_, after, foundEnd := strings.Cut(block, end)
	if !foundStart || !foundEnd {
		log.Fatal("Go archive pattern markers are missing from the schema")
	}
	generated := fmt.Sprintf(
		"#GoArchivePath: string & =~%q & !~%q\n"+
			"_goArchiveVersion: %q\n"+
			"_goArchiveSlashVersion: %q\n"+
			"_goArchiveSlashMajor: %q\n"+
			"_goArchiveGopkgMajor: %q\n",
		goarchive.PathPattern, goarchive.ExcludedPathPattern,
		goarchive.CanonicalVersionPattern, goarchive.SlashVersionPattern,
		goarchive.SlashMajorPattern, goarchive.GopkgMajorPattern,
	)
	formatted, err := format.Source([]byte(before + start + generated + end + after))
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(schema, formatted, 0o644); err != nil {
		log.Fatal(err)
	}
}
