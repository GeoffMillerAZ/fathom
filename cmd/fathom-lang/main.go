// Command fathom-lang prints what fathom's language library reads from files,
// as JSON, for tools not written in Go (ADR-092). It uses the standard flag
// package. Dependency checks compose the standalone family packages here.
//
//	fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-result-cache DIR] [-pack DIR]
//	    [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows] PATH...
//	fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-pack DIR]
//	    [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows] [-git DIR -rev REV] PATH...
//	fathom-lang check [-root DIR] [-result-cache DIR] [-strict] PATH...
//	fathom-lang at [-root DIR] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH:LINE[-END]...
//	fathom-lang window [-root DIR] [-size N] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH:LINE...
//	fathom-lang outline [-root DIR] [-format text|json] [-max-nodes N] [-skeleton] [-deadline DURATION]
//	    [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH...
//	fathom-lang links [-root DIR] [-max-memory SIZE] [-module-memory SIZE] [-result-cache DIR] [-jobs N] [-family ID] [-broken [-base OLD] [-sarif]] [-brief]
//	fathom-lang gitlab [-root DIR] [PATH]
//	fathom-lang annotate [-root DIR]
//	fathom-lang find [-root DIR] [-result-cache DIR] [-jobs N] [-kind CANONICAL] [-dialect ID] [-max N] [-brief] PATTERN
//	fathom-lang treedelta [-list-unchanged] [-symbols] [-facts] [-locks] [-graph] OLD NEW
//	fathom-lang needs -root DIR -target FILE [-deadline DURATION] [-max-memory SIZE] (provisional)
//	fathom-lang treedelta [-list-unchanged] [-symbols] [-facts] [-git DIR] OLD NEW
//	fathom-lang needs -root DIR -provider PATH [-consumer PATH ...] [-no-tests] [-package-record FILE] [-on-unknown refuse|widen]
//	    [-entry PATH ...] [-check [-declared FILE] [-exposure]]
//	    [-written [-written-exclude PATH ...]] [-max-files N]
//	    [-deadline DURATION] [-max-memory SIZE]
//	fathom-lang review [-old-label L] [-new-label L] [-graph] [-catalog FILE] OLD NEW
//	fathom-lang review [-old-label L] [-new-label L] [-sarif] [-catalog FILE] [-brief] -git DIR OLD NEW
//	fathom-lang closure [-rows] [-root DIR] [-reverse] [-depth N] [-kinds deps,links,order] [-deps-kinds LIST]
//	fathom-lang review [-old-label L] [-new-label L] [-graph] OLD NEW
//	fathom-lang closure [-rows] [-root DIR] [-reverse] [-depth N] [-kinds deps,links,order,build-context,image-name] [-deps-kinds LIST]
//	    [-trust-unmeasured ID] [-format json|dot] [-max-memory SIZE] [-any-build] [-brief] PATH[#KEY]...
//	fathom-lang closure -reverse -go-packages [-root DIR] FILE.go...
//	fathom-lang cycles [-root DIR] [-kinds deps,links,order,build-context,image-name] [-deps-kinds LIST] [-trust-unmeasured ID]
//	    [-max-memory SIZE]
//	fathom-lang paths [-root DIR] [-kinds deps,links,order,build-context,image-name] [-deps-kinds LIST] [-trust-unmeasured ID]
//	    [-max-memory SIZE] A B
//	fathom-lang align -path PATH BASE OURS THEIRS
//	fathom-lang splice -path PATH BASE OURS THEIRS
//	fathom-lang occurrences [-root DIR] [-brief] NAME
//	fathom-lang occurrences [-root DIR] [-brief] -of PATH#NAME
//	fathom-lang pack [-root DIR] [-budget BYTES] [-brief] (-at PATH:LINE[-END]... | -diff FILE)
//	fathom-lang roles [-root DIR]
//	fathom-lang segment [-root DIR] [-deadline DURATION] [-max-memory SIZE] [-in-process] PATH...
//	fathom-lang schema NAME
//	fathom-lang schema -compat DIR
//	fathom-lang pack [-root DIR] [-budget BYTES] [-brief] (-at PATH:LINE[-END]... | -diff FILE | -trace FILE)
//	fathom-lang keys [-check FILE]
//	fathom-lang dialects [-pack DIR] [-json]
//	fathom-lang capabilities [-pack DIR]
//	fathom-lang resources [-root DIR] [-module DIR] [-values] [-policies] [-deadline DURATION] [-max-memory SIZE]
//	    [-in-process] PATH...
//	fathom-lang deps [-root DIR] [-dialect ID] [-trust-unmeasured ID] [-any-build] [-export | -rows] PATH...
//	fathom-lang pathfilters --map FILE [--root DIR] [--trust-unmeasured ID] [WORKFLOW...]
//	fathom-lang pathfilters -changed PATH [-changed PATH...] [--root DIR]
//	fathom-lang boundaries --rules FILE [--root DIR] [--strict] [--trust-unmeasured ID] [PATH...]
//	fathom-lang contract -catalog PATH [-source S] [-version V] [-kind K] [TYPE [ATTR]]
//	fathom-lang catalog import -dir DIR [-version V] [-region R] [-spec FILE] [-licence SPDX] [-tool NAME] [-replace] INPUT...
//	fathom-lang catalog diff A[@VERSION] B[@VERSION]
//
// PATH may be relative to -root or absolute. A file that cannot be read is a
// result of its own (its error is in the JSON) and the batch goes on.
//
// resources prints the resources and attributes an infrastructure-as-code file declares (pkg/lang/iac), in the same
// supervised child as extract. contract prints what a provider catalog an operator built states about a type. catalog import builds one from a local
// `tofu providers schema -json` export or a CloudFormation registry schema zip.
//
// extract reads in a supervised child process by default (supervise.go): a
// parser that never returns, a fatal stack overflow or a read that allocates
// past -max-memory costs that one file, which reads Incomplete with the reason
// in its notes, and the batch goes on with the next file. -in-process reads in
// this process instead, which a parser that never returns or overflows the
// stack takes down.
//
// The JSON is compatibility surface: fields are added, never renamed, and the
// top-level schema_version says which version of the shape this is. Exit 0 when
// every file was read, 1 when a file could not be read or the run stopped on an
// error, 2 on misuse (a bad flag, no PATH, an unknown command).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const usage = `usage:
  fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-result-cache DIR] [-pack DIR]
                      [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows] PATH...
  fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-pack DIR]
                      [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows]
                      [-git DIR -rev REV] PATH...
  fathom-lang check [-root DIR] [-result-cache DIR] [-strict] PATH...
  fathom-lang at [-root DIR] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH:LINE[-END]...
  fathom-lang window [-root DIR] [-size N] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE]
                      [-in-process] PATH:LINE...
  fathom-lang outline [-root DIR] [-format text|json] [-max-nodes N] [-skeleton] [-deadline DURATION]
                      [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH...
  fathom-lang extract -archive [NAME=]TAR ... [-out FILE] [-shards N] [-max-tree-bytes SIZE]
  fathom-lang extract -validate-archive FILE
                      [-deadline DURATION] [-max-memory SIZE] [-cache DIR] [-pack DIR]   (provisional)
  fathom-lang links [-root DIR] [-max-memory SIZE] [-module-memory SIZE] [-result-cache DIR]
                      [-jobs N] [-family ID] [-broken [-base OLD] [-sarif]] [-brief]
  fathom-lang gitlab [-root DIR] [PATH]
  fathom-lang inventory [-root DIR] [-max-memory SIZE] [-module-memory SIZE]
  fathom-lang facts [-root DIR] [-values]
  fathom-lang sbom [-root DIR] [-statement] [-crypto]
  fathom-lang delta [-root DIR] [-path PATH] [-parameters | -schema] OLD NEW
  fathom-lang annotate [-root DIR]
  fathom-lang find [-root DIR] [-result-cache DIR] [-jobs N] [-kind CANONICAL] [-dialect ID] [-max N] [-brief] PATTERN
  fathom-lang treedelta [-list-unchanged] [-symbols] [-facts] [-locks] [-graph] OLD NEW
  fathom-lang treedelta [-list-unchanged] [-symbols] [-facts] [-git DIR] OLD NEW
  fathom-lang prepare-package-record -root DIR -provider PATH -go ABSOLUTE-BINARY -out FILE
  fathom-lang needs -root DIR -provider PATH [-consumer PATH ...] [-no-tests]
                    [-package-record FILE] [-on-unknown refuse|widen]
                    [-entry PATH ...] [-check [-declared FILE] [-exposure]]
                    [-written [-written-exclude PATH ...]] [-max-files N]
                    [-deadline DURATION] [-max-memory SIZE]
  fathom-lang needs -root DIR -target FILE [-deadline DURATION] [-max-memory SIZE]   (provisional)
  fathom-lang review [-old-label L] [-new-label L] [-sarif] [-graph] [-catalog FILE] [-brief] OLD NEW
  fathom-lang review [-old-label L] [-new-label L] [-sarif] [-brief] -base DIR -diff FILE
  fathom-lang review [-old-label L] [-new-label L] [-sarif] [-catalog FILE] [-brief] -git DIR OLD NEW   (provisional)
  fathom-lang closure [-root DIR] [-reverse] [-depth N] [-kinds deps,links,order,build-context,image-name]
                      [-deps-kinds LIST] [-trust-unmeasured ID] [-format json|dot] [-rows] [-max-memory SIZE]
                      [-any-build] [-brief] PATH[#KEY]...
  fathom-lang closure -reverse -go-packages [-root DIR] FILE.go...
  fathom-lang cycles [-root DIR] [-kinds deps,links,order,build-context,image-name] [-deps-kinds LIST]
                     [-trust-unmeasured ID] [-max-memory SIZE]
  fathom-lang paths [-root DIR] [-kinds deps,links,order,build-context,image-name] [-deps-kinds LIST]
                    [-trust-unmeasured ID] [-max-memory SIZE] A B
  fathom-lang align -path PATH BASE OURS THEIRS
  fathom-lang splice -path PATH BASE OURS THEIRS
  fathom-lang occurrences [-root DIR] [-brief] NAME
  fathom-lang occurrences [-root DIR] [-brief] -of PATH#NAME
  fathom-lang pack [-root DIR] [-budget BYTES] [-brief] (-at PATH:LINE[-END]... | -diff FILE)
  fathom-lang roles [-root DIR]
  fathom-lang segment [-root DIR] [-deadline DURATION] [-max-memory SIZE] [-in-process] PATH...
  fathom-lang schema NAME
  fathom-lang schema -compat DIR
  fathom-lang pack [-root DIR] [-budget BYTES] [-brief] (-at PATH:LINE[-END]... | -diff FILE | -trace FILE)
  fathom-lang rows [-engine sqlite|duckdb] [-file PATH]
  fathom-lang keys [-check FILE]
  fathom-lang dialects [-pack DIR] [-json]
  fathom-lang capabilities [-pack DIR]
  fathom-lang resources [-root DIR] [-module DIR] [-values] [-policies] [-deadline DURATION] [-max-memory SIZE]
                        [-in-process] PATH...
  fathom-lang deps [-root DIR] [-dialect ID] [-trust-unmeasured ID] [-any-build] [-export | -rows] PATH...
  fathom-lang deps -tree [-root DIR] [-trust-unmeasured ID] [-any-build] [-rows] -companion FILE [-commit ID]
  fathom-lang rollup [-root DIR] [-trust-unmeasured ID] [-max-files N] [-dependents UNIT]
  fathom-lang pathfilters --map FILE [--root DIR] [--trust-unmeasured ID] [WORKFLOW...]
  fathom-lang pathfilters -changed PATH [-changed PATH...] [--root DIR]
  fathom-lang boundaries --rules FILE [--root DIR] [--strict] [--trust-unmeasured ID] [--sarif] [PATH...]
  fathom-lang contract -catalog PATH [-source S] [-version V] [-kind K] [TYPE [ATTR]]
  fathom-lang catalog import -dir DIR [-version V] [-licence SPDX] [-tool NAME] [-replace] <export.json | V=export.json>...
  fathom-lang catalog import -dir DIR -region REGION [-spec FILE] [-licence SPDX] <schemas.zip>
  fathom-lang catalog diff A[@VERSION] B[@VERSION]

delta compares exact Go and Python symbol fingerprints, shell function fingerprints, Markdown sections,
CUE definitions and fields written once and reached through plain struct braces (provisional), and the
lines of Dockerfile stages, Dockerfile arguments above the first stage, Compose services, Taskfile tasks,
workflow jobs, Kubernetes resources and Terraform blocks in OLD and NEW (the last two provisional). For all but
Dockerfiles a change outside every block is counted as outside-blocks. Use
-path PATH with one
snapshot on stdin (-). Unavailable comparisons are counted on the document.
Java classes and members are compared too (provisional). Overloads pair by equal signature, and a pair
that cannot be told reads unknown-occurrence.
TypeScript (.ts, .tsx, .mts, .cts; provisional) declarations are compared by the tokens of the syntax
tree, with overloads paired as for Java. A file with a syntax error reads syntax-errors.
CSS rules, custom properties, keyframes and Tailwind theme names are compared by name. A name with
several rules is compared by their ordered list, and "rules" counts them on each side.
JavaScript (.js, .cjs, .mjs; provisional) symbols with unique names are compared too. The document then adds
"carried", the unchanged symbol spans, and "residue", every other byte named by its region.
-parameters (experimental) adds the parameters of Python, JavaScript and TypeScript functions and methods
present on both sides that were added, removed, moved, changed in kind, default or annotation, made required
or made optional. Names, positions and lines only. A signature that may differ from the written one is
listed as unknown with its reason. With -schema (provisional) OLD and NEW are GraphQL schema documents, and
each change reads breaking, dangerous, safe or unknown by the rules of graphql-js. An unread document makes
the whole answer unknown and exits 1.
With -schema and two .cue files (provisional) each exported definition reads breaking only when it is gone or
a counterexample shows data the old one accepted and the new one rejects. It reads safe when unchanged or added.

Native JSON documents also carry schema (the name for fathom-lang schema NAME) and tier (its stability).
These fields appear only on the header of a framed stream. Older documents may omit them. The sketches
below omit them for brevity. Headerless streams and foreign formats keep their own shapes.

-module-memory SIZE (provisional) allows 64 to 256 whole MiB per grammar module on extract, at, outline,
window, links and inventory. A raise requires a supervised process and enough -max-memory. It uses one
worker and excludes archive, in-process, WASI and served reads. The default is 64MiB.
extract reads each PATH (absolute, or relative to -root, default the working
directory) and prints {"schema_version":1,"files":[{"path":...,"error":...,
"result":...}]} as JSON. A file that cannot be read has an error and a null
result, and the other files are still read.
With -archive (provisional) extract reads each file of a tarball, gzipped or not, in memory: nothing is extracted to
disk. A link, a special file, a "..", absolute or duplicate name, or more than -max-tree-bytes refuses the whole
tarball. Several tarballs are named NAME=TAR and rows are keyed by root name. The output is JSON Lines: a header with
each tree's digest, one row per file in root then path order whatever -shards is, and a footer with the counts and the
digest of every line before it, so a cut stream is detectable. With -out FILE a rerun keeps the complete rows FILE
holds and reads only the rest, byte-equal to one run, and refuses a FILE from other
inputs, settings or builds of fathom-lang. Resume checks each retained file row and refuses a damaged row or a
legacy prefix without row digests. Use -validate-archive FILE (or - for stdin) alone to check a complete stream
and print the file, error and incomplete counts. Validation checks integrity, not who wrote the stream.
fathom-lang at (provisional: its JSON shape may change in a minor release) reads each distinct
PATH once, as extract does, and answers each PATH:LINE or PATH:LINE-END with {"path","start","end",
"status","enclosing","touched","complete","error"} in {"schema_version":1,"queries":[...]}, in argument
order. status is found, none or unknown: unknown when the read cannot decide (a symbol with no end
line, an incomplete or skipped read), and then enclosing is a hint or null. enclosing is the innermost
symbol holding the whole range, touched every symbol the range reaches, complete false when a symbol
without an end line may reach into it. LINE and END are at least 1 and END is not below LINE, else exit 2.
For a .yml or .yaml file that no dialect claims, at, window and outline answer key paths (provisional)
such as server.tls.enabled or jobs[2].name, or give "reason" when they cannot.
For a .toml file they also answer its tables (provisional) such as dependencies.tokio or bin[1].
No source text is printed. Exit codes as extract.
fathom-lang window (provisional: its JSON shape may change in a minor release) reads each distinct PATH once,
in one bounded read (the deadline, the 2 MiB read limit), and plans the lines to show around each PATH:LINE (a
range is exit 2) with {"path", "line","size","lines","plan","error"} in {"schema_version":1,"queries":[...]},
in argument order. -size N (default 100, at least 1) is the most lines of a window. The plan is the extent of
the largest symbol, its doc block included, that holds the line and fits N lines ("snap":"symbol", "snapped"
that symbol), else N lines centered on the line ("snap":"centered"). plan holds
"line","size","start","end","snap","snapped","status" (as at) and "breadcrumb", every symbol with a known span
holding the line, outermost first. status and breadcrumb describe the line itself: on a complete read, a
doc-block line outside every symbol body snaps to the symbol but status is none and breadcrumb empty, since
the line is no symbol's body; a doc line inside an enclosing symbol's body (a field's doc in a struct) has
that symbol's status and breadcrumb. lines is the line count of the very bytes that were read, so a plan never
runs past them. A plan carries positions only: every symbol in "snapped" and "breadcrumb" has an empty
signature, and a Markdown heading with an HTML or MDX comment an empty name. An extraction that passes the
deadline makes the file unreadable (a read-deadline entry, exit 1),
and while GOMAXPROCS abandoned acquisitions are running no new file is acquired (read-busy); while
GOMAXPROCS abandoned extractions are running a file is still acquired and then not parsed (read-busy), so
a file that cannot be acquired, a missing path, keeps its own open error.
Flags may follow PATH:LINE (window PATH:LINE -size N); "--" ends the flags, so a PATH starting with "-"
follows it. Unlike extract, window refuses a nonregular input (a FIFO, a device) and a file over the read
limit as unreadable, not as a skipped result. A line past the end of the file, or an unreadable file, has a
null plan and an error, and exits 1. No source text is printed. Other exit codes as extract.
fathom-lang outline (provisional: its text and JSON forms may change in a minor release) reads each PATH as
extract does and prints the shape of the file: its symbols nested by span containment, with only strings the
read carries. Text form: a header "# PATH dialect=D level=L[ incomplete][ skipped=REASON]", one line per
node, indented two spaces per depth, "LINE-END KIND NAME[  SIGNATURE]" (END is ? when the symbol has no end
line, KIND is the canonical kind or else the kind), and a footer "# symbols=N references=N unresolved=N
facts=N notes=N[ omitted=N]". -max-nodes N drops the deepest level first, then the next, until at most N
nodes remain (a top level alone over N keeps its first N), and the footer then ends with omitted=. -format
json prints {"schema_version":1,"files":[{"path","error","outline"}]} with outline null for a file that could
not be read (text prints "# PATH error=..." for it). An incomplete or skipped read still prints an outline,
flagged in its header. -skeleton (text only) adds each node's doc span, "LINE-END doc=FIRST-LAST KIND NAME"
(NAME empty for a Markdown heading with a comment) or
doc=- when the symbol has none or it is not known, and ends the header with " docspan=STATE", the dialect's
docspan state in the capability matrix, so a doc=- of an unmeasured dialect reads as unknown, not as no doc;
the doc span is positions only, never comment text. JSON always carries doc_line and doc_end_line (omitted
when 0), so -skeleton with -format json exits 2. -max-nodes below 0, an unknown -format and no PATH exit 2. Exit codes as
extract.
check reports each file's dialect, cleanliness, syntax error count and up to 50 positions.
A skipped or incomplete file, including one without a syntax parser, cannot be clean.
A file whose classification reads the tree (chart, role, module markers) reports an unobserved check.
Exit codes as extract. With -strict, a non-clean file in a proven dialect also makes the command exit 1.
extract -rows (provisional: the row shape may change in a minor release) prints JSON Lines in place of the
nested document, from the same reads, with the same flags and exit codes. The first line is {"row":"header",
"rows_version":2,"schema_version":1}. Each file then has a {"row":"file",...} line and its symbol, reference,
unresolved, fact, note and site lines. A row is identified by "path", "row" and "i" (a zero-based position).
Use "to_i", "from_i" and "entity_i" to join to the symbol position in the same file. A null position is
unknown. A site row's "reference_i" names its reference position in that file. A file that could not be read
has a file line with its error and "has_result":false. "null_arrays" names the arrays the nested document
prints as null.
fathom-lang rows (provisional) prints a SQL load script and views for this export. Choose sqlite or duckdb
with -engine and name the export with -file. The command prints SQL without opening the export.
fathom-lang gitlab (provisional) reads one GitLab CI pipeline (default .gitlab-ci.yml) with its local includes and
prints its include, extends, needs, dependencies, !reference and trigger links and the variable names each job
writes, never a value. Nothing is fetched: a remote, project, template or component include reads unknown.
fathom-lang links (provisional) joins local file results and reports skipped paths as JSON.
With -broken (provisional) links lists only the references whose target is missing and counts the undecided ones by
family and reason. It exits 1 when it lists one, 3 when it lists none but some file was not read, and 0 only when every
file was read and nothing is missing. A symlink does not count as unread. -sarif prints SARIF 2.1.0. -base OLD lists
only what is missing in -root and not missing in OLD, never compared by line.
Its css-class family runs only with -family css-class. It says which files use a CSS class and which selectors no
file uses.
Its checkov-resource family is experimental: a link says a custom Checkov check examines a block, not that it passes.
fathom-lang inventory (provisional) lists external inputs, declared pins, and their source lines as JSON.
fathom-lang keys (provisional) prints the fact-key catalog: each key template, its dialects, tier, value domain and
absence meaning, and a digest. -check FILE (provisional) validates a stored facts output against it.
fathom-lang facts (provisional) composes the source views into one JSON policy input and names unavailable sections.
Its coverage (provisional) says per resource file whether a missing resource may be stated.
Its declared_versions lists each written language or tool version with its position, or a gap with a reason.
Each written version has a support: proven, version-unmeasured, no-table or unknown.
Its suppressions lists each inline checker suppression by tool, rule and position. Reason text is never printed.
fathom-lang sbom (provisional) exports observed inventory inputs and directly imported
packages as CycloneDX 1.6 with source lines and coverage.
With -crypto (provisional) it adds a component per cryptography algorithm and key size the covered packages name.
With -sarif (provisional) review and boundaries print SARIF 2.1.0, what they could not decide as kind "open".
With -git DIR (provisional) review reads OLD and NEW as revisions of the repository DIR, in the forms
treedelta -git takes. It takes no -base, -diff or -graph. git stash create prints an id that reviews
uncommitted tracked changes, as in review -git . HEAD ID. Untracked files are not in that commit, so they
are not reviewed.
With -base DIR -diff FILE (provisional) review applies a unified diff to DIR in memory and reviews the result, so a
patch is checked before it touches the tree. Nothing is written. A hunk applies only at its stated line with its
exact context. A refused diff is refused whole: header.refused.new reads patch- and a reason (context-mismatch,
binary, outside-root, beyond-symlink, named-twice, missing, exists, mode-mismatch, unsupported, unreadable,
too-large, malformed), stderr names the file section and diff line, and the exit is 1.
fathom-lang review (provisional) composes one JSON document for a change between two directory trees from the
treedelta, delta, inventory and resource views: header (labels, file counts, refusals, limits hit and every skipped
path with its reason), files (added, removed, changed, moved), changed_files (dialect and completeness per side),
symbols (exact Go token changes, residual counts, files not compared), inputs (pin class changes and weakening),
resources (changed attribute classes and written values, never a value, unranked), properties (yes, no or
unknown each) and hazards (permission-widened and pin-weakened findings with both lines, suppression-added
findings (provisional), unknowns with reasons, and new jobs). It reads no version control,
resources (attribute class changes, unranked), tests (Go tests removed, renamed, newly skipped or with fewer assertion
calls, and what was unread) and properties (yes, no or unknown each). It reads no version control,
no network and runs no tool, never says a change is safe, and exits 1 when the tree delta is incomplete.
With -catalog FILE (experimental), a CloudFormation catalog made by catalog import -region, hazards.replacements
reads each changed property as replaces, may-replace, in-place or unknown, with the field that says so. in-place
needs a catalog imported with -spec, else it reads unknown one-source-only. No
catalog, a type it lacks, a transform type or an intrinsic value reads unknown. A replacement carried over from a
referenced resource is not read, so a property that reads a changed resource is unknown. It takes no -sarif. No
catalog is fetched.
hazards.semver (provisional, class semver-candidate) reads each changed Go package from declaration text: major for a
removed exported package-level name, minor for added names with every reachable declaration unchanged, else unknown
with its reasons, or none. Commands and internal packages read out-of-scope. It is a candidate and not a verdict.
With -graph (provisional) review adds "graph", the same section treedelta -graph prints, and exits 1 when it is
unknown. It takes OLD and NEW only, without -sarif, -base or -diff.
fathom-lang treedelta (provisional) compares two directory trees file by file from bytes and modes only, and
prints {"schema_version":1,"complete",...} with paths, SHA-256 digests and reason codes, never file text. A path
is added, removed or changed by its identity: kind, executable bit and the digest of its bytes or of a symlink's
target text. A symlink is never followed. A removed and an added path form a move only when they alone carry an
identity, no unchanged path does and no skip other than a .git entry directly under the root, and no residual
other than an oversize file, leaves a root partly unread; other shared identities are listed as groups.
A path it cannot decide is a residual naming its side and reason (oversize, nested-repo, name-invalid quoted,
not-regular, unreadable,
under-skip); a root over the inventory limits is refused and nothing is decided. complete is true only with no
refusal, skip or residual; otherwise exit 1. -list-unchanged also lists unchanged paths per root.
With -symbols (provisional) it adds "javascript_deltas", the delta document of each differing JavaScript file.
With -symbols it also reads both trees and adds "symbols": Go and Python declarations moved between
files by equal body, signature and context tokens, never intent, and renamed inside one file where all but the
name is equal and the body has 20 tokens or more. A symbol gone from its old file with no proven new place or name
is unknown (no-equal-tokens, tie, no-body, no-fingerprint, unread-file, body-too-small, names-itself,
no-token-count, no-source), never deleted.
With -facts (provisional) it also reads both trees and adds "facts": added, removed and changed facts per file,
entity and catalog key template, with both lines (0 on the absent side) and no value. A fact that could not be
compared is in facts.unknown with its reason. A rename is a removal and an addition. A changed file whose field
types read unknown on both sides has one type-unread row with their count.
With -locks (provisional) it also adds "locks": per npm or Cargo lockfile path that differs, the packages added,
removed and changed in version, source class changes and removed integrity marks. Packages compare as a multiset of
name and version, and npm moves between install paths are only counted. A refused lockfile is unknown with no rows.
With -graph (provisional) it also builds the dependency graph closure walks by default for both trees and adds "graph":
nodes and arcs only one side holds, each added, removed or unknown with its side. A row is unknown, with reasons, when
the other tree was not read well enough to say it is not there. An arc that moved to another line is no change.
graph.coverage has one record per edge kind, vouched only when both trees are. A root that was not read gives unknown.
tree_digests.old and tree_digests.new name each root by a SHA-256 tree digest over its regular files and symlinks,
with the root .git entry left out. A root with a refusal, residual or other skip, or one that cannot be read, has
unknown with its reason in place of a digest.
With -git DIR (provisional) OLD and NEW are revisions of the repository DIR, and each side also carries git_tree,
its verified git tree id. extract -git DIR -rev REV (provisional) reads PATH from that tree and adds "tree" with
the digest and git_tree. REV is HEAD, a ref name, a full object id or a unique short id of 7 or more
digits, each of which may be followed by ~N for the Nth first parent. treedelta takes the same forms.
No git binary runs. A symlink or submodule
is never read as a file, so a submodule withholds the digest. -git takes no -root and no -rows.
fathom-lang annotate (provisional) reads PATH:LINE[:TEXT] records on stdin and emits one JSON line per record.
It attaches an enclosing symbol to a uniquely parsed hit on a witnessed file under -root. Unresolved records
retain the input and carry an error. Any unresolved record results in a diagnostic on stderr and exit 1.
fathom-lang find (provisional) emits name matches in JSON Lines, followed by one summary with read and
skip counts, skipped paths and whether -max limited the output. A name is matched exactly or as a prefix,
unless it contains shell glob syntax. Quote glob patterns to pass them to find. The default -max is 1000.
find, links and the other commands that read a whole tree parse in several child processes, the smaller of 4 and the
cores by default. find and links take -jobs N, from 1 to 16. The output does not depend on it. Each child keeps its
own memory limit. serve answers one request at a time, so it runs at most one request's children at once.
fathom-lang closure, cycles and paths (provisional) answer graph questions over the whole tree. closure walks from
PATH or PATH#KEY (a symbol) along dependency arcs, or with -reverse to what depends on it, and prints the reached
set as JSON (or Graphviz DOT with -format dot). Its set is a lower bound unless "complete" is true: every stopper is
a node whose arcs the reader could not see, with the code that says why. closure -rows (provisional) prints
node, arc, stopper and coverage rows as JSON Lines. closure -reverse -go-packages (provisional) prints the Go
packages a change to a Go file can reach, from the written imports of every
Go file. In reverse only a stop that may name a tree
file counts, plus every tree file the read skipped. -kinds picks the arc sources: deps (default), links, order,
and the opt-in experimental build-context and image-name, whose name arcs are marked candidate.
-deps-kinds picks the deps edge kinds (default import, embed, build-input; config-ref, include and exec are
opt-in), and every answer states the kinds followed. Dependency-only closure with import and optional
embed expands proven unconditional Go directories. Its package-member arcs reach direct non-test Go files.
In one root -reverse follows those arcs from files to directories and then to importers.
Other directory dependencies carry directory-dependency. cycles lists every cycle. paths
prints the shortest path from A to B. Exit 0 when answered, complete or not, 1 when the tree read was incomplete or a
PATH was never read, 2 on misuse. See fathom-lang closure -h.
fathom-lang pack (provisional) lists the Go, Python, TypeScript and JavaScript spans worth reading before a
change, at most -budget bytes of source (default 32768): the declarations holding the anchors, then the
headers of the same-package and imported in-tree declarations whose names they write, then those bodies, then
the headers of the declarations naming an anchored one.
A name match is a candidate. Omitted spans, unread files, closure stops and unheld anchors are named. Positions only.
Exit 0 on success, 1 when a file could not be read or the diff does not match the tree, 2 on misuse.
fathom-lang align (provisional) says which symbols of one Go or Python file two sides changed from a base. Each
symbol and gap is unchanged, ours, theirs, same, both or removed_changed, with byte ranges and no file text. Pass
/dev/null for an absent side. Exit 0 on success, 1 when a file is unread or the answer is unknown, 2 on misuse.
Python, TypeScript and JavaScript search the same file and the in-tree files they import, through one
re-export. A TypeScript or JavaScript anchor that would take over half the budget comes after those headers,
which leave out comments. Such a file with a syntax error gives the declarations still found and is a stop.
A name match is a candidate. -trace reads a Go panic, Python traceback or Node stack and anchors on its frames in
the tree, nearest the failure first, naming ambiguous and stale frames. It prints no text of the trace and refuses
one with no readable frame. Omitted spans, unread files, closure stops and unheld anchors are named. Positions only.
Exit 0 on success, 1 when a file could not be read or the diff does not match the tree
or the trace is refused, 2 on misuse.
fathom-lang splice (experimental) merges one Go or Python file by symbol and prints the merged bytes.
It refuses when both sides changed one symbol or the lines between two symbols, or when the merged names do not
fit. It writes no file. Exit 0 on a merge, 1 on a refusal with its reason on stderr, 2 on misuse.
fathom-lang occurrences (provisional) prints exact Go, Python, Rust, Java,
TypeScript, JavaScript and bash identifier ranges in JSON Lines.
In SQL files, read as PostgreSQL, an unquoted NAME matches without case and a quoted identifier exactly. A dotted
NAME such as public.users matches identifiers joined by dots. It binds nothing. unknown lists the spelling in a
dollar quoted body and NAME written as a reserved word. Another SQL dialect is a named skip.
In CUE files NAME matches field labels, references and selectors, through imports too. It matches spelling and binds
nothing. For a NAME without a leading #, unknown lists computed indexes and dynamic labels.
In Terraform and OpenTofu files a dotted NAME such as var.region, local.tags, module.net.vpc_id or
aws_s3_bucket.logs matches the references of expressions. Such a name belongs to the directory of its file. A
reference to the whole object holding NAME, or one with a computed key that may be a part of NAME, is listed in
unknown, because the text does not say it reads NAME.
In GitHub Actions workflows and action files a context NAME such as secrets.TOKEN, vars.REGION, inputs.debug,
steps.ID.outputs.NAME or needs.JOB.outputs.NAME matches expressions without case. needs.JOB also matches needs
lists. unknown lists computed keys, whole contexts and secrets: inherit.
With -of PATH#NAME it lists only the places that mean the Go package level func, type, var or const that PATH
declares, in its package and its importers. Methods and fields are refused. unknown lists dot imports, files
with a syntax error, composite literal keys and selectors in a tree with no module path.
The per-file rows count spelling matches in comments and strings separately. The final row reports skips.

fathom-lang roles (provisional) prints one JSON line per file with its role (generated, vendored, test, fixture,
example, docs or source) and the id of the rule that decided it. A file whose role needs something that was
not read carries unknown with the reason instead. A row also lists its entry points (Go mains, standard-library
mux handlers, Python __main__ guards, console scripts, workflow jobs with no needs), or entry_unknown, and its
fan-in: how many other files reach it, with a dense rank. The final row reports skips. It reads fan_in partial,
with stop codes, when an unread dependency may make a count too low. A Python or TypeScript test file also
carries test_unit, the pytest or jest configuration that collects it, or test_unit_unknown. No configuration is run.
The entry and test readers skip files the role scan could not read. If graph loading fails, roles prints the
classifications with entry_unknown, omits the counts and ranks, reports partial fan_in and returns the error.
fathom-lang segment (provisional) partitions Go, Python, TypeScript and Markdown files into header, symbol and gap
regions of whole lines, as byte offsets with exclusive ends that cover the whole file. status is partial, with
reasons, when a region may hide a symbol. For Go, Python and TypeScript, lexical.spans also cuts the file into code,
comment and string bytes. A file not read that way is one unknown span with a reason. It prints names and positions,
never file text.

fathom-lang needs -target (provisional) lists the tree files a TypeScript or JavaScript file needs, each with a
reason and one shortest chain. Exit 0 when the set is complete, 1 when it is unproven, 2 on misuse.

fathom-lang deps -tree (provisional) reads dependencies from one bounded tree inventory and writes a companion
with the exact transport digest, inventory, skips and dependency reader dialects. Its commit is unknown unless
the caller supplies -commit. No Go build configuration is applied.
fathom-lang schema (provisional) prints the JSON Schema (draft 2020-12) that one form of output follows, embedded in
the binary. The names are listed at the end. extract is the nested document, rows is one line of extract -rows,
deps-rows is one line of deps -rows, deps-tree is the deps -tree companion, and outline is the JSON form.
The same files are under
docs/schema/fathom-lang in the source tree. schema -compat DIR compares them with the copy in DIR and exits 1
on a removed or retyped key or a shrunk closed set. schema compat prints the schema of that report.
dialects (cohort_state and cohorts are provisional) prints {"schema_version":1,"dialects":[...]} with every dialect and
its measured level and provisional capability evidence.
capabilities prints the provisional JSON capability matrix (schema_version 1),
including fact evidence, rollout rings, and view prerequisites and delivery.
A planned view can have proven prerequisites and still reads runnable:false.
Exit 0 on success, 1 when a file could not be read or the run failed, 2 on misuse.
-pack DIR adds the dialect pack in DIR (dialects/<id>/dialect.json and the
queries and doc specs it names). A pack that breaks a rule is refused whole.
extract reads in a child process it supervises. A file whose read passes
-deadline (default 30s, which may only be lowered) and then a margin, whose read
ends the child (a fatal stack overflow, any other death) or whose read takes the
child past -max-memory (default 4GiB) is a result that reads Incomplete, with a
note that says why, and the batch goes on in a new child. -in-process turns this
off and reads in this process; its output is the same for a batch that does not
fault. A wasip1 build cannot start a process: its supervised reads run in this
process, one line on standard error says so, -max-memory is not enforced and only
the host ends a stuck read.
resources reads the Terraform, OpenTofu, CloudFormation and Pulumi YAML files it is
given, and with -module DIR one Terraform directory as a module, and prints
{"schema_version":1,"files":[{"path":...,"error":...,"result":...}],
"coverage":[...]} with the
field names of iac.ResourceSet: each resource with its attributes, each attribute
with a path, a class (literal, defaulted, reference, expression or unknown), its
references and a span. -declarations adds value-free Terraform and OpenTofu blocks.
A value is printed only under -values, and a value the source marks secret
never is. The two flags cannot be combined. It reads in the supervised child that extract uses
and takes the same -deadline, -max-memory and -in-process; a file whose child was
killed has an error and a null result. A file no reader reads has an error.
coverage (provisional) holds one record per file for the resources family:
path, scope, family, state (vouched, partial or unvouched) and ground codes.
-policies (provisional) reads JSON policy documents, CloudFormation or SAM templates and Terraform or OpenTofu
files and lists their IAM policy
statements in place of resources: position, effect, action patterns, resource and principal classes, condition
operators and keys. A policy is known by its shape, so one computed as a whole is not found. An action or a
condition key prints only as service:Name, and no value. complete is false where something was not read. It
cannot be combined with -values, -declarations or -module.
deps prints direct dependencies and typed unknowns from repository-relative
paths. -export writes a bare array of declared unit pairs.
deps -rows (provisional: the row shape may change in a minor release) prints JSON Lines in place of the
document, from the same reads, with the same flags and exit codes: a header row, then per file a file row
(every field of the nested file except its two arrays) and its edge and unknown rows, each with path and i and the
fields of the nested object. complete is on every file row: no edge row is not no dependency for a file that
is not complete. -rows with -export exits 2.
pathfilters checks GitHub Actions push and pull request path filters against
declared entries and their local dependencies. With -changed (provisional) it
says which workflows a change to the named files runs, with no map file.
boundaries checks direct imports against a rule file, and with deny_reachable
(provisional, schema_version 2) chains of imports. --strict fails on unverified
rules as well as violations.
contract prints a catalog's source, line and versions, with only -catalog; with
TYPE, what the catalog states about that type (default: the highest version and
the catalog's own source), with each attribute's type, required, optional,
computed, sensitive, deprecated and replacement facts; with TYPE and ATTR, only
that attribute and the attributes nested under it.
catalog import builds a catalog from files you made, with the builder fathom iac import
uses, installs it in DIR and prints {"schema_version":1,"catalog":{...}}: its path, source,
line, versions and replacement_facts. An export is the output of
tofu providers schema -json for exactly one provider (one major line), made at the
version you pass with -version or write as V=export.json. A catalog built from exports
carries attributes, required, sensitive, deprecated and upgrade impact and no
replacement facts, and its manifest says so. A catalog already in DIR for the same line
is merged, never dropped, and a release with different content is refused unless
-replace. With -region the input is a CloudFormation registry schema zip you fetched,
imported as that region's catalog. -spec FILE adds the CloudFormation resource specification
you fetched for that region. Where the two differ on replacement the stricter one stands.
Nothing is downloaded.
catalog diff (provisional) compares two imported versions of one provider and prints
{"schema_version":1,"diff":{...}}. A and B are catalog files, and may be the same one. With no
@VERSION the highest version is read. Each attribute row lists its changes: added, removed,
newly_required, required_unknown, newly_deprecated, no_longer_deprecated, block_changed,
type_changed, settability_changed, sensitivity_changed, write_only_changed, nesting_changed,
min_items_changed, max_items_changed, replacement_changed and replacement_unknown. A replacement
the catalog does not state is unknown, never in place.
Added and removed types are listed once. A type that could not be read is listed under unread.
The provider's own configuration is not compared.`

// schemaVersion is the version of the envelope the commands print. It
// changes only with a break; added fields do not change it.
const schemaVersion = 1

// usageError is misuse of the command line: a bad flag, a missing PATH.
type usageError struct{ error }

func (e usageError) Unwrap() error { return e.error }

// errUnreadable is the error of a run whose JSON was printed but in which a
// file could not be read.
var errUnreadable = errors.New("one or more files could not be read; see their error fields")

// maxWalk bounds -walk: the most files one sibling listing may hold.
const maxWalk = 200000

func main() {
	supervise.Hook() // serves a pinned-binary caller of pkg/lang/supervise
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, in io.Reader, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, shortHelp())
		return 2
	}
	// Not a case of the switch below: the usage text lists those, and version is only in the short help.
	if args[0] == "version" || args[0] == "--version" {
		return printVersion(out)
	}
	// annotate returns the caller's input, and serve redacts each answer itself. A command that writes frames turns
	// the rule off with unredacted, after it has parsed its own flags.
	if args[0] != "annotate" && args[0] != "serve" {
		outw, errs := &redactingWriter{w: out}, &redactingWriter{w: errw}
		defer outw.flush()
		defer errs.flush()
		out, errw = outw, errs
	}
	var err error
	switch args[0] {
	case "extract":
		err = cmdExtract(ctx, args[1:], in, out)
	case "check":
		err = cmdCheck(ctx, args[1:], in, out)
		if errors.Is(err, errCheckFindings) {
			return 1
		}
	case "at":
		err = cmdAt(ctx, args[1:], out)
	case "find":
		err = cmdFind(ctx, args[1:], out)
	case "pack":
		err = cmdPack(ctx, args[1:], out)
	case "roles":
		err = cmdRoles(ctx, args[1:], out)
	case "align":
		err = cmdAlign(ctx, args[1:], out)
	case "splice":
		err = cmdSplice(ctx, args[1:], out)
	case "occurrences":
		err = cmdOccurrences(ctx, args[1:], out)
	case "window":
		err = cmdWindow(ctx, args[1:], in, out)
	case "segment":
		err = cmdSegment(ctx, args[1:], out)
	case "annotate":
		err = cmdAnnotate(ctx, args[1:], in, out)
	case "outline":
		err = cmdOutline(ctx, args[1:], out)
	case "gitlab":
		err = cmdGitLab(ctx, args[1:], out)
	case "links":
		err = cmdLinks(ctx, args[1:], in, out)
		if errors.Is(err, errLinksUnread) {
			fmt.Fprintln(errw, "fathom-lang:", err)
			return 3
		}
	case "inventory":
		err = cmdInventory(ctx, args[1:], out)
	case "needs":
		err = cmdNeeds(ctx, args[1:], in, out)
	case "prepare-package-record":
		err = cmdPreparePackageRecord(ctx, args[1:])
	case "facts":
		err = cmdFacts(ctx, args[1:], in, out)
	case "sbom":
		err = cmdSBOM(ctx, args[1:], out)
	case "treedelta":
		err = cmdTreeDelta(ctx, args[1:], out)
	case "delta":
		err = cmdDelta(ctx, args[1:], in, out)
	case "review":
		err = cmdLangReview(ctx, args[1:], in, out)
	case "closure":
		err = cmdClosure(ctx, args[1:], out)
	case "cycles":
		err = cmdCycles(ctx, args[1:], out)
	case "paths":
		err = cmdPaths(ctx, args[1:], out)
	case "schema":
		err = cmdSchema(ctx, args[1:], out)
	case "rows":
		err = cmdRows(args[1:], out)
	case "keys":
		err = cmdKeys(args[1:], out)
	case "dialects":
		err = cmdDialects(args[1:], out)
	case "capabilities":
		err = cmdLangCapabilities(args[1:], out, errw)
	case "resources":
		err = cmdLangResources(ctx, args[1:], in, out)
	case "deps":
		err = cmdDeps(ctx, args[1:], out)
	case "rollup":
		err = cmdRollup(ctx, args[1:], out)
	case "pathfilters":
		err = cmdPathFilters(ctx, args[1:], out)
		if errors.Is(err, errPathFilterFindings) {
			return 1
		}
	case "boundaries":
		err = cmdBoundaries(ctx, args[1:], out, errw)
		if errors.Is(err, errBoundaryFindings) {
			return 1
		}
	case "contract":
		err = cmdContract(args[1:], out)
	case "catalog":
		err = cmdCatalog(args[1:], out)
	case "-h", "-help", "--help", "help":
		return cmdLangHelp(args[1:], out, errw)
	default:
		v, ok := verbs[args[0]]
		if !ok {
			fmt.Fprintln(errw, unknownCommand(args[0]))
			return 2
		}
		err = v.Run(ctx, args[1:], in, out, errw)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		// Every verb's error is printed here. A relative path in it is one the caller typed and stays as it is. An
		// absolute one is named from the working directory. A failed Getwd leaves only the file's own name.
		cwd, _ := os.Getwd()
		fmt.Fprintln(errw, "fathom-lang:", lang.PublicReadError(cwd, err))
		var ue usageError
		if errors.As(err, &ue) {
			return 2
		}
		return 1
	}
	return 0
}

// entry is one file's entry in the extract and resources output. Error is "" for
// a file that was read, and Result is null for one that was not.
type entry[T any] = supervise.Entry[T]

// fileResult is an entry of extract's output.
type fileResult = entry[*lang.Result]

// cmdExtract reads each named file and prints its result as JSON, in a
// supervised child unless -in-process says otherwise.
func cmdExtract(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the PATH arguments are relative to")
	siblings := fs.String("siblings", "", "file listing sibling paths, one per line ('-' reads standard input)")
	walk := fs.Bool("walk", false, "use every file under -root as the sibling list")
	cache := fs.String("cache", "", "directory for wazero's compilation cache (off by default)")
	results := fs.String("result-cache", treeResultCache(ctx), "directory that keeps each file's result for the next run (provisional, off by default)")
	pack := fs.String("pack", "", "directory of a dialect pack to add")
	deadline := fs.Duration("deadline", lang.DefaultReadDeadline, "the time one file's read may take; it may only be lowered")
	moduleSize := moduleFlag(fs)
	maxMemory := fs.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := fs.Bool("in-process", false, "read in this process, with no supervised child")
	rows := fs.Bool("rows", false, "print JSON Lines rows (provisional) in place of the nested document")
	validateArchive := fs.String("validate-archive", "", "check a completed archive JSON Lines stream (use - for stdin)")
	var archive archiveFlags
	fs.Var(&archive.tars, "archive", "read a tarball in place of PATHs, as TAR or NAME=TAR; repeatable (provisional)")
	fs.StringVar(&archive.out, "out", "", "with -archive: write to this file, and resume what an earlier run left there")
	fs.IntVar(&archive.shards, "shards", defaultShards, "with -archive: how many supervised children read at once")
	fs.StringVar(&archive.maxTree, "max-tree-bytes", defaultMaxTreeBytes, "with -archive: the most file bytes one tarball may hold")
	archiveChild := fs.Bool("archive-child", false, "with -supervised-child: read files sent by -archive (internal)")
	gitDir := fs.String("git", "", "repository to read the PATH arguments from, at -rev (provisional)")
	rev := fs.String("rev", "", "revision of -git: HEAD, a ref name or a full object id")
	child := fs.Bool("supervised-child", false, "run as the supervised child: read the batch from standard input (internal)")
	sent := fs.Bool(sentFlag, false, "with -supervised-child: the parent sends each source (internal)")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if given["validate-archive"] {
		if *validateArchive == "" || fs.NFlag() != 1 || fs.NArg() != 0 {
			return usageError{errors.New("extract -validate-archive takes just one FILE or - for stdin")}
		}
		return checkArchiveStream(*validateArchive, in, out)
	}
	if *deadline <= 0 || *deadline > lang.DefaultReadDeadline {
		return usageError{fmt.Errorf("-deadline %v must be above 0 and at most %v", *deadline, lang.DefaultReadDeadline)}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	ctx, err = configureModule(ctx, fs, *moduleSize, memory, *deadline)
	if err != nil {
		return err
	}
	cfg := readConfig{pack: *pack, deadline: *deadline, results: *results}
	if (*gitDir == "") != (*rev == "") {
		return usageError{errors.New("-git and -rev are given together")}
	}
	var rooted bool
	fs.Visit(func(f *flag.Flag) { rooted = rooted || f.Name == "root" })
	if *gitDir != "" && !*child && (rooted || *rows) {
		return usageError{errors.New("-git reads no -root and prints no -rows")}
	}
	if *child {
		if *cache != "" {
			if err := lang.EnableCompilationCache(*cache); err != nil {
				return err
			}
		}
		if *archiveChild {
			return runArchiveChild(ctx, cfg, memory, in, unredacted(out))
		}
		cfg.git, cfg.rev = *gitDir, *rev
		return runChild(ctx, cfg, *root, memory, *sent, in, unredacted(out))
	}
	if given["archive"] {
		for _, name := range []string{"root", "siblings", "walk", "rows", "in-process", "result-cache", "git", "rev"} {
			if given[name] {
				return usageError{fmt.Errorf("-%s does not apply with -archive", name)}
			}
		}
		if fs.NArg() != 0 {
			return usageError{errors.New("extract -archive takes no PATH")}
		}
		archive.cache, archive.memory = *cache, memory
		return extractArchive(ctx, cfg, archive, unredacted(out))
	}
	for _, name := range []string{"out", "shards", "max-tree-bytes"} {
		if given[name] {
			return usageError{fmt.Errorf("-%s needs -archive", name)}
		}
	}
	if fs.NArg() == 0 {
		return usageError{errors.New("extract needs at least one PATH")}
	}
	var source *extractTree
	if *gitDir != "" {
		tree, err := gittree.OpenGitTree(*gitDir, *rev, gittree.Limits{})
		if err != nil {
			return err
		}
		digest := gitDigest(ctx, tree)
		source = &digest
		// The child reads the tree by its id, so a ref that moves changes nothing.
		cfg.git, cfg.rev, cfg.tree = *gitDir, tree.TreeID(), tree
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	var stop context.CancelFunc
	if !*inProcess {
		ctx, stop = supervisedInterrupt(ctx)
		defer stop()
	}
	var readSiblings func() ([]string, error)
	switch {
	case *siblings != "":
		readSiblings = func() ([]string, error) { return readList(*siblings, in) }
	case *walk && cfg.tree != nil:
		readSiblings = func() ([]string, error) { return walkTree(cfg.tree) }
	case *walk:
		readSiblings = func() ([]string, error) {
			paths, err := walkRoot(*root)
			return paths, lang.PublicReadError(*root, err)
		}
	}
	var sibs []string
	if readSiblings != nil {
		if *inProcess {
			sibs, err = readSiblings()
		} else {
			sibs, err = readCommandInput(ctx, readSiblings)
		}
		if err != nil {
			return err
		}
	}
	var files []fileResult
	var unreadable bool
	if *inProcess {
		if *cache != "" {
			if err := lang.EnableCompilationCache(*cache); err != nil {
				return err
			}
		}
		files, unreadable, err = extractInProcess(ctx, cfg, rootAbs, sibs, fs.Args())
	} else {
		files, unreadable, err = extractSupervised(ctx, cfg, rootAbs, *cache, memory, sibs, fs.Args())
		stop()
	}
	if err != nil {
		return err
	}
	if *rows {
		if err := writeRows(out, files); err != nil {
			return err
		}
	} else if err := writeDocument(out, "extract", struct {
		SchemaVersion int          `json:"schema_version"`
		Tree          *extractTree `json:"tree,omitempty"`
		Files         []fileResult `json:"files"`
	}{SchemaVersion: schemaVersion, Tree: source, Files: files}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}

// readConfig is what builds the Reader a read runs in, in this process or the child.
type readConfig struct {
	pack     string
	deadline time.Duration
	results  string // -result-cache, "" when off
	segment  bool   // the window read also partitions the bytes it read
	yamlKeys bool   // the window read also reads the key paths of a plain YAML file
	// git and rev name the repository tree read in place of -root; tree is it,
	// once opened.
	git, rev string
	tree     *gittree.Tree
}

// reader is r, answering from the result cache when one is asked for. A build
// that names no released version has no identity, so its cache keeps nothing.
func (c readConfig) reader(r *lang.Reader) (fileReader, error) {
	if c.results == "" {
		return r, nil
	}
	cache, err := openFileCache(c.results)
	if err != nil {
		return nil, err
	}
	return cachedReader{cache, r}, nil
}

// fileReader reads one file: a Reader, or a Reader behind the result cache.
type fileReader interface {
	Extract(context.Context, lang.File) (lang.Result, error)
}

type cachedReader struct {
	cache  *lang.ResultCache
	reader *lang.Reader
}

func (c cachedReader) Extract(ctx context.Context, f lang.File) (lang.Result, error) {
	return c.cache.Extract(ctx, c.reader, f)
}

// derive is what a window read computes from a file's bytes besides its Result and line count.
func (c readConfig) derive(ctx context.Context) []func(string, []byte, *windowRead) {
	if c.yamlKeys {
		return []func(string, []byte, *windowRead){yamlKeysDerive(ctx)}
	}
	if !c.segment {
		return nil
	}
	return []func(string, []byte, *windowRead){func(path string, src []byte, w *windowRead) {
		s := view.SegmentFile(path, src, *w.Result)
		lex := view.ReadLexicalSpans(ctx, path, src, *w.Result)
		s.Lexical = &lex
		w.Segment = &s
	}}
}

func (c readConfig) options() []lang.Option {
	opts := packOptions(c.pack)
	return append(opts, lang.WithLimits(lang.Limits{ReadDeadline: c.deadline}))
}

// extractInProcess reads every path in this process.
func extractInProcess(ctx context.Context, cfg readConfig, rootAbs string, sibs, paths []string) ([]fileResult, bool, error) {
	r, err := lang.New(cfg.options()...)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()
	reader, err := cfg.reader(r)
	if err != nil {
		return nil, false, err
	}
	files := []fileResult{}
	unreadable := false
	for _, p := range paths {
		var fr fileResult
		var err error
		if cfg.tree != nil {
			fr, err = readGitOne(ctx, reader, cfg.tree, sibs, p)
		} else {
			fr, err = readOne(ctx, reader, rootAbs, sibs, p)
		}
		if err != nil {
			return nil, false, err
		}
		unreadable = unreadable || fr.Error != ""
		files = append(files, fr)
	}
	return files, unreadable, nil
}

// readOne reads one PATH. A file that cannot be read is a result of its own; the
// error returned is only for a cancelled run.
func readOne(ctx context.Context, r fileReader, rootAbs string, sibs []string, p string) (fileResult, error) {
	f, _, err := readOneSource(ctx, r, rootAbs, sibs, p)
	return f, err
}

// readSent is readOne for a source the parent read.
func readSent(ctx context.Context, r fileReader, rootAbs string, sibs []string, s sentSource) (fileResult, error) {
	f, _, err := readLoaded(ctx, r, rootAbs, sibs, s.Path, s.load)
	return f, err
}

// readOneSource is readOne and the bytes it read, so a second reading of the same
// file works from what the first one saw.
func readOneSource(ctx context.Context, r fileReader, rootAbs string, sibs []string, p string) (fileResult, []byte, error) {
	return readLoaded(ctx, r, rootAbs, sibs, p, os.ReadFile)
}

// readLoaded reads one PATH from the bytes load gives for it.
func readLoaded(ctx context.Context, r fileReader, rootAbs string, sibs []string, p string, load func(string) ([]byte, error)) (fileResult, []byte, error) {
	readPath, shown, classified := resolvePath(rootAbs, p)
	if beforeRead != nil {
		beforeRead(shown)
	}
	src, err := load(readPath)
	if err != nil {
		return fileResult{Path: shown, Error: publicRead(rootAbs, err)}, nil, nil
	}
	return extractSource(ctx, r, rootAbs, shown, classified, src, sibs)
}

// extractSource reads the bytes of one file. rootAbs is empty for bytes that are under no local directory.
func extractSource(ctx context.Context, r fileReader, rootAbs, shown, classified string, src []byte, sibs []string) (fileResult, []byte, error) {
	got, err := r.Extract(ctx, lang.File{Path: classified, Src: markless(classified, src), Siblings: sibs})
	if err != nil {
		if ctx.Err() != nil {
			return fileResult{}, nil, fmt.Errorf("%s: %w", shown, err) // the run was cancelled: stop
		}
		return fileResult{Path: shown, Error: lang.PublicReadError(rootAbs, err).Error()}, nil, nil
	}
	discloseJSONManifest(&got, src)
	discloseBazelFetches(shown, &got, src)
	discloseRegoTypes(&got, src)
	return fileResult{Path: shown, Result: &got}, src, nil
}

// markless drops the byte order mark of the files it breaks: Markdown, where it shows front matter as a
// heading, and package.json, which it refuses. Other files keep it, so their byte offsets count on disk.
func markless(name string, src []byte) []byte {
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".md" || ext == ".markdown" || ext == ".mdc" || filepath.Base(name) == "package.json" {
		return view.WithoutByteOrderMark(name, src)
	}
	return src
}

// beforeRead is a test seam, nil in the command: it runs in the process that reads, with the path about to be read,
// so a test can make the read fault for real (a fatal stack overflow, a hang, an allocation) in a child process.
var beforeRead func(path string)

// parseError turns a flag parsing failure into misuse; -h stays a help request.
func parseError(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{err}
}

// resolvePath maps a PATH argument to the file to read, the path the output
// shows and the path the library classifies by. A relative PATH is read under
// root and is its own classified path. An absolute PATH is read as given; the
// library sees it relative to root when it lies under root, and otherwise by
// its slash form, so a directory name such as .github/workflows still
// classifies.
func resolvePath(rootAbs, p string) (readPath, shown, classified string) {
	if !filepath.IsAbs(p) {
		rel := filepath.ToSlash(filepath.Clean(p))
		return filepath.Join(rootAbs, filepath.FromSlash(rel)), rel, rel
	}
	clean := filepath.Clean(p)
	if rel, err := filepath.Rel(rootAbs, clean); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return clean, filepath.ToSlash(rel), filepath.ToSlash(rel)
	}
	slash := filepath.ToSlash(clean)
	return clean, slash, slash
}

// cmdDialects prints every dialect with its measured level.
func cmdDialects(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("dialects", flag.ContinueOnError)
	pack := fs.String("pack", "", "directory of a dialect pack to add")
	fs.Bool("json", true, "print JSON, the only form")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if fs.NArg() != 0 {
		return usageError{fmt.Errorf("dialects takes no PATH, got %q", fs.Arg(0))}
	}
	r, err := lang.New(packOptions(*pack)...)
	if err != nil {
		return err
	}
	defer r.Close()
	cohorts, err := lang.LoadCohorts()
	if err != nil {
		return err
	}
	type dialect struct {
		lang.DialectInfo
		CohortState string        `json:"cohort_state"`
		Cohorts     []lang.Cohort `json:"cohorts,omitempty"`
	}
	dialects := []dialect{}
	for _, d := range r.Dialects() {
		dialects = append(dialects, dialect{d, lang.CohortState(cohorts[d.ID]), cohorts[d.ID]})
	}
	return writeDocument(out, "dialects", struct {
		SchemaVersion int       `json:"schema_version"`
		Dialects      []dialect `json:"dialects"`
	}{schemaVersion, dialects})
}

// packOptions is the option that adds the pack in dir, none for "".
func packOptions(dir string) []lang.Option {
	if dir == "" {
		return nil
	}
	return []lang.Option{lang.WithDialects(os.DirFS(dir))}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// readList reads a path list from a file or, for "-", standard input: one
// path per line, blank lines and surrounding space dropped, sorted.
func readList(name string, in io.Reader) ([]string, error) {
	var b []byte
	var err error
	if name == "-" {
		b, err = io.ReadAll(in)
	} else {
		b, err = os.ReadFile(name)
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, filepath.ToSlash(l))
		}
	}
	sort.Strings(out)
	return out, nil
}

// walkRoot lists every regular file under root, relative and slash-separated,
// skipping .git, in sorted order, to at most maxWalk files.
func walkRoot(root string) ([]string, error) {
	// The file reader follows the directory the caller named. WalkDir
	// would Lstat a final symlink and silently return no siblings. Open
	// the root first, then walk relative names without following links
	// inside it. Never print the target of a root alias.
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	// The root entry in dir.FS() is always ".". Apply the walk's
	// .git exclusion to both the requested name and its target.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("-walk: cannot resolve root %q", root)
	}
	if filepath.Base(root) == ".git" || filepath.Base(resolved) == ".git" {
		return nil, nil
	}
	var out []string
	err = fs.WalkDir(dir.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if len(out) >= maxWalk {
			return fmt.Errorf("-walk: more than %d files under %s; give -siblings instead", maxWalk, root)
		}
		out = append(out, p)
		return nil
	})
	sort.Strings(out)
	return out, err
}
