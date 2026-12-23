// Command langdist is a provisional tool that builds the fathom-lang Python wheels from release binaries.
//
// It reads one static binary per platform, named fathom-lang_<goos>_<goarch>, and writes one wheel per platform.
// With -npm-name it also writes the npm tarballs. It needs no Python, pip or network. Publication is not its job.
// `langdist types` writes the TypeScript and Python types of the published schemas, which both wrappers ship.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "types" {
		typesMain(os.Args[2:])
		return
	}
	var opts Options
	flag.StringVar(&opts.BinDir, "bin", "", "directory of fathom-lang_<goos>_<goarch> binaries")
	flag.StringVar(&opts.Version, "version", "", "release version, converted to PEP 440")
	flag.StringVar(&opts.OutDir, "out", "", "directory to write the wheels into")
	flag.StringVar(&opts.License, "license", "LICENSE.md", "licence text to ship in each wheel")
	flag.StringVar(&opts.Notice, "notice", "workspace/grammar-notice/THIRD-PARTY-NOTICES.txt", "third-party notices to ship in each wheel")
	var npmName string
	flag.StringVar(&npmName, "npm-name", "", "npm main package name with its scope. No default. The npm tarballs are built only when set")
	flag.Parse()
	names, err := BuildWheels(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "langdist:", err)
		os.Exit(1)
	}
	if npmName != "" {
		tarballs, err := BuildNPMPackages(opts, npmName)
		if err != nil {
			fmt.Fprintln(os.Stderr, "langdist:", err)
			os.Exit(1)
		}
		names = append(names, tarballs...)
	}
	for _, n := range names {
		fmt.Println(n)
	}
}

func typesMain(args []string) {
	flags := flag.NewFlagSet("types", flag.ExitOnError)
	schemas := flags.String("schemas", "docs/schema/fathom-lang", "directory of the published fathom-lang schemas")
	out := flags.String("out", "cmd/langdist/types", "directory to write the types into")
	// ExitOnError: Parse does not return an error.
	_ = flags.Parse(args)
	names, err := writeTypes(*schemas, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "langdist:", err)
		os.Exit(1)
	}
	for _, n := range names {
		fmt.Println(n)
	}
}
