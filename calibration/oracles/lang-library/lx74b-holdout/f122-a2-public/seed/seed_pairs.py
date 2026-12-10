"""Preregister remaining A2 edits from the pinned corpus before measuring them."""

import base64
from bisect import bisect_left
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
from pathlib import Path
import random
import re
import sys

from grade import fmt
from lexer import CLOSE, LexicalError, field, scan
from seed_short import native_rows, streams

SEED = 7474
EQUAL = {"formatter", "comment", "whitespace", "line-end", "trailing-comma"}
MINIMUM = {**dict.fromkeys(EQUAL, 300), **dict.fromkeys(("string", "number", "operator", "optional", "quoted"), 50)}
OPERATORS = {b"+": b"-", b"-": b"+", b"*": b"/", b"==": b"!=", b"!=": b"==",
             b"|": b"&", b"&": b"|", b"<": b">", b">": b"<", b"<=": b">="}


def done(counts):
    return sum(counts[k] for k in EQUAL)>=300 and all(counts[k]>=50 for k in MINIMUM if k not in EQUAL)


def node(tokens, starts, anchor):
    begin = bisect_left(starts, anchor)
    while tokens[begin].inserted:
        begin += 1
    alias = begin+1 < len(tokens) and tokens[begin].kind == "ident" and tokens[begin+1].text == b"="
    return field(tokens, anchor, alias, starts)


def field_edits(source, tokens, starts, fact):
    lo, hi, sig, _ = node(tokens, starts, fact["start"])
    begin, end = bisect_left(starts, lo), bisect_left(starts, hi)
    while begin < end and tokens[begin].inserted:
        begin += 1
    authored = tokens[begin:end]
    label = authored[2] if len(sig) > 2 and sig[1][1] == b"=" else authored[0]
    if fact["depth"] and sig[-1][1] not in {b"?", b"!"}:
        yield "optional", label.end, label.end, b"?"
    if re.fullmatch(rb"[A-Za-z][A-Za-z0-9_]*", label.text) and not label.inserted:
        yield "quoted", label.start, label.end, b'"'+label.text+b'"'
    colon = next(t for t in authored if t.text == b":")
    yield "whitespace", colon.end, colon.end, b"    "
    after_line = source.find(b"\n", hi)
    if after_line >= 0 and not source[hi:after_line].strip():
        yield "comment", hi, hi, b" // lx74b witness"
    for token in authored:
        if token.start <= colon.start:
            continue
        if token.inserted:
            if token.start < len(source) and source[token.start:token.start+1] == b"\n":
                yield "line-end", token.start, token.start+1, b","
            continue
        if token.text in CLOSE and token.start > 0:
            prefix = source[lo:token.start].rstrip()
            if prefix and prefix[-1:] not in b"([{,":
                yield "trailing-comma", lo+len(prefix), lo+len(prefix), b","
        if token.text in OPERATORS:
            yield "operator", token.start, token.end, OPERATORS[token.text]
        if token.kind == "number" and re.fullmatch(rb"[1-9][0-9]+",token.text):
            yield "number",token.start,token.end,token.text[:1]+b"_"+token.text[1:]
        if token.kind == "string" and re.fullmatch(rb'["\x27][A-Za-z0-9 _.-]+["\x27]',token.text):
            replacement = b"y" if token.text[1:2] == b"x" else b"x"
            yield "string",token.start+1,token.start+2,replacement


def evidence(q):
    cue = q/"native/bin/cue-v0.16.1"
    output = q/"t61-proof"
    rng = random.Random(SEED)
    source_rows = list(native_rows(q))
    rng.shuffle(source_rows)
    counts = Counter()
    rejected = Counter()
    coverage = defaultdict(Counter)
    unique = defaultdict(set)
    accepted = []
    for row, source, tokens, facts in source_rows:
        starts = [t.start for t in tokens]
        rng.shuffle(facts)
        already_formatted = False
        formatted = None
        for fact in facts:
            if done(counts):
                break
            if not already_formatted and counts["formatter"] < MINIMUM["formatter"]:
                formatted, _ = fmt(cue, source)
                already_formatted = True
            anchor = fact["start"]
            native = node(tokens, starts, anchor)
            edits = field_edits(source,tokens,starts,fact)
            for kind, lo, hi, replacement in edits:
                if (kind in EQUAL and sum(counts[k] for k in EQUAL)>=300 or
                    kind not in EQUAL and counts[kind]>=MINIMUM[kind] or
                    (row["id"],anchor) in unique[kind]):
                    continue
                changed = source[:lo]+replacement+source[hi:]
                if changed == source:
                    continue
                try:
                    other_tokens = scan(changed)
                    other = node(other_tokens,[t.start for t in other_tokens],anchor)
                except (LexicalError, IndexError):
                    rejected[kind, "lexical"] += 1
                    continue
                if (native[2:] == other[2:]) != (kind in EQUAL):
                    rejected[kind, "wrong-stream-delta"] += 1
                    continue
                if fmt(cue, changed)[0] is None:
                    rejected[kind, "native-refused"] += 1
                    continue
                add(accepted, row, fact, kind, source, changed, (lo,hi), native, other, anchor)
                counts[kind] += 1
                coverage[kind].update(fact["shape"])
                unique[kind].add((row["id"],anchor))
        if formatted and formatted != source and counts["formatter"] < MINIMUM["formatter"]:
            other_tokens = scan(formatted)
            other_starts = [t.start for t in other_tokens]
            pairs = zip((t for t in tokens if not t.inserted), (t for t in other_tokens if not t.inserted))
            anchors = {a.start:b.start for a,b in pairs if a.text==b.text}
            for fact in facts:
                if counts["formatter"] >= MINIMUM["formatter"]:
                    break
                anchor = fact["start"]
                if anchor not in anchors:
                    continue
                try:
                    native = node(tokens,starts,anchor)
                    other = node(other_tokens,other_starts,anchors[anchor])
                except (LexicalError, IndexError):
                    continue
                if native[2:] != other[2:] or source[anchor:native[1]] == formatted[anchors[anchor]:other[1]]:
                    continue
                add(accepted,row,fact,"formatter",source,formatted,(0,len(source)),native,other,anchors[anchor])
                counts["formatter"] += 1
                coverage["formatter"].update(fact["shape"])
                unique["formatter"].add((row["id"],anchor))
    manifest = {"seed":SEED, "counts":dict(counts), "shape_counts":dict(coverage),
                "rejected":{"/".join(k):v for k,v in rejected.items()},
                "distinct_symbols":{k:len(v) for k,v in unique.items()},
                "cases":[{**w, **{side:{k:v for k,v in w[side].items() if k != "src"}
                                      for side in ("before","after")}} for w in accepted]}
    (output/"pairs-manifest.json").write_text(json.dumps(manifest,indent=2)+"\n")
    with (output/"pairs-witnesses.jsonl").open("w") as out:
        for witness in accepted:
            out.write(json.dumps(witness,separators=(",",":"))+"\n")
    print(json.dumps({"counts":counts, "rejected":manifest["rejected"]},sort_keys=True))
    if not done(counts):
        raise SystemExit("incomplete A2 supply")


def add(samples,row,fact,kind,source,changed,site,old,new,new_start):
    def side(data,anchor,tokens):
        return {"start":anchor,"end":tokens[1],"streams":streams(tokens),
                "sha256":hashlib.sha256(data).hexdigest(),"src":base64.b64encode(data).decode()}
    samples.append({"case":kind,"source_id":row["id"],"path":row["path"],"symbol":fact["name"],
                    "kind":fact["kind"],"shape":fact["shape"],"site":site,
                    "before":side(source,fact["start"],old),"after":side(changed,new_start,new)})


if __name__=="__main__":
    evidence(Path(sys.argv[1]))
