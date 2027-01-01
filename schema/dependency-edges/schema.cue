package dependencyedges

import "strings"

#Path:      string & =~"^[A-Za-z0-9._@+~ -]+(/[A-Za-z0-9._@+~ -]+)*$" & !~"(^|/)\\.\\.?(/|$)" & =~"^.{1,512}$"
#Directory: "." | #Path
#Dialect:   "" | string & =~"^[a-z][a-z0-9-]{0,63}$"
#Ecosystem: string & =~"^[a-z][a-z0-9-]{0,63}$"
#External:  string & =~"^[a-z][a-z0-9-]{0,63}:@?[A-Za-z0-9._+~-]+(:[0-9]+/|/)?[A-Za-z0-9._+~/\\-]*$" & !~"^repo:|//|/$|[:/]\\.\\.?(/|$)" & =~"^.{1,512}$"

// BEGIN generated Go archive patterns
#GoArchivePath:         string & =~"^[a-z0-9]+(-[a-z0-9]+)*(\\.[a-z0-9]+(-[a-z0-9]+)*)+(/[A-Za-z0-9]+([._-][A-Za-z0-9]+)*)*$" & !~"(^|/)vendor/|(?i:(^|/)(con|prn|aux|nul|com[1-9]|lpt[1-9])([.]|/|$))"
_goArchiveVersion:      "^v(0|[1-9][0-9]*)[.](0|[1-9][0-9]*)[.](0|[1-9][0-9]*)(-((0|[1-9][0-9]*)|[0-9]*[A-Za-z-][0-9A-Za-z-]*)([.]((0|[1-9][0-9]*)|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*)?([+]incompatible)?$"
_goArchiveSlashVersion: "/v[0-9.]+$"
_goArchiveSlashMajor:   "/v([2-9]|[1-9][0-9]+)$"
_goArchiveGopkgMajor:   "[.]v(0|[1-9][0-9]*(-unstable)?)$"
// END generated Go archive patterns

#GoArchive: {
	target:  string
	version: #Version & !=""

	// A single operand is the legacy identity. A pair includes its module.
	_parts: strings.Split(strings.TrimPrefix(target, "go:"), "+") & ([_] | [_, _])
	_parts: [...#GoArchivePath]
	if len(_parts) == 2 {
		_module:  _parts[0]
		_package: _parts[1]
		_within:  true & (_package == _module || strings.HasPrefix(_package, "\(_module)/"))

		version: =~_goArchiveVersion
		_major:  strings.Split(version, ".")[0]
		if strings.HasPrefix(_module, "gopkg.in/") {
			_module:  =~_goArchiveGopkgMajor
			_matches: true & (strings.HasSuffix(_module, ".\(_major)") ||
				strings.HasSuffix(_module, ".\(_major)-unstable") ||
				(strings.HasPrefix(version, "v0.0.0-") &&
				(strings.HasSuffix(_module, ".v1") || strings.HasSuffix(_module, ".v1-unstable"))))
		}
		if !strings.HasPrefix(_module, "gopkg.in/") {
			if _module =~ _goArchiveSlashVersion {
				_module:  =~_goArchiveSlashMajor
				_matches: true & strings.HasSuffix(_module, "/\(_major)")
			}
			if _module !~ _goArchiveSlashVersion {
				_matches: true & (_major == "v0" || _major == "v1" || strings.HasSuffix(version, "+incompatible"))
			}
		}
	}
}

// BEGIN generated Go runtime targets
#GoRuntime: "go:archive/tar" |
	"go:archive/zip" |
	"go:bufio" |
	"go:bytes" |
	"go:cmp" |
	"go:compress/bzip2" |
	"go:compress/flate" |
	"go:compress/gzip" |
	"go:compress/lzw" |
	"go:compress/zlib" |
	"go:container/heap" |
	"go:container/list" |
	"go:container/ring" |
	"go:context" |
	"go:crypto" |
	"go:crypto/aes" |
	"go:crypto/cipher" |
	"go:crypto/des" |
	"go:crypto/dsa" |
	"go:crypto/ecdh" |
	"go:crypto/ecdsa" |
	"go:crypto/ed25519" |
	"go:crypto/elliptic" |
	"go:crypto/fips140" |
	"go:crypto/hkdf" |
	"go:crypto/hmac" |
	"go:crypto/hpke" |
	"go:crypto/md5" |
	"go:crypto/mldsa" |
	"go:crypto/mlkem" |
	"go:crypto/mlkem/mlkemtest" |
	"go:crypto/pbkdf2" |
	"go:crypto/rand" |
	"go:crypto/rc4" |
	"go:crypto/rsa" |
	"go:crypto/sha1" |
	"go:crypto/sha256" |
	"go:crypto/sha3" |
	"go:crypto/sha512" |
	"go:crypto/subtle" |
	"go:crypto/tls" |
	"go:crypto/x509" |
	"go:crypto/x509/pkix" |
	"go:database/sql" |
	"go:database/sql/driver" |
	"go:debug/buildinfo" |
	"go:debug/dwarf" |
	"go:debug/elf" |
	"go:debug/gosym" |
	"go:debug/macho" |
	"go:debug/pe" |
	"go:debug/plan9obj" |
	"go:embed" |
	"go:encoding" |
	"go:encoding/ascii85" |
	"go:encoding/asn1" |
	"go:encoding/base32" |
	"go:encoding/base64" |
	"go:encoding/binary" |
	"go:encoding/csv" |
	"go:encoding/gob" |
	"go:encoding/hex" |
	"go:encoding/json" |
	"go:encoding/pem" |
	"go:encoding/xml" |
	"go:errors" |
	"go:expvar" |
	"go:flag" |
	"go:fmt" |
	"go:go/ast" |
	"go:go/build" |
	"go:go/build/constraint" |
	"go:go/constant" |
	"go:go/doc" |
	"go:go/doc/comment" |
	"go:go/format" |
	"go:go/importer" |
	"go:go/parser" |
	"go:go/printer" |
	"go:go/scanner" |
	"go:go/token" |
	"go:go/types" |
	"go:go/version" |
	"go:hash" |
	"go:hash/adler32" |
	"go:hash/crc32" |
	"go:hash/crc64" |
	"go:hash/fnv" |
	"go:hash/maphash" |
	"go:html" |
	"go:html/template" |
	"go:image" |
	"go:image/color" |
	"go:image/color/palette" |
	"go:image/draw" |
	"go:image/gif" |
	"go:image/jpeg" |
	"go:image/png" |
	"go:index/suffixarray" |
	"go:io" |
	"go:io/fs" |
	"go:io/ioutil" |
	"go:iter" |
	"go:log" |
	"go:log/slog" |
	"go:log/syslog" |
	"go:maps" |
	"go:math" |
	"go:math/big" |
	"go:math/bits" |
	"go:math/cmplx" |
	"go:math/rand" |
	"go:math/rand/v2" |
	"go:mime" |
	"go:mime/multipart" |
	"go:mime/quotedprintable" |
	"go:net" |
	"go:net/http" |
	"go:net/http/cgi" |
	"go:net/http/cookiejar" |
	"go:net/http/fcgi" |
	"go:net/http/httptest" |
	"go:net/http/httptrace" |
	"go:net/http/httputil" |
	"go:net/http/pprof" |
	"go:net/mail" |
	"go:net/netip" |
	"go:net/rpc" |
	"go:net/rpc/jsonrpc" |
	"go:net/smtp" |
	"go:net/textproto" |
	"go:net/url" |
	"go:os" |
	"go:os/exec" |
	"go:os/signal" |
	"go:os/user" |
	"go:path" |
	"go:path/filepath" |
	"go:plugin" |
	"go:reflect" |
	"go:regexp" |
	"go:regexp/syntax" |
	"go:runtime" |
	"go:runtime/coverage" |
	"go:runtime/debug" |
	"go:runtime/metrics" |
	"go:runtime/pprof" |
	"go:runtime/race" |
	"go:runtime/trace" |
	"go:slices" |
	"go:sort" |
	"go:strconv" |
	"go:strings" |
	"go:structs" |
	"go:sync" |
	"go:sync/atomic" |
	"go:syscall" |
	"go:testing" |
	"go:testing/cryptotest" |
	"go:testing/fstest" |
	"go:testing/iotest" |
	"go:testing/quick" |
	"go:testing/slogtest" |
	"go:testing/synctest" |
	"go:text/scanner" |
	"go:text/tabwriter" |
	"go:text/template" |
	"go:text/template/parse" |
	"go:time" |
	"go:time/tzdata" |
	"go:unicode" |
	"go:unicode/utf16" |
	"go:unicode/utf8" |
	"go:unique" |
	"go:unsafe" |
	"go:uuid" |
	"go:weak"

// END generated Go runtime targets

// BEGIN generated Rust runtime targets
// Any node: name. That namespace never names a tree file.
#NodeRuntime: #External & =~"^node:"

#RustRuntime: "rust:alloc" |
	"rust:core" |
	"rust:proc_macro" |
	"rust:std" |
	"rust:test"

// END generated Rust runtime targets
#Raw:     "" | "***" | (#Directory & !~" ")
#Version: "" | string & =~"^([A-Za-z0-9][A-Za-z0-9._+!~-]*|sha(256|384|512):[0-9A-Fa-f]+)$" & =~"^.{1,512}$"

#Kind:        "import" | "include" | "embed" | "build-input" | "exec" | "config-ref"
#Resolution:  "file" | "directory" | "external" | "runtime" | "unknown"
#Provenance:  "builtin" | "pack" | "extension" | "declared"
#UnknownCode: "dynamic-import" | "computed-path" | "unresolved-alias" | "missing-config" |
	"unbounded-glob" | "unsupported-construct" | "parse-error" | "unmeasured-reader" |
		"external-unpinned" | "read-limit" | "outside-tree" | "config-extends-unread"
#DecidableBy: "toolchain" | "lockfile" | "config-file" | "observation" | "declaration"

#Edge: {
	from:       #Path
	kind:       #Kind
	raw:        #Raw
	T=to:       string
	resolution: #Resolution
	V=version:  #Version
	line:       int & >=0
	provenance: #Provenance
	// Implied marks an edge no statement wrote, such as a Python package
	// initializer run by membership. It is absent otherwise, carries no raw
	// operand and no line.
	implied?: true
	// Build_tagged marks, under -any-build, a Go edge that some build lacks.
	// It is absent otherwise.
	build_tagged?: true
	// An external edge reads a package URL from its pin, or says why not.
	package_url?:      string & =~"^pkg:(golang|npm|cargo)/"
	package_withheld?: "unpinned" | "ecosystem-unmeasured" | "target-shape"
	if resolution != "external" {
		package_url?:      _|_
		package_withheld?: _|_
	}
	if package_url != _|_ {
		version:           !=""
		package_withheld?: _|_
	}
	if implied != _|_ {
		raw:  ""
		line: 0
	}

	if resolution == "file" {
		to:      #Path
		version: ""
	}
	if resolution == "directory" {
		to:      #Directory
		version: ""
	}
	if resolution == "external" {
		to: #External
		if package_url == _|_ {
			package_withheld!: _
		}
		if version != "" && to =~ "^go:" {
			_goArchive: #GoArchive & {target: T, version: V}
		}
	}
	if resolution == "runtime" {
		to:         #GoRuntime | #RustRuntime | #NodeRuntime
		version:    ""
		provenance: "builtin" | "declared" | "extension"
		if provenance == "extension" {
			to: #GoRuntime
		}
	}
	if resolution == "unknown" {
		to:      ""
		version: ""
	}
}

#Unknown: {
	from: #Path
	code: #UnknownCode
	raw:  #Raw
	line: int & >=0
	decidable_by: [...#DecidableBy]
}

#FileDeps: {
	P=path:   #Path
	dialect:  #Dialect
	measured: bool
	trusted:  bool
	complete: bool
	edges: [...(#Edge & {from: P})]
	unknowns: [...(#Unknown & {from: P})]
	supplied_resolver?: true
	for e in edges if e.provenance == "extension" {
		if e.resolution == "runtime" || (e.resolution == "external" && e.version != "" && e.to =~ "^go:") {
			supplied_resolver!: true
		}
	}

	// A runtime edge names the file's own dialect's runtime. Go and Rust have a
	// pinned inventory. JavaScript and TypeScript take any node: name.
	if dialect == "go" {
		edges: [...{
			resolution: #Resolution
			if resolution == "runtime" {
				to: #GoRuntime
			}
			...
		}]
	}
	if dialect == "rust" {
		edges: [...{
			resolution: #Resolution
			if resolution == "runtime" {
				to: #RustRuntime
			}
			...
		}]
	}
	if dialect == "javascript" || dialect == "typescript" {
		edges: [...{
			resolution: #Resolution
			if resolution == "runtime" {
				to: #NodeRuntime
			}
			...
		}]
	}
	if dialect != "go" && dialect != "rust" && dialect != "javascript" && dialect != "typescript" {
		edges: [...{resolution: !="runtime", ...}]
	}
	if measured {
		trusted: false
	}
	if dialect == "json" {
		complete: false
	}
	if complete {
		if !measured {
			trusted: true
		}
		edges: [...{
			resolution: !="unknown"
			if resolution == "external" {
				version: !=""
			}
			...
		}]
		unknowns: []
	}
} & ({
	complete:        bool
	complete_kinds?: _|_
	if !complete {
		unknowns: [#Unknown, ...#Unknown]
	}
} | {
	dialect:  "json"
	complete: false
	complete_kinds!: ["embed", "import"]
	measured: bool
	if !measured {
		trusted: true
	}
	unknowns: []
	edges: [...{
		kind:       !="import" & !="embed"
		resolution: !="unknown"
		if resolution == "external" {
			version: !=""
		}
		...
	}]
} | {
	dialect:  "go"
	complete: false
	complete_kinds!: ["embed", "import"]
	supplied_resolver?: _|_
	measured:           bool
	if !measured {
		trusted: true
	}
	unknowns: [#GoKindUnknown, ...#GoKindUnknown]
	edges: [...{
		kind:       #Kind
		resolution: #Resolution
		if kind == "embed" || kind == "import" {
			resolution: !="unknown"
			if kind == "import" && resolution == "external" {
				version: !=""
			}
		}
		...
	}]
})

#GoKindUnknown: #Unknown & {code: "unsupported-construct" | "parse-error" | "missing-config" | "read-limit"}

#Batch: {
	schema_version: 1
	files: [...#FileDeps]
}

#Unit: {
	ecosystem: #Ecosystem
	name:      string
	if ecosystem == "repo" {
		name: #Directory
	}
	if ecosystem != "repo" {
		// Apply the same external-id rules after joining the wire fields.
		#id: "\(ecosystem):\(name)" & #External
	}
}

#DeclaredExport: [...{
	from: #Unit
	to:   #Unit
	// implied marks a pair no statement wrote and no written edge supports. It
	// is absent otherwise, so an export from before the field still validates.
	implied?: true
}]
