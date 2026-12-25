package deps

import (
	"bytes"
	"context"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// pythonStandardNames are the public names of sys.stdlib_module_names of a current CPython, with the modules that
// releases from 3.9 on have removed.
const pythonStandardNames = "abc aifc antigravity argparse array ast asynchat asyncio asyncore atexit audioop base64 bdb binascii bisect " +
	"builtins bz2 cProfile calendar cgi cgitb chunk cmath cmd code codecs codeop collections colorsys compileall " +
	"concurrent configparser contextlib contextvars copy copyreg crypt csv ctypes curses dataclasses datetime dbm " +
	"decimal difflib dis distutils doctest email encodings ensurepip enum errno faulthandler fcntl filecmp " +
	"fileinput fnmatch fractions ftplib functools gc genericpath getopt getpass gettext glob graphlib grp gzip " +
	"hashlib heapq hmac html http idlelib imaplib imghdr imp importlib inspect io ipaddress itertools json " +
	"keyword lib2to3 linecache locale logging lzma mailbox mailcap marshal math mimetypes mmap modulefinder " +
	"msilib msvcrt multiprocessing netrc nis nntplib nt ntpath nturl2path numbers opcode operator optparse os " +
	"ossaudiodev pathlib pdb pickle pickletools pipes pkgutil platform plistlib poplib posix posixpath pprint " +
	"profile pstats pty pwd py_compile pyclbr pydoc pydoc_data pyexpat queue quopri random re readline reprlib " +
	"resource rlcompleter runpy sched secrets select selectors shelve shlex shutil signal site smtpd smtplib " +
	"sndhdr socket socketserver spwd sqlite3 sre_compile sre_constants sre_parse ssl stat statistics string " +
	"stringprep struct subprocess sunau symtable sys sysconfig syslog tabnanny tarfile telnetlib tempfile termios " +
	"textwrap this threading time timeit tkinter token tokenize tomllib trace traceback tracemalloc tty turtle " +
	"turtledemo types typing unicodedata unittest urllib uu uuid venv warnings wave weakref webbrowser winreg " +
	"winsound wsgiref xdrlib xml xmlrpc zipapp zipfile zipimport zlib zoneinfo "

var pythonStandard = sync.OnceValue(func() []string {
	names := strings.Fields(pythonStandardNames)
	slices.Sort(names)
	return names
})

func pythonStandardModule(head string) bool {
	_, ok := slices.BinarySearch(pythonStandard(), head)
	return ok || pythonRuntimeModule(head)
}

// pythonMainQuery captures the test of each module level if, and each comparison of __name__ with "__main__".
const pythonMainQuery = `
(module (if_statement condition: (_) @test))
((comparison_operator (identifier) @name operators: "==" (string (string_content) @main)) @compare
  (#eq? @name "__name__") (#eq? @main "__main__"))
((comparison_operator (string (string_content) @main) operators: "==" (identifier) @name) @compare
  (#eq? @name "__name__") (#eq? @main "__main__"))
`

// pythonScript reports whether the file is written to be started: a __main__.py, a shebang line or a module
// level test of __name__. Words in a comment or a string are not a test.
func pythonScript(ctx context.Context, name string, src []byte) (bool, error) {
	if path.Base(name) == "__main__.py" || bytes.HasPrefix(src, []byte("#!")) {
		return true, nil
	}
	return pythonMainTest(ctx, src)
}

func pythonMainTest(ctx context.Context, src []byte) (bool, error) {
	// No parse is needed for a file that cannot hold the test.
	if !bytes.Contains(src, []byte("__main__")) {
		return false, nil
	}
	matches, err := pythonQueryMatches(ctx, src, "dependency-python-main", pythonMainQuery, false)
	if err != nil {
		return false, err
	}
	var tests, compares []tsengine.Node
	for _, match := range matches {
		for _, capture := range match.Captures {
			switch capture.Name {
			case "test":
				tests = append(tests, capture.Node)
			case "compare":
				compares = append(compares, capture.Node)
			}
		}
	}
	return slices.ContainsFunc(compares, func(c tsengine.Node) bool {
		return slices.ContainsFunc(tests, func(t tsengine.Node) bool {
			return t.StartByte <= c.StartByte && c.EndByte <= t.EndByte
		})
	}), nil
}
