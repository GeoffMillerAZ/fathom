// Command langdist is a provisional tool that builds the fathom-lang Python wheels from release binaries.
//
// It reads one static binary per platform, named fathom-lang_<goos>_<goarch>, and writes one wheel per platform.
// With -npm-name it also writes the npm tarballs. It needs no Python, pip or network. Publication is not its job.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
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
