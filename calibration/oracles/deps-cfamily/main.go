// Command deps-cfamily is the LX-16 depth-one include oracle for C. It runs
// the compiler's own preprocessor, one process per file, from the subject
// root, and writes for every measured file the includes written in that file
// itself with the file the compiler opened. It is a bench tool in its own
// module: fathom never imports it and the library never runs it.
//
// A missing header would stop clang -E, so the oracle continues the way
// -MG does: each "file not found" name gets an empty stub in a directory
// outside the subject, passed with -idirafter (searched last), and the file
// is preprocessed again. A stub never shadows a file the compiler would find
// first, so in-subject targets are the compiler's own. Include roots: none
// (no -I): a quoted include is searched beside its includer, then the stubs.
//
//	go run . -subject <checkout> -files <list> -stubs <dir> [-clang clang] [-std c17] > oracle.json
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Include is one include written in the measured file. Resume is the line
// the preprocessor resumes at in the includer after the header (the include
// directive ends on Resume-1). Target is the subject-relative path the
// compiler opened, empty when the header lies outside the subject (a system
// header or a stub).
type Include struct {
	Resume int    `json:"resume"`
	Target string `json:"target"`
}

// File is one measured file's depth-one reading.
type File struct {
	Path     string    `json:"path"`
	Stopped  bool      `json:"stopped,omitempty"`
	Stubbed  int       `json:"stubbed"`
	Includes []Include `json:"includes"`
}

var (
	markerRE   = regexp.MustCompile(`^# (\d+) "((?:[^"\\]|\\.)*)"((?: \d)*)$`)
	notFoundRE = regexp.MustCompile(`fatal error: '([^']+)' file not found`)
)

func main() {
	subject := flag.String("subject", "", "subject checkout root")
	files := flag.String("files", "", "measured file list, one subject-relative path per line")
	stubs := flag.String("stubs", "", "stub directory outside the subject")
	clang := flag.String("clang", "clang", "clang executable")
	std := flag.String("std", "c17", "language standard")
	flag.Parse()
	if *subject == "" || *files == "" || *stubs == "" {
		flag.Usage()
		os.Exit(2)
	}
	abs, err := filepath.Abs(*stubs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	*stubs = abs
	list, err := readList(*files)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := make([]File, len(list))
	var wg sync.WaitGroup
	var stubMu sync.Mutex
	work := make(chan int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				out[i] = readFile(*clang, *std, *subject, *stubs, list[i], &stubMu)
			}
		}()
	}
	for i := range list {
		work <- i
	}
	close(work)
	wg.Wait()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		os.Exit(1)
	}
	stopped, n, in := 0, 0, 0
	for _, f := range out {
		if f.Stopped {
			stopped++
		}
		for _, inc := range f.Includes {
			n++
			if inc.Target != "" {
				in++
			}
		}
	}
	fmt.Fprintf(os.Stderr, "files %d files_stopped %d includes %d includes_in_subject %d\n", len(out), stopped, n, in)
}

func readList(name string) ([]string, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out, nil
}

func readFile(clang, std, subject, stubs, rel string, mu *sync.Mutex) File {
	f := File{Path: rel, Includes: []Include{}}
	for range 500 {
		cmd := exec.Command(clang, "-E", "-w", "-ferror-limit=0", "-x", "c", "-std="+std, "-idirafter", stubs, rel)
		cmd.Dir = subject
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		runErr := cmd.Run()
		if m := notFoundRE.FindStringSubmatch(stderr.String()); m != nil {
			name := m[1]
			if !stubbable(name) {
				f.Stopped = true
				f.Includes = parse(stdout.Bytes(), rel)
				return f
			}
			mu.Lock()
			err := writeStub(stubs, name)
			mu.Unlock()
			if err != nil {
				f.Stopped = true
				return f
			}
			f.Stubbed++
			continue
		}
		f.Includes = parse(stdout.Bytes(), rel)
		var exit *exec.ExitError
		if runErr != nil && !errors.As(runErr, &exit) {
			f.Stopped = true
		}
		return f
	}
	f.Stopped = true
	return f
}

func stubbable(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "" {
			return false
		}
	}
	return true
}

func writeStub(dir, name string) error {
	p := filepath.Join(dir, filepath.FromSlash(name))
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, nil, 0o644)
}

// parse reads clang's line markers. An include written in the measured file
// is a flag-1 entry while the measured file is current; its resume line comes
// from the flag-2 marker that returns to the measured file.
func parse(out []byte, rel string) []Include {
	var incs []Include
	var stack []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	pending := -1
	for sc.Scan() {
		m := markerRE.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		line, _ := strconv.Atoi(m[1])
		name, err := strconv.Unquote(`"` + m[2] + `"`)
		if err != nil {
			name = m[2]
		}
		flags := m[3]
		switch {
		case strings.Contains(flags, "1"):
			if len(stack) > 0 && stack[len(stack)-1] == rel && !strings.HasPrefix(name, "<") {
				incs = append(incs, Include{Target: subjectPath(name)})
				pending = len(incs) - 1
			}
			stack = append(stack, name)
		case strings.Contains(flags, "2"):
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if name == rel && pending >= 0 {
				incs[pending].Resume = line
				pending = -1
			}
		default:
			if len(stack) == 0 {
				stack = append(stack, name)
			}
		}
	}
	return incs
}

func subjectPath(name string) string {
	if strings.HasPrefix(name, "<") || filepath.IsAbs(name) {
		return ""
	}
	p := path.Clean(filepath.ToSlash(name))
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}
