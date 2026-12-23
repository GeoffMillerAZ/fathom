#!/usr/bin/env python3
"""Seeded Rust syntax replay: rustc's parser judges `fathom-lang check`.

usage: replay.py SUBJECTS_DIR FATHOM_LANG_BIN OUT_DIR

SUBJECTS_DIR holds the pinned checkouts named in PINS. Nothing is built or run
from them: rustc parses one file (`-Z parse-crate-root-only` loads no module).
"""
import hashlib, json, os, random, re, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

PINS = {
    "clap": ("clap-rs/clap", "275db34ea9ac56b0f07bba784ab77a535bb492cc"),
    "crossbeam": ("crossbeam-rs/crossbeam", "2a23da62714c3cc5a068941ca6cf7e5a73a1d03b"),
    "regex": ("rust-lang/regex", "fde4946d4a3cb367338a21493ec91ec7106a12b4"),
    "ripgrep": ("BurntSushi/ripgrep", "496a9db8afade4e21334133af92fabff15f7cf4e"),
    "serde": ("serde-rs/serde", "0233d417233589e5429d6235cacdb93d738d543a"),
    "tokio": ("tokio-rs/tokio", "dd77de25ced8055364479293555b3f9d306463b9"),
}
PER_SUBJECT = 60
SITES = 2
SEED = "lx-3r"
CLASSES = ("delete_closer", "truncate", "stray", "double_operator")


def edition(root, path):
    d = os.path.dirname(path)
    while True:
        manifest = os.path.join(d, "Cargo.toml")
        if os.path.exists(manifest):
            text = open(manifest, encoding="utf-8").read()
            found = re.search(r'^edition\s*=\s*"(\d{4})"', text, re.M)
            if found:
                return found.group(1)
            if re.search(r"^edition(\.workspace|\s*=\s*\{)", text, re.M):
                text = open(os.path.join(root, "Cargo.toml"), encoding="utf-8").read()
                found = re.search(r'^edition\s*=\s*"(\d{4})"', text, re.M)
                return found.group(1) if found else "2021"
            if "[package]" in text:
                return "2015"
        if os.path.realpath(d) == os.path.realpath(root):
            return "2021"
        d = os.path.dirname(d)


def code_positions(src):
    """Byte offsets outside comments and string or char literals (approximate:
    the judge decides what every mutant is, so a miss costs only a site)."""
    skip = re.compile(rb'//[^\n]*|/\*.*?\*/|b?r(#*)".*?"\1|b?"(?:\\.|[^"\\])*"|b?\'(?:\\.[^\']*|[^\'\\\n])\'', re.S)
    covered = bytearray(len(src))
    for m in skip.finditer(src):
        covered[m.start():m.end()] = b"\1" * (m.end() - m.start())
    return covered


def mutants(src, key):
    covered = code_positions(src)

    def spots(pattern):
        return [m for m in re.finditer(pattern, src) if not covered[m.start()]]

    for name in CLASSES:
        rng = random.Random(f"{SEED}:{key}:{name}")
        if name == "delete_closer":
            found = spots(rb"[)\]}]")
            make = lambda m: src[: m.start()] + src[m.end():]
        elif name == "truncate":
            found = spots(rb"[A-Za-z_]{2,}")
            make = lambda m: src[: m.start() + 1]
        elif name == "stray":
            found = spots(rb"[ \n]")
            make = lambda m: src[: m.end()] + rng.choice([b")", b"]", b"}", b"=", b";", b",", b"@", b"let ", b"."]) + src[m.end():]
        else:
            found = spots(rb"->|=>|::|&&|\|\||==|!=|<=|>=|\+=|-=|[=+*/%,:]")
            make = lambda m: src[: m.end()] + b" " + m.group() + src[m.end():]
        picked = rng.sample(found, min(SITES, len(found)))
        for site in range(SITES):
            yield name, site, make(picked[site]) if site < len(picked) else None


def rustc(path, year):
    run = subprocess.run(
        ["rustc", "-Z", "parse-crate-root-only", "--edition", year, "--error-format", "short", "--crate-name", "p", path],
        capture_output=True, timeout=60, env={**os.environ, "RUSTC_BOOTSTRAP": "1"}, cwd=os.path.dirname(path))
    if run.returncode == 0:
        return "a"
    return "r" if run.returncode == 1 else "u"


def main():
    subjects, binary, out = sys.argv[1:4]
    work = tempfile.mkdtemp(prefix="lx3r-")
    cases = []
    for name in sorted(PINS):
        root = os.path.join(subjects, name)
        head = subprocess.check_output(["git", "-C", root, "rev-parse", "HEAD"], text=True).strip()
        if head != PINS[name][1]:
            sys.exit(f"{name}: HEAD {head} is not the pin")
        files = subprocess.check_output(["git", "-C", root, "ls-files", "-z", "*.rs"]).decode().split("\0")
        files = [f for f in files if f and os.path.isfile(os.path.join(root, f))
                 and not os.path.islink(os.path.join(root, f))]
        files.sort(key=lambda f: hashlib.sha256(f"{SEED}:{name}:{f}".encode()).hexdigest())
        for rel in sorted(files[:PER_SUBJECT]):
            path = os.path.join(root, rel)
            src = open(path, "rb").read()
            year = edition(root, path)
            key = f"{name}/{rel}"
            cases.append((key, "original", 0, "o", year, src))
            cases += [(key, mutation, site, "m", year, data) for mutation, site, data in mutants(src, key)]
    live = []
    for i, case in enumerate(cases):
        if case[5] is None:
            continue
        rel = f"c{i}/case.rs"
        os.makedirs(os.path.join(work, f"c{i}"))
        open(os.path.join(work, rel), "wb").write(case[5])
        live.append((i, rel, case[4]))
    with ThreadPoolExecutor(os.cpu_count()) as pool:
        native = dict(zip((i for i, _, _ in live),
                          pool.map(lambda c: rustc(os.path.join(work, c[1]), c[2]), live)))
    raw = {}
    for start in range(0, len(live), 200):
        chunk = live[start:start + 200]
        run = subprocess.run([binary, "check", "-root", work] + [c[1] for c in chunk], capture_output=True)
        for (i, _, _), row in zip(chunk, json.loads(run.stdout)["files"]):
            if row["dialect"] != "rust" or not row["checked"]:
                raw[i] = "u"
            elif row["syntax_error_count"] > 0:
                raw[i] = "d"
            else:
                raw[i] = "u" if row["incomplete"] else "c"
    batch, ledger = [], []
    for i, (key, mutation, site, kind, year, data) in enumerate(cases):
        code = "---" if data is None else kind + native[i] + raw[i]
        batch.append(code)
        ledger.append({"path": key, "mutation": mutation, "site": site, "edition": year, "case": code,
                       "sha256": None if data is None else hashlib.sha256(data).hexdigest()})
    shutil.rmtree(work)
    full = "".join(json.dumps(row, sort_keys=True) + "\n" for row in ledger).encode()
    open(os.path.join(out, "lx-3r-rust-check-ledger.jsonl"), "wb").write(full)
    digest = hashlib.sha256(full).hexdigest()
    receipt = (json.dumps({"aggregate_sha256": digest, "dialects": {"rust": ["".join(batch)]},
                           "schema_version": 1}, indent=2, sort_keys=True) + "\n").encode()
    open(os.path.join(out, "lx-3r-rust-check-cases.json"), "wb").write(receipt)
    n = {k: sum(1 for c in batch if c == k) for k in set(batch)}
    print("per-case", digest)
    print("count", hashlib.sha256(receipt).hexdigest())
    print(sorted(n.items()))


if __name__ == "__main__":
    main()
