#!/usr/bin/env python3
"""Replay LX-3 syntax observations on the seeded ring 1 corpus."""

import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess

SEED = b"fathom LX-3 syntax check 2026-12-02 v1"
DIALECTS = {
    "go": (r"\.go$", "cmd/fathom-lang/testdata/golden/src/a.go", "a.go"),
    "java": (r"^guava/src/.*\.java$", "shapes.java", "shapes.java"),
    "c": (r"^src/.*\.c$", "shapes.c", "shapes.c"),
    "cpp": (r"^(src|test)/.*\.cc$", "shapes.cpp", "shapes.cpp"),
    "csharp": (r"^Src/Newtonsoft\.Json/.*\.cs$", "shapes.cs", "shapes.cs"),
    "python": (r"^fastapi/.*\.py$", "shapes.py", "shapes.py"),
    "javascript": (r"^lib/.*\.js$", "shapes.js", "shapes.js"),
    "typescript": (r"^src/.*\.ts$", "shapes.ts", "shapes.ts"),
    "rust": (r"^crates/.*/src/.*\.rs$", "shapes.rs", "shapes.rs"),
    "dockerfile": (r"/Dockerfile$", "minimal.dockerfile", "Dockerfile"),
    "docker-compose": (r"/compose\.yaml$", "basic.yaml", "compose.yaml"),
    "kubernetes": (r"^(?!_archived/).*deployment\.ya?ml$", "basic.yaml", "app.yaml"),
    "helm": (r"^bitnami/[^/]+/Chart\.yaml$", "stack/Chart.yaml", "stack/Chart.yaml"),
    "kustomize": (r"(^|/)kustomization\.ya?ml$", "lx23-control/base/kustomization.yaml", "kustomization.yaml"),
    "terraform": (r"\.tf$", "basic.tf", "main.tf"),
    "cloudformation": (r"^[^./][^/]*/[^/]+\.ya?ml$", "basic.yaml", "stack.yaml"),
    "github-actions": (r"^ci/[^/]+\.ya?ml$", "workflow-basic.yml", ".github/workflows/build.yml"),
}
PINNED_SAMPLE = 256
WITHOUT_NATIVE = {"c", "cpp", "rust"}
EXPANDED_PATHS = {
    "java": r"(?:^|/)src/.*\.java$",
    "csharp": r"(?i)\.cs$",
    "python": r"^(fastapi|docs_src|src/flask)/.*\.py$",
    "javascript": r"^(lib|src)/.*\.js$",
    "typescript": r"(?:^|/)src/.*\.ts$",
    "dockerfile": r"(?:^|/)Dockerfile$",
    "docker-compose": r"(?:^|/)(?:docker-)?compose\.ya?ml$",
    "kubernetes": r"\.ya?ml$",
    "helm": r"(?:^|/)Chart\.yaml$",
    "cloudformation": r"\.ya?ml$",
    "github-actions": r"^(?:ci|\.github/workflows)/[^/]+\.ya?ml$",
}

TEMPLATES = (
    ("stack/templates/service.yaml", "stack/templates/service.yaml", ["stack/Chart.yaml"]),
)
OPERATIONS = (
    ("delete-delimiter", rb'[\])}"\x27]', lambda m: b""),
    ("truncate-token", rb"[A-Za-z_][A-Za-z_0-9]{3,}", lambda m: m[0][:len(m[0]) // 2]),
    ("insert-stray", rb"[^\n]+", lambda m: b"@@ " + m[0]),
    ("duplicate-operator", rb"[=+*:/&|!<>%-]", lambda m: m[0] * 2),
)


def order(value, seed=SEED):
    return hashlib.sha256(seed + b"\0" + value.encode()).digest()


def ranked_sources(dialect, rows, identity, seed=SEED):
    return sorted(rows, key=lambda row: order("/".join((dialect, *identity(row))), seed))


def git(directory, *args):
    return subprocess.check_output(["git", "-C", directory, *args])


def scoped_paths(paths, pin, clone, scratch):
    subpath = pin.get("subpath")
    if subpath:
        paths = [p for p in paths if PurePosixPath(p).is_relative_to(PurePosixPath(subpath))]
    patterns = pin.get("sparse")
    if not patterns:
        return paths
    rules = (scratch / f'{pin["directory"]}.sparse').resolve()
    rules.write_text("\n".join(patterns) + "\n")
    inputs = b"".join(p.encode() + b"\0" for p in paths)
    result = invoke(["git", "-C", clone, "sparse-checkout", "check-rules", "-z",
                     "--no-cone", "--rules-file", rules], inputs)
    return [p.decode() for p in result.split(b"\0") if p]


def prefetch(clone, pin, paths):
    if paths:
        requested = "\0".join(paths).encode() + b"\0"
        subprocess.run(["git", "-C", clone, "--literal-pathspecs", "checkout", "-q", pin,
                        "--pathspec-from-file=-", "--pathspec-file-nul"], input=requested,
                       check=True, capture_output=True, timeout=900)


def entries(repo, clones, dialect, max_pinned, scratch):
    pattern, original, logical = DIALECTS[dialect]
    pins = [item for item in json.loads((clones / "subjects.json").read_text()) if item["dialect"] == dialect]
    if not pins:
        raise ValueError(f"{dialect}: no pinned source tree")
    fixture_dir = repo / "internal/extractor/dialects" / dialect / "testdata"
    fixture = (repo if original.startswith("cmd/") else fixture_dir) / original
    yield "golden", str(fixture.relative_to(repo)), logical, [], fixture.read_bytes(), None
    nominated = []
    first_paths = []
    for i, pin in enumerate(pins):
        clone = clones / pin["directory"]
        if git(clone, "rev-parse", "refs/heads/corpus").decode().strip() != pin["sha"]:
            raise ValueError(f"{dialect}: checkout does not match the corpus pin")
        tree = git(clone, "ls-tree", "-r", "-z", pin["sha"]).split(b"\0")
        paths = [entry.split(b"\t", 1)[1].decode() for entry in tree
                 if entry.startswith((b"100644 ", b"100755 "))]
        paths = scoped_paths(paths, pin, clone, scratch)
        if i == 0:
            first_paths = paths
        use_pattern = EXPANDED_PATHS.get(dialect, pattern)
        for path in paths:
            if re.search(use_pattern, path) and not any(p in ("vendor", "node_modules") for p in PurePosixPath(path).parts):
                nominated.append((pin["directory"], pin["sha"], path))
    # Keep the original four fixed-rank controls in the enlarged sample.
    first = pins[0]
    original_paths = [p for p in first_paths if re.search(pattern, p)]
    controls = [(first["directory"], first["sha"], p)
                for p in sorted(original_paths, key=lambda p: order(dialect + "/" + p))[:4]]
    pool = [p for p in ranked_sources(dialect, nominated, lambda p: p) if p not in controls]
    count = 4 if dialect in WITHOUT_NATIVE else max_pinned
    selected = (controls + pool)[:count]
    for pin in pins:
        clone = clones / pin["directory"]
        authored = [p for directory, _, p in selected if directory == pin["directory"]]
        prefetch(clone, pin["sha"], authored)
    for directory, pin, authored in selected:
        clone = clones / directory
        path = ".github/workflows/" + PurePosixPath(authored).name if dialect == "github-actions" else authored
        yield pin, authored, path, [], git(clone, "show", f"{pin}:{authored}"), clone
    if dialect == "helm":
        for original, logical, siblings in TEMPLATES:
            fixture = fixture_dir / original
            yield "golden", str(fixture.relative_to(repo)), logical, siblings, fixture.read_bytes(), None
        templates = [p for p in first_paths if re.search(r"^bitnami/[^/]+/templates/[^/]+\.yaml$", p)]
        clone = clones / first["directory"]
        for authored in sorted(templates, key=lambda p: order(dialect + "/" + p))[:2]:
            siblings = [str(PurePosixPath(authored).parents[1] / "Chart.yaml")]
            yield first["sha"], authored, authored, siblings, git(clone, "show", f"{first['sha']}:{authored}"), clone


def javascript_mode(path, package_bytes):
    authored = PurePosixPath(path)
    if authored.suffix in (".cjs", ".mjs"):
        return {".cjs": "commonjs", ".mjs": "module"}[authored.suffix]
    for parent in authored.parents:
        raw = package_bytes((parent / "package.json").as_posix())
        if raw is not None:
            hint = json.loads(raw).get("type")
            return hint if hint in ("commonjs", "module") else "auto"
    return "auto"


def pinned_file(clone, pin, path):
    if not git(clone, "ls-tree", pin, "--", path):
        return None
    return git(clone, "show", f"{pin}:{path}")

def variants(source, identity, trials, seed=SEED):
    yield "original", source, True
    for name, pattern, replacement in OPERATIONS:
        matches = list(re.finditer(pattern, source))
        if not matches:
            yield name, None, False
            continue
        choice = int.from_bytes(order(identity + "/" + name, seed), "big") % len(matches)
        spread = 1 + int.from_bytes(order(identity + "/" + name + "/second", seed), "big") % max(1, len(matches) - 1)
        for i in range(min(trials, len(matches))):
            match = matches[(choice + i * spread) % len(matches)]
            after = source[match.end():] if name != "truncate-token" else b""
            label = name if i == 0 else f"{name}-{i+1}"
            yield label, source[:match.start()] + replacement(match) + after, True


def invoke(args, data=None, timeout=180):
    return subprocess.run(args, input=data, check=True, capture_output=True, timeout=timeout).stdout


class NativeOperationalError(RuntimeError):
    """The native tool did not return an accountable parse verdict."""


NATIVE_REJECTION = {
    "javascript": re.compile(rb"(?m)^SyntaxError: "),
    "terraform": re.compile(rb"(?m)^[ \t]+on <stdin> line \d+(?:[:,])"),
    "docker-compose": re.compile(
        rb"(?m)^(?:failed to parse -: yaml: |yaml: (?:line |unmarshal errors:)|"
        rb"(?:services|volumes|networks|configs|secrets|top-level object|services\.[^ :]+) "
        rb"(?:must be |is invalid)|validating .*: .* (?:must be|is required|not allowed)|"
        rb"service volume services\..* is missing a mount target$|invalid spec: .*: empty section between colons$)"),
    "kubernetes": re.compile(
        rb'(?m)^error: (?:error parsing STDIN: (?:error converting YAML to JSON: |invalid Yaml document separator: )|'
        rb'unable to decode "STDIN": (?:Object \x27(?:Kind|apiVersion)\x27 is missing|'
        rb'json: cannot unmarshal)|unable to recognize "STDIN": no matches for kind)'),
    "kustomize": re.compile(
        rb"(?m)^Error: (?:MalformedYAMLError: |yaml: |wrong node kind: expected MappingNode but got )"),
    "helm": re.compile(
        rb"(?m)^Error: (?:cannot load Chart\.yaml: (?:error converting YAML to JSON: |"
        rb"error unmarshaling JSON: |yaml: )|validation: chart\.metadata\.)"),
}

NATIVE_EXECUTABLE = {
    "node": "javascript", "tofu": "terraform", "docker-compose": "docker-compose",
    "kubectl": "kubernetes", "helm": "helm",
}


def read_acceptance(cmd, content=None, *, dialect=None):
    # The native tools parse source or local metadata. No cluster, remote
    # Compose include, registry, or Helm dependency is available to them.
    env = dict(os.environ, KUBECONFIG="/dev/null", DOCKER_HOST="unix:///dev/null",
               HTTP_PROXY="http://127.0.0.1:1", HTTPS_PROXY="http://127.0.0.1:1",
               ALL_PROXY="http://127.0.0.1:1", NO_PROXY="")
    result = subprocess.run(cmd, input=content, env=env, capture_output=True, timeout=30)
    if result.returncode == 0:
        return True
    tool = Path(cmd[0]).name
    diagnostic = NATIVE_REJECTION.get(dialect or NATIVE_EXECUTABLE.get(tool))
    if result.returncode in (1, 2) and diagnostic and diagnostic.search(result.stderr):
        return False
    raise NativeOperationalError(f"{tool} exit {result.returncode} did not identify a parse rejection")



def frozen_key(case):
    """The full case identity. Dialect is part of it: two dialects may share the rest."""
    return (case["dialect"], case["origin"], case["source_path"], case["path"], case["mutation"])


def freeze_dockerfile_grades(frozen_cases):
    """Index the native grades of a published receipt by case identity (Go grades with the door).

    F160-R3(N): the BuildKit adapter is not part of this replay. The Dockerfile
    cell keeps the native grades the earlier delivery published, and a replay
    copies them. It never regrades them with a live tool."""
    grades = {}
    for case in frozen_cases:
        if case["dialect"] != "go" and "sha256" in case:
            key = frozen_key(case)
            if key in grades:
                raise ValueError(f"duplicate frozen grade identity: {'/'.join(key)}")
            grades[key] = dict(sha256=case["sha256"], native=case["door"]["native"],
                               native_problem=case.get("native_problem"))
    return grades


def frozen_dockerfile_grade(case, frozen):
    entry = frozen.get(frozen_key(case))
    if entry is None or entry["sha256"] != case.get("sha256"):
        raise ValueError(f"frozen {case['dialect']} grade is missing or its input changed: {case['path']} {case['mutation']}")
    if entry["native_problem"]:
        case["native_problem"] = entry["native_problem"]
    case["native_source"] = "frozen"  # the receipt records which grades were copied, not measured
    return entry["native"]


# The tool flags a dialect's live grading takes. A flag given for a dialect whose
# grades are copied would be ignored, so the replay refuses the pair.
TOOL_FLAGS = {
    "terraform": ("tofu",), "javascript": ("js_node",), "docker-compose": ("compose",), "kubernetes": ("kubectl",),
    "helm": ("helm",), "kustomize": ("kustomize",), "cloudformation": ("cfn_python",), "github-actions": ("actions",),
    "java": ("java", "javaparser"), "csharp": ("roslyn", "dotnet"), "typescript": ("typescript",), "python": ("python",),
}


def require_frozen_dockerfile(dialects, frozen, frozen_dialects=(), tools=None):
    """A replay that copies grades fails loudly without the frozen receipt, rather
    than leaving those cases silently ungraded, and refuses a tool flag for a
    dialect whose grades are copied."""
    if "dockerfile" in dialects and not frozen:
        raise ValueError("a replay that includes dockerfile needs --frozen-dockerfile")
    if frozen_dialects and not frozen:
        raise ValueError("--frozen-dialect needs --frozen-dockerfile")
    for dialect in frozen_dialects:
        for flag in TOOL_FLAGS.get(dialect, ()):
            if getattr(tools, flag, None):
                raise ValueError(f"--{flag.replace('_', '-')} is ignored: {dialect} grades are copied by --frozen-dialect")


# Binaries a batch adapter runs besides its own tool flag. They are given by flag and
# invoked by that path, so the replay never takes a tool from PATH for a graded dialect.
NEEDS_BINARY = {"typescript": ("js_node",), "github-actions": ("js_node",)}
BINARY_FLAGS = ("js_node", "dotnet")


def require_tools(dialects, frozen_dialects, args, check_files=True):
    """Every graded dialect of this replay has the binaries it needs, given by flag.

    A missing flag is an error, never a dialect left ungraded. node and dotnet
    must be paths (absolute), so a bare name cannot resolve through PATH."""
    needed = set()
    for dialect in dialects:
        if dialect in frozen_dialects or dialect in WITHOUT_NATIVE or dialect == "go":
            continue
        for flag in (*TOOL_FLAGS.get(dialect, ()), *NEEDS_BINARY.get(dialect, ())):
            if not getattr(args, flag, None):
                raise ValueError(f"{dialect} is graded and needs --{flag.replace('_', '-')}")
            needed.add(flag)
    for flag in BINARY_FLAGS:
        value = getattr(args, flag, None)
        if flag not in needed and not value:
            continue
        if not os.path.isabs(value):
            raise ValueError(f"--{flag.replace('_', '-')} must be an absolute path, not a name looked up on PATH: {value}")
        if check_files and not (os.path.isfile(value) and os.access(value, os.X_OK)):
            raise ValueError(f"--{flag.replace('_', '-')} is not an executable file: {value}")


def batch_commands(args):
    """The batch adapters' commands. node and dotnet are the binaries given by flag."""
    here = Path(__file__)
    node, dotnet = args.js_node, args.dotnet
    return {
        "github-actions": [node, str(here.with_name("workflow.mjs")), args.actions] if node and args.actions else None,
        "java": [args.java, "-cp", args.javaparser, str(here.with_name("NativeJava.java"))]
                if args.java and args.javaparser else None,
        "csharp": [dotnet, args.roslyn] if dotnet and args.roslyn else None,
        "python": [args.python, str(here.with_name("native-python.py")), "python"] if args.python else None,
        "cloudformation": [args.cfn_python, str(here.with_name("native-python.py")), "cloudformation"]
                          if args.cfn_python else None,
        "typescript": [node, str(here.with_name("native-ts.mjs")), args.typescript] if node and args.typescript else None,
    }


def native_check(case, file, args):
    dialect = case["dialect"]
    if dialect in getattr(args, "frozen_dialects", {"dockerfile"}):
        frozen = getattr(args, "frozen_dockerfile", None)
        if not frozen:
            raise ValueError(f"{dialect} grades are copied and there is no --frozen-dockerfile")
        return frozen_dockerfile_grade(case, frozen)
    content = file.read_bytes()
    if dialect == "terraform" and args.tofu:
        return read_acceptance([args.tofu, "fmt", "-no-color", "-write=false", "-list=false", "-"], content, dialect=dialect)
    if dialect == "javascript" and args.js_node:
        mode = case["javascript_mode"]
        if mode == "auto":
            auto = args.scratch / "javascript-auto"
            authored = auto / file.name
            authored.write_bytes(content)
            return read_acceptance([args.js_node, "--check", str(authored)], dialect=dialect)
        return read_acceptance([args.js_node, "--check", f"--input-type={mode}", "-"], content, dialect=dialect)
    if dialect == "docker-compose" and args.compose:
        return read_acceptance([args.compose, "--env-file", "/dev/null", "--project-directory",
            str(args.scratch), "--project-name", "syntax-check", "--profile", "*", "-f", "-", "config",
            "--no-interpolate", "--no-env-resolution", "--no-path-resolution", "--no-consistency",
            "--no-normalize", "--format", "json"], content, dialect=dialect)
    if dialect == "kubernetes" and args.kubectl:
        return read_acceptance([args.kubectl, "annotate", "--local", "--dry-run=client", "-o", "json",
                                "-f", "-", "check.example.com/probe=1"], content, dialect=dialect)
    if dialect == "kustomize" and args.kustomize:
        return read_acceptance([args.kustomize, "cfg", "grep", "kind=Kustomization", "--annotate=false"], content, dialect=dialect)
    if dialect == "helm" and args.helm and PurePosixPath(case["path"]).name == "Chart.yaml":
        chart = file.parent / file.stem
        chart.mkdir(exist_ok=True)
        (chart / "Chart.yaml").write_bytes(content)
        return read_acceptance([args.helm, "show", "chart", str(chart)], dialect=dialect)
    return None


def decode_batch_reply(reply, expected):
    graded = json.loads(reply)
    if (not isinstance(graded, list) or len(graded) != expected
            or any(type(value) is not bool and value is not None for value in graded)):
        raise ValueError("invalid native batch reply: expected one boolean or null per case")
    return graded


def grade_batch(cases, command):
    if not cases or not command:
        return
    for offset in range(0, len(cases), 96):
        chunk = cases[offset:offset+96]
        files = [str(c["scratch_file"]) for c in chunk]
        reply = invoke([*command, *files])  # a tool that fails stops the replay
        try:
            graded = decode_batch_reply(reply, len(chunk))
        except Exception as failure:  # whatever the decoder raises, a recursion limit included
            # A reply that cannot be decoded names no grade for any case in the
            # chunk. Record each as ungraded with the reason and keep going.
            for case in chunk:
                case["door"]["native"] = None
                case["native_problem"] = f"native batch reply could not be decoded: {type(failure).__name__}"
            continue
        for case, accepted in zip(chunk, graded, strict=True):
            case["door"]["native"] = accepted


def tally(cases, dialects):
    for dialect in dialects:
        group = [case for case in cases if case["dialect"] == dialect]
        accepted = false_alarms = rejected = reported = uncovered = 0
        accepted_mutant_errors = rejected_originals = unavailable = 0
        for case in group:
            if "unavailable" in case:
                unavailable += 1
                continue
            observation = case.get("door", {})
            graded = observation.get("native")
            observed = observation.get("dialect") == dialect and observation.get("observed", False)
            if graded is None or not observed:
                uncovered += 1
            detected = observed and observation["count"] > 0
            if case["mutation"] == "original":
                if graded is True:
                    accepted += 1
                    false_alarms += detected
                if graded is False:
                    rejected_originals += 1
            elif graded is True:
                accepted_mutant_errors += detected
            elif graded is False:
                rejected += 1
                reported += detected
        yield dialect, dict(cases=len(group), accepted=accepted, false_alarms=false_alarms,
                            accepted_mutant_errors=accepted_mutant_errors,
                            rejected=rejected, reported=reported, uncovered=uncovered,
                            rejected_originals=rejected_originals, inapplicable=unavailable)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", type=Path, required=True)
    parser.add_argument("--pins", type=Path, required=True)
    parser.add_argument("--scratch", type=Path, required=True)
    parser.add_argument("--door", required=True)
    parser.add_argument("--frozen-dockerfile", type=Path,
                        help="published cases.json whose Dockerfile native grades are copied, never regraded")
    parser.add_argument("--frozen-sha256",
                        help="SHA-256 of the --frozen-dockerfile file, which the reading publishes; a different file stops the replay")
    parser.add_argument("--frozen-dialect", action="append", default=[],
                        choices=[d for d in DIALECTS if d not in ("dockerfile", "go")],
                        help="also copy this dialect's native grades from --frozen-dockerfile's cases.json, "
                             "for a host that lacks its pinned tool; the reading says which dialects were copied")
    parser.add_argument("--tofu")
    parser.add_argument("--actions")
    parser.add_argument("--compose")
    parser.add_argument("--kubectl")
    parser.add_argument("--helm")
    parser.add_argument("--kustomize")
    parser.add_argument("--python")
    parser.add_argument("--cfn-python")
    parser.add_argument("--java")
    parser.add_argument("--javaparser")
    parser.add_argument("--roslyn")
    parser.add_argument("--js-node", help="absolute path of the pinned node, used for javascript, typescript and github-actions")
    parser.add_argument("--dotnet", help="absolute path of the pinned dotnet, used for csharp")
    parser.add_argument("--typescript")
    parser.add_argument("--workers", type=int, choices=(1, 4), default=4)
    parser.add_argument("--max-pinned", type=int, default=PINNED_SAMPLE)
    parser.add_argument("--dialect", action="append", choices=DIALECTS,
                        help="limit this replay to these dialects, in corpus order")
    args = parser.parse_args()
    if args.frozen_dockerfile:
        frozen_bytes = args.frozen_dockerfile.read_bytes()
        if hashlib.sha256(frozen_bytes).hexdigest() != args.frozen_sha256:
            raise ValueError("--frozen-dockerfile does not match --frozen-sha256")
        args.frozen_dockerfile = freeze_dockerfile_grades(json.loads(frozen_bytes))
    dialects = [d for d in DIALECTS if not args.dialect or d in args.dialect]
    args.frozen_dialects = {"dockerfile", *args.frozen_dialect}
    require_frozen_dockerfile(dialects, args.frozen_dockerfile, args.frozen_dialect, args)
    require_tools(dialects, args.frozen_dialects, args)
    args.scratch.mkdir(parents=True, exist_ok=True)
    auto = args.scratch / "javascript-auto"
    auto.mkdir(exist_ok=True)
    (auto / "package.json").write_text("{}\n")

    batch = batch_commands(args)
    batch = {d: command for d, command in batch.items() if d not in args.frozen_dialects}
    cases = []
    for dialect in dialects:
        group, requests = [], []
        for origin, authored, path, siblings, source, clone in entries(args.repo, args.pins, dialect, args.max_pinned, args.scratch):
            mode = None
            if dialect == "javascript":
                def package_bytes(name):
                    if clone is not None:
                        return pinned_file(clone, origin, name)
                    package = args.repo / name
                    return package.read_bytes() if package.is_file() else None
                mode = javascript_mode(authored, package_bytes)
            trials = 1 if dialect in WITHOUT_NATIVE else 2
            for mutation, content, applies in variants(source, f"{dialect}/{origin}/{authored}", trials):
                case = dict(dialect=dialect, origin=origin, source_path=authored, path=path, mutation=mutation)
                group.append(case)
                if mode is not None:
                    case["javascript_mode"] = mode
                if not applies:
                    case["unavailable"] = "no site for this mutation"
                    continue
                case["sha256"] = hashlib.sha256(content).hexdigest()
                oracle = "go" if dialect == "go" else ""
                request = dict(Path=path, Oracle=oracle, Source=base64.b64encode(content).decode(), Siblings=siblings)
                requests.append((case, request))
        observations = json.loads(invoke([args.door], json.dumps([r for _, r in requests]).encode(), timeout=2400))
        def grade(pair):
            i, ((case, request), observed) = pair
            content = base64.b64decode(request["Source"])
            file = args.scratch / f'{dialect}-{i:04d}-{PurePosixPath(case["path"]).name}'
            file.write_bytes(content)
            case["scratch_file"] = file
            if dialect not in batch and observed["native"] is None:
                try:
                    observed["native"] = native_check(case, file, args)
                except NativeOperationalError as failure:
                    case["native_problem"] = str(failure)
            observed.pop("positions", None)  # The published count receipt predates the position probe.
            case["door"] = observed
        with ThreadPoolExecutor(max_workers=args.workers) as workers:
            list(workers.map(grade, enumerate(zip(requests, observations, strict=True))))
        grade_batch([case for case in group if "scratch_file" in case], batch.get(dialect))
        for case in group:
            case.pop("scratch_file", None)
        (args.scratch / f"{dialect}-cases.json").write_text(json.dumps(group, indent=2) + "\n")
        cases.extend(group)
        with (args.scratch / "progress.log").open("a") as progress:
            progress.write(f"{dialect} {len(group)} cases\n")
    (args.scratch / "cases.json").write_text(json.dumps(cases, indent=2) + "\n")
    print(json.dumps(dict(tally(cases, dialects)), indent=2))


if __name__ == "__main__":
    main()
