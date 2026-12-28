#!/usr/bin/env python3
"""LP2-39 baseline throughput. It builds nothing: it takes the binary, the tree and the bombs.

measure.py BINARY TREE BOMBS STATE

BOMBS is the directory TestWriteParserBombs (cmd/fathom-lang) wrote. STATE keeps one JSON file per finished
case, so a second start goes on from there. TREE is a git checkout and is only read.
"""

import collections
import io
import json
import math
import os
import statistics
import subprocess
import sys
import tarfile
import time

SECONDS = 30
RUNS = 3
MAX_LOAD = 3.0
MAX_WAIT = 20 * 60
# Six methods serve offers, on one file and one name of the tree.
MIX = [
    ("outline", ["promql/engine.go"]),
    ("find", ["NewEngine"]),
    ("at", ["promql/engine.go:400"]),
    ("closure", ["promql/engine.go"]),
    ("deps", ["promql/engine.go"]),
    ("extract", ["promql/engine.go"]),
]


def wait_for_load():
    end = time.time() + MAX_WAIT
    while os.getloadavg()[0] >= MAX_LOAD:
        if time.time() > end:
            sys.exit("load did not drop under 3 in 20 minutes")
        time.sleep(10)
    return round(os.getloadavg()[0], 2)


class Server:
    def __init__(self, binary, tree):
        self.p = subprocess.Popen([binary, "serve", "-root", tree], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        self.n = 0
        self.send("describe", None)
        self.tree = self.receive()["result"]["tree"]

    def send(self, method, args):
        self.n += 1
        req = {"jsonrpc": "2.0", "id": self.n, "method": method}
        if args is not None:
            req["params"] = {"tree": self.tree, "args": args}
        self.p.stdin.write(json.dumps(req).encode() + b"\n")
        self.p.stdin.flush()
        return self.n

    def receive(self):
        res = json.loads(self.p.stdout.readline())
        if "error" in res:
            sys.exit("serve error %d" % res["error"]["code"])
        return res

    def close(self):
        self.p.stdin.close()
        self.p.wait()


def serve_run(binary, tree, clients):
    server = Server(binary, tree)
    answers = {}
    for method, args in MIX:  # warm: each question once
        server.send(method, args)
        r = server.receive()["result"]
        answers[method] = {"exit": r["exit"], "bytes": len(r["output"]), "output": r["output"]}
    latency = collections.defaultdict(list)
    pending = {}
    asked = [0] * clients
    changed = 0

    def ask(client):
        method, args = MIX[(client + asked[client]) % len(MIX)]
        asked[client] += 1
        pending[server.send(method, args)] = (client, method, time.monotonic())

    start = time.monotonic()
    for c in range(clients):
        ask(c)
    while pending:
        res = server.receive()
        now = time.monotonic()
        client, method, sent = pending.pop(res["id"])
        latency[method].append(now - sent)
        changed += res["result"]["output"] != answers[method]["output"]
        if now - start < SECONDS:
            ask(client)
    elapsed = time.monotonic() - start
    server.close()
    for a in answers.values():
        del a["output"]
    return {"elapsed": elapsed, "latency": latency, "answers": answers, "changed": changed}


def tracked(tree):
    out = subprocess.run(["git", "-C", tree, "ls-files", "-z"], check=True, stdout=subprocess.PIPE).stdout
    return sorted(p for p in out.decode().split("\0") if p)


def pick_bombs(bombs, count):
    names = sorted(
        os.path.relpath(os.path.join(d, f), bombs) for d, _, fs in os.walk(bombs) for f in fs)
    return [names[i * len(names) // count] for i in range(count)]


def write_tar(path, tree, files, bombs, bomb_names):
    with tarfile.open(path + ".tmp", "w") as tar:
        entries = [(p, os.path.join(tree, p)) for p in files]
        entries += [(bomb_path(n, files), os.path.join(bombs, n)) for n in bomb_names]
        for name, source in sorted(entries):
            with open(source, "rb") as f:
                data = f.read()
            info = tarfile.TarInfo(name)
            info.size = len(data)
            tar.addfile(info, io.BytesIO(data))
    os.replace(path + ".tmp", path)


def bomb_path(name, files):
    return "lp2-39-bomb/" + name if name in files else name


def batch_run(binary, tar, shards, out):
    args = [binary, "extract", "-archive", tar]
    if shards:
        args += ["-shards", str(shards)]
    with open(out, "wb") as f:
        start = time.monotonic()
        code = subprocess.run(args, stdout=f, stderr=subprocess.DEVNULL).returncode
        elapsed = time.monotonic() - start
    return {"elapsed": elapsed, "exit": code}


def file_rows(path):
    rows = {}
    with open(path, "rb") as f:
        for line in f:
            row = json.loads(line)
            if "path" in row:
                rows[row["path"]] = line
    return rows


def reads_as(line):
    row = json.loads(line)
    result = row.get("result")
    if result is None:
        return "error"
    notes = sorted({n.split(":", 1)[0] for n in result.get("notes") or []})
    return "incomplete=%s skipped=%s notes=%s" % (
        str(bool(result.get("incomplete"))).lower(), result.get("skipped") or "-", ",".join(notes) or "-")


def main():
    binary, tree, bombs, state = sys.argv[1:5]
    os.makedirs(state, exist_ok=True)
    files = tracked(tree)
    chosen = pick_bombs(bombs, len(files) // 100)
    tars = {"clean": os.path.join(state, "clean.tar"), "bombs": os.path.join(state, "bombs.tar")}
    for kind, path in tars.items():
        if not os.path.exists(path):
            write_tar(path, tree, files, bombs, chosen if kind == "bombs" else [])

    def case(name, run):
        path = os.path.join(state, name + ".json")
        if os.path.exists(path):
            with open(path) as f:
                return json.load(f)
        before = wait_for_load()
        got = run()
        got["load_before"], got["load_after"] = before, round(os.getloadavg()[0], 2)
        with open(path + ".tmp", "w") as f:
            json.dump(got, f)
        os.replace(path + ".tmp", path)
        print(name, "done %.1fs load %.2f -> %.2f" % (got["elapsed"], before, got["load_after"]), flush=True)
        return got

    print("tree files %d, bombs %d" % (len(files), len(chosen)))
    for clients in (1, 4):
        qps = []
        rows = collections.defaultdict(list)
        for i in range(1, RUNS + 1):
            r = case("serve-%d-%d" % (clients, i), lambda: serve_run(binary, tree, clients))
            total = sum(len(v) for v in r["latency"].values())
            qps.append(total / r["elapsed"])
            print("serve clients=%d run=%d queries=%d seconds=%.1f qps=%.3f changed=%d load=%.2f/%.2f" % (
                clients, i, total, r["elapsed"], qps[-1], r["changed"], r["load_before"], r["load_after"]))
            for method, _ in MIX:
                v = sorted(r["latency"].get(method, []))
                if not v:
                    print("  %s n=0" % method)
                    continue
                med, p95 = statistics.median(v), v[math.ceil(0.95 * len(v)) - 1]
                rows[method].append((med, p95))
                print("  %s n=%d median=%.3f p95=%.3f exit=%d bytes=%d" % (
                    method, len(v), med, p95, r["answers"][method]["exit"], r["answers"][method]["bytes"]))
        print("serve clients=%d median qps=%.3f" % (clients, statistics.median(qps)))
        for method, _ in MIX:
            print("  %s median=%.3f p95=%.3f" % (
                method, statistics.median(m for m, _ in rows[method]), statistics.median(p for _, p in rows[method])))

    for kind in ("clean", "bombs"):
        for shards in (1, 0):
            label = "1" if shards else "default"
            rates = []
            for i in range(1, RUNS + 1):
                name = "batch-%s-%s-%d" % (kind, label, i)
                out = os.path.join(state, name + ".jsonl")
                r = case(name, lambda: batch_run(binary, tars[kind], shards, out))
                got = file_rows(out)
                rates.append(len(got) * 60 / r["elapsed"])
                # Every file of the tree reads the same bytes as in the first run without bombs.
                base = file_rows(os.path.join(state, "batch-clean-1-1.jsonl"))
                differ = sum(1 for p in files if got.get(p) != base.get(p))
                print("batch %s shards=%s run=%d files=%d seconds=%.1f files/min=%.0f exit=%d differ=%d/%d load=%.2f/%.2f" % (
                    kind, label, i, len(got), r["elapsed"], rates[-1], r["exit"], differ, len(files),
                    r["load_before"], r["load_after"]))
                if kind == "bombs":
                    for n in chosen:
                        print("  %s bytes=%d %s" % (
                            bomb_path(n, files), os.path.getsize(os.path.join(bombs, n)), reads_as(got[bomb_path(n, files)])))
            print("batch %s shards=%s median files/min=%.0f" % (kind, label, statistics.median(rates)))

    dialects = collections.Counter()
    for path, line in file_rows(os.path.join(state, "batch-clean-1-1.jsonl")).items():
        result = json.loads(line).get("result") or {}
        dialects[result.get("dialect") or "none"] += 1
    print("dialects " + " ".join("%s=%d" % kv for kv in sorted(dialects.items(), key=lambda kv: (-kv[1], kv[0]))))


if __name__ == "__main__":
    main()
