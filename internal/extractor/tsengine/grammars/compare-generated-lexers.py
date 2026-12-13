#!/usr/bin/env python3
"""Inventory code-point sets in the generated lexer(s) of tree-sitter parser.c.

Records include named TSCharacterRange tables, complete inline lookahead
guards (with EOF false for a character), and per-target ADVANCE_MAP sets.
Parser tables and handwritten external scanners are outside this inventory.
Unrecognized character-related source locations appear in "unread".
"""

import argparse
from contextlib import nullcontext
from bisect import bisect_left, bisect_right
from collections import defaultdict
from hashlib import sha256
import json
from pathlib import Path
import re
import sys

MAX = 0x10FFFF
ALL = ((0, MAX),)
EMPTY = ()
CH = r"'(?:\\(?:x[0-9a-fA-F]+|[0-7]{1,3}|u[0-9a-fA-F]{4}|U[0-9a-fA-F]{8}|[^\n])|[^'\\\n])'"
NUM = r"(?:0[xX][0-9a-fA-F]+|[0-9]+)[uUlL]*"
CONSTANT = rf"(?:{CH}|{NUM})"
LEXEME = re.compile(rf"\s+|{CH}|{NUM}|[a-zA-Z_]\w*|&&|\|\||==|!=|<=|>=|[!<>()+,\-]|.")


def intervals(items):
    result = []
    for lo, hi in sorted(items):
        if lo > hi:
            raise ValueError(f"invalid interval {lo}, {hi}")
        lo, hi = max(0, lo), min(MAX, hi)
        if lo > hi:
            continue
        if result and lo <= result[-1][1] + 1:
            result[-1] = (result[-1][0], max(result[-1][1], hi))
        else:
            result.append((lo, hi))
    return tuple(result)


def intersect(a, b):
    result = []
    i = j = 0
    while i < len(a) and j < len(b):
        lo, hi = max(a[i][0], b[j][0]), min(a[i][1], b[j][1])
        if lo <= hi:
            result.append((lo, hi))
        if a[i][1] < b[j][1]:
            i += 1
        else:
            j += 1
    return tuple(result)


def complement(a):
    p = 0
    result = []
    for lo, hi in a:
        if p < lo:
            result.append((p, lo - 1))
        p = hi + 1
    if p <= MAX:
        result.append((p, MAX))
    return tuple(result)


def minus(a, b):
    return intersect(a, complement(b))


def value(token):
    if token.startswith("'"):
        literal = token[1:-1]
        if not literal.startswith("\\"):
            return ord(literal)
        escaped = literal[1:]
        if escaped[0] in "xuU":
            return int(escaped[1:], 16)
        if escaped[0] in "01234567":
            return int(escaped, 8)
        return {"a": 7, "b": 8, "f": 12, "n": 10, "r": 13, "t": 9,
                "v": 11, "\\": 92, "'": 39, '"': 34, "?": 63}[escaped]
    if not re.fullmatch(NUM, token):
        raise ValueError(f"not a character constant: {token}")
    token = re.sub("[uUlL]+$", "", token)
    if token.startswith(("0x", "0X")):
        return int(token, 16)
    return int(token, 8 if token.startswith("0") else 10)


def comparison(op, n):
    if op == "==":
        return intervals([(n, n)])
    if op == "!=":
        return complement(intervals([(n, n)]))
    if op in ("<", "<="):
        hi = n if op == "<=" else n - 1
        return ((0, min(MAX, hi)),) if hi >= 0 else EMPTY
    lo = n if op == ">=" else n + 1
    return ((max(0, lo), MAX),) if lo <= MAX else EMPTY


class Guard:
    def __init__(self, source, tables, *, eof=False):
        self.tokens = [m.group() for m in LEXEME.finditer(source) if not m.group().isspace()]
        self.i = 0
        self.tables = tables
        self.eof = eof

    def consume(self, expected=None):
        if self.i >= len(self.tokens):
            raise ValueError("short guard")
        tok = self.tokens[self.i]
        if expected is not None and tok != expected:
            raise ValueError(f"expected {expected}, got {tok}")
        self.i += 1
        return tok

    def at(self, token):
        return self.i < len(self.tokens) and self.tokens[self.i] == token

    def parse(self):
        result = self.or_expr()
        if self.i != len(self.tokens):
            raise ValueError(f"unconsumed guard: {self.tokens[self.i:]}")
        return result

    def or_expr(self):
        result = self.and_expr()
        while self.at("||"):
            self.consume("||")
            result = intervals(result + self.and_expr())
        return result

    def and_expr(self):
        result = self.atom()
        while self.at("&&"):
            self.consume("&&")
            result = intersect(result, self.atom())
        return result

    def atom(self):
        token = self.consume()
        if token == "!":
            return complement(self.atom())
        if token == "(":
            result = self.or_expr()
            self.consume(")")
            return result
        if token == "eof":
            return ALL if self.eof else EMPTY
        if token == "set_contains":
            self.consume("(")
            name = self.consume()
            self.consume(",")
            length = value(self.consume())
            self.consume(",")
            self.consume("lookahead")
            self.consume(")")
            entries = self.tables[name]
            if len(entries) != length:
                raise ValueError(f"{name} uses {length} of {len(entries)} ranges")
            return intervals(entries)
        ops = {"==": "==", "!=": "!=", ">": "<", "<": ">", ">=": "<=", "<=": ">="}
        op = self.consume()
        if op not in ops:
            raise ValueError(f"unsupported comparison {op}")
        other = self.consume()
        if token == "lookahead":
            return comparison(op, value(other))
        if other == "lookahead":
            return comparison(ops[op], value(token))
        raise ValueError(f"not a lookahead comparison: {token} {op} {other}")


def closing_parenthesis(text, opening):
    depth = 1
    for token in re.finditer(rf"{CH}|[()]", text[opening + 1:]):
        if token.group() == "(":
            depth += 1
        if token.group() == ")":
            depth -= 1
            if depth == 0:
                return opening + 1 + token.start()
    raise ValueError("missing closing parenthesis")


def inventory(path):
    raw = path.read_bytes()
    text = raw.decode("utf-8")
    entries, unread = [], []
    tables = {}
    line_starts = [0, *(m.end() for m in re.finditer("\n", text))]

    def line(pos):
        return bisect_right(line_starts, pos)

    # Recognize every declared character table, even when its use is absent.
    for match in re.finditer(r"\bTSCharacterRange\s+(\w+)\[\]\s*=\s*\{(.*?)\};", text, re.S):
        name, body = match.groups()
        pair = rf"\{{\s*({CONSTANT})\s*,\s*({CONSTANT})\s*\}}"
        ranges = re.findall(pair, body)
        residue = re.sub(pair, "", body)
        try:
            if re.sub(r"[,\s]", "", residue) or not ranges:
                raise ValueError("unknown character table initializer")
            tables[name] = tuple((value(lo), value(hi)) for lo, hi in ranges)
            entries.append(dict(kind="table", name=name, line=line(match.start()),
                                ranges=intervals(tables[name])))
        except (KeyError, ValueError) as exc:
            unread.append(dict(line=line(match.start()), source=name, why=str(exc)))

    lexers = list(re.finditer(r"(?m)^static bool (ts_lex\w*)\([^\n]*\) \{\n([\s\S]*?)^}", text))
    if not lexers:
        unread.append(dict(why="no generated lexer function recognized"))
    seen_tables = len(re.findall(r"\bTSCharacterRange\b", text))
    if seen_tables != len(tables):
        unread.append(dict(why=f"{seen_tables} character table type occurrences, read {len(tables)}"))

    for lexer in lexers:
        name, body = lexer.groups()
        start = lexer.start(2)
        # Every explicit use in each lexer is consumed by a known form, or filed.
        calls = []
        state_labels = [(m.start(), m[1]) for m in re.finditer(r"(?m)^\s+case (\d+):", body)]
        state = "none"
        state_index = 0
        for m in re.finditer(r"(?m)^\s*(if|ADVANCE_MAP)\s*\(", body):
            offset = m.end() - 1
            end = closing_parenthesis(body, offset)
            while state_index < len(state_labels) and state_labels[state_index][0] < m.start():
                state = state_labels[state_index][1]
                state_index += 1
            segment = body[offset + 1:end]
            origin = dict(lexer=name, state=state, line=line(start + offset))
            calls.append((offset, end))
            try:
                if m[1] == "ADVANCE_MAP":
                    parts = re.findall(rf"{CH}|{NUM}|[^,\s]+", segment)
                    if len(parts) % 2 or not parts:
                        raise ValueError("invalid ADVANCE_MAP pairs")
                    transitions = defaultdict(list)
                    for char, target in zip(parts[::2], parts[1::2], strict=True):
                        cp = value(char)
                        transitions[value(target)].append((cp, cp))
                    for target, points in transitions.items():
                        entries.append(dict(kind="map", target=target, ranges=intervals(points), **origin))
                    continue
                if not re.search(r"\blookahead\b", segment) and segment.strip() != "!eof":
                    continue
                ranges = Guard(segment, tables).parse()
                named = re.findall(r"set_contains\s*\(\s*(\w+)", segment)
                action = re.match(r"\s*([A-Z_]+\s*\([^)]+\))", body[end + 1:])
                entries.append(dict(kind="inline", tables=named, action=action[1] if action else "",
                                    ranges=ranges, **origin))
            except (KeyError, ValueError) as exc:
                unread.append(dict(source=segment, why=str(exc), **origin))
        left = list(re.finditer(r"\blookahead\b|\bADVANCE_MAP\b|\bset_contains\b", body))
        call_starts = [a for a, _ in calls]
        for token in left:
            index = bisect_right(call_starts, token.start()) - 1
            in_guard = index >= 0 and token.start() <= calls[index][1]
            in_map = (token[0] == "ADVANCE_MAP" and index + 1 < len(calls)
                      and token.end() <= call_starts[index + 1] <= token.end() + 4)
            if not (in_guard or in_map):
                unread.append(dict(line=line(start + token.start()), source=token[0], why="unread lexer use"))
    return dict(source=path.name, sha256=sha256(raw).hexdigest(),
                generator=text.splitlines()[0], entries=entries, unread=unread)


def differences(a, b):
    def distinct(packet):
        sets = defaultdict(list)
        for entry in packet["entries"]:
            sets[entry["ranges"]].append({k: v for k, v in entry.items() if k != "ranges"})
        return sets
    def size(ranges):
        return sum(hi - lo + 1 for lo, hi in ranges)

    old, new = distinct(a), distinct(b)
    named = {}
    indexed = [{r["name"]: r for r in p["entries"] if r["kind"] == "table"} for p in (a, b)]
    for name in sorted(indexed[0].keys() | indexed[1].keys()):
        p, q = (x.get(name, {}) for x in indexed)
        old_range, new_range = p.get("ranges", ()), q.get("ranges", ())
        if old_range != new_range:
            named[name] = dict(old_line=p.get("line"), new_line=q.get("line"),
                               old_only=minus(old_range, new_range), new_only=minus(new_range, old_range))

    def unique(before, after):
        result = []
        for ranges in sorted(before.keys() - after.keys()):
            # The nearest set is a witness aid. Membership of every unique
            # set and all its occurrence sites are reported independently.
            peer = min(after, default=(), key=lambda item:
                       (size(minus(ranges, item)) + size(minus(item, ranges)), item))
            result.append(dict(ranges=ranges, sites=before[ranges], closest_other_ranges=peer,
                               only_here=minus(ranges, peer), only_in_closest_other=minus(peer, ranges)))
        return result
    return dict(distinct_old=len(old), distinct_new=len(new), common=len(old.keys() & new.keys()),
                old_only=unique(old, new), new_only=unique(new, old), named=named)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("upstream", type=Path)
    p.add_argument("regenerated", type=Path)
    p.add_argument("output", type=Path)
    a = p.parse_args()
    before, after = inventory(a.upstream), inventory(a.regenerated)
    diff = differences(before, after)
    result = dict(upstream=before, regenerated=after, sets=diff)
    a.output.write_text(json.dumps(result, indent=2) + "\n")
    summary = dict(old_entries=len(before["entries"]), new_entries=len(after["entries"]),
                   old_unread=before["unread"], new_unread=after["unread"],
                   old_only=len(diff["old_only"]), new_only=len(diff["new_only"]),
                   named=diff["named"])
    print(json.dumps(summary))


# F242 computes complete, ordered one-state actions using disjoint intervals.
# A missing interval is no action. EOF uses the runtime's lookahead of zero.
ALLOWED_ACTION_DIFF = ((0x017F, 0x017F), (0x212A, 0x212A))
LEXER = re.compile(r"(?m)^static bool (ts_lex\w*)\([^\n]*\) \{\n([\s\S]*?)^}")
STATE = re.compile(r"(?m)^\s*(?:case (\d+)|default):[ \t]*\n")
TABLE = re.compile(r"\bTSCharacterRange\s+(\w+)\[\]\s*=\s*\{(.*?)\};", re.S)
RANGE = rf"\{{\s*({CONSTANT})\s*,\s*({CONSTANT})\s*\}}"
ACTION = re.compile(r"(ADVANCE|SKIP)\(\s*(\d+)\s*\);")
TABLE_REF = re.compile(r"set_contains\s*\(\s*(\w+)")
CHAR_ATOM = re.compile(
    rf"set_contains\s*\(\s*\w+\s*,\s*{NUM}\s*,\s*lookahead\s*\)"
    rf"|lookahead\s*(?:==|!=|<=|>=|<|>)\s*{CONSTANT}"
    rf"|{CONSTANT}\s*(?:==|!=|<=|>=|<|>)\s*lookahead"
)


def member(ranges, value):
    return any(lo <= value <= hi for lo, hi in ranges)


class LexerSource:
    def __init__(self, path):
        self.path = path
        self.raw = path.read_bytes()
        self.text = self.raw.decode("utf-8")
        self.line_starts = [0, *(m.end() for m in re.finditer("\n", self.text))]
        self.byte_extra = [0]
        self.byte_positions = []
        for m in re.finditer(r"[^\x00-\x7f]", self.text):
            self.byte_positions.append(m.start())
            self.byte_extra.append(self.byte_extra[-1] + len(m[0].encode()) - 1)
        self.masks = []
        self.tables = {}
        for table in TABLE.finditer(self.text):
            name, body = table.groups()
            points = re.findall(RANGE, body)
            if name in self.tables or not points or re.sub(r"[,\s]", "", re.sub(RANGE, "", body)):
                raise ValueError(f"{path}: unread or duplicate character table {name}")
            ranges = tuple((value(lo), value(hi)) for lo, hi in points)
            if any(lo > hi for lo, hi in ranges) or any(
                    left[1] >= right[0] for left, right in zip(ranges, ranges[1:])):
                raise ValueError(f"{path}: unordered or overlapping character table {name}")
            self.tables[name] = ranges
            self.mask(table.start(2), table.end(2), "range table")
        if len(re.findall(r"\bTSCharacterRange\b", self.text)) != len(self.tables):
            raise ValueError(f"{path}: unread character table")
        self.functions = {}
        for lexer in LEXER.finditer(self.text):
            name, body = lexer.groups()
            if name in self.functions:
                raise ValueError(f"{path}: duplicate lexer {name}")
            self.functions[name] = self.parse_lexer(name, body, lexer.start(2))
        all_named = set(re.findall(r"(?m)^static bool (ts_lex\w*)\(", self.text))
        if not all_named or all_named != self.functions.keys():
            raise ValueError(f"{path}: missing or unread lexer definition")

    def line(self, offset):
        return bisect_right(self.line_starts, offset)

    def byte(self, offset):
        return offset + self.byte_extra[bisect_left(self.byte_positions, offset)]

    def mask(self, start, end, kind):
        self.masks.append((start, end, kind))

    def mask_guard(self, text, start):
        if not re.search(r"\beof\b", text):
            self.mask(start, start + len(text), "guard set")
            return
        # Keep each EOF term and its boolean wiring visible in mixed guards.
        # Pure EOF tests have no character-set text to mask.
        atoms = list(CHAR_ATOM.finditer(text))
        remainder = CHAR_ATOM.sub("", text)
        if re.sub(r"\beof\b|[!&|()\s]", "", remainder):
            raise ValueError(f"{self.path}: unread mixed EOF guard at {self.line(start)}")
        for atom in atoms:
            self.mask(start + atom.start(), start + atom.end(), "mixed guard set")

    def parse_lexer(self, name, body, base):
        markers = list(STATE.finditer(body))
        have_eof = re.fullmatch(r"\s*START_LEXER\(\);\s*eof = lexer->eof\(lexer\);\s*switch \(state\) \{", body[:markers[0].start()].strip()) if markers else False
        if not markers or not have_eof or markers[-1][1] is not None:
            raise ValueError(f"{self.path}: unread lexer prologue/default in {name}")
        if not re.fullmatch(r"\s*return false;\s*\}\s*", body[markers[-1].end():]):
            raise ValueError(f"{self.path}: unread default action in {name}")
        states = {}
        pending = []
        for offset, marker in enumerate(markers[:-1]):
            state = int(marker[1])
            if state in states or state in pending:
                raise ValueError(f"{self.path}: repeated state in {name}: {state}")
            pending.append(state)
            text = body[marker.end():markers[offset + 1].start()]
            if not text.strip():
                continue
            rules = self.parse_state(text, base + marker.end())
            for item in pending:
                states[item] = rules
            pending.clear()
        if pending:
            raise ValueError(f"{self.path}: unread fallthrough past last state")
        return states

    def parse_state(self, text, base):
        rules = []
        position = 0
        terminal = False
        accepted_token = False
        while position < len(text):
            whitespace = re.match(r"\s*", text[position:]).end()
            position += whitespace
            if position == len(text):
                break
            here = text[position:]
            if terminal:
                raise ValueError(f"{self.path}: unexpected text after END_STATE at {self.line(base + position)}")
            token = re.match(r"ACCEPT_TOKEN\(\w+\);", here)
            if token:
                if rules or accepted_token:
                    raise ValueError(f"{self.path}: unexpected ACCEPT_TOKEN at {self.line(base + position)}")
                accepted_token = True
                position += token.end()
                continue
            if here.startswith("END_STATE();"):
                terminal = True
                position += len("END_STATE();")
                continue
            mapped = re.match(r"ADVANCE_MAP\s*\(", here)
            if mapped:
                opening = position + mapped.end() - 1
                end = closing_parenthesis(text, opening)
                segment = text[opening + 1:end]
                tokens = list(re.finditer(rf"{CH}|{NUM}", segment))
                if (not tokens or len(tokens) % 2 or
                        re.sub(r"[\s,]", "", re.sub(rf"{CH}|{NUM}", "", segment))):
                    raise ValueError(f"{self.path}: malformed ADVANCE_MAP at {self.line(base + opening)}")
                # The C macro scans pairs in source order and takes the first
                # matching entry. Keep each target and all pair punctuation.
                # Equal-target runs can be coalesced without reordering.
                runs = []
                for char, target in zip(tokens[::2], tokens[1::2], strict=True):
                    point, dest = value(char[0]), value(target[0])
                    if not (0 <= point <= 0xffff and 0 <= dest <= 0xffff):
                        raise ValueError(f"{self.path}: ADVANCE_MAP uint16 narrowing")
                    self.mask(base + opening + 1 + char.start(), base + opening + 1 + char.end(), "map point")
                    if not runs or runs[-1][0] != dest:
                        runs.append((dest, []))
                    runs[-1][1].append((point, point))
                for dest, points in runs:
                    ranges = intervals(points)
                    rules.append((("advance", dest), ranges, member(ranges, 0), self.line(base + opening), ()))
                position = end + 1
                if position < len(text) and text[position] == ";":
                    position += 1
                continue
            guard = re.match(r"if\s*\(", here)
            ranges, at_eof, refs = ALL, True, ()
            start = position
            if guard:
                opening = position + guard.end() - 1
                end = closing_parenthesis(text, opening)
                expression = text[opening + 1:end]
                ranges = Guard(expression, self.tables).parse()
                at_eof = member(Guard(expression, self.tables, eof=True).parse(), 0)
                refs = tuple(TABLE_REF.findall(expression))
                self.mask_guard(expression, base + opening + 1)
                position = end + 1 + re.match(r"\s*", text[end + 1:]).end()
            action = ACTION.match(text, position)
            if action is None:
                raise ValueError(f"{self.path}:{self.line(base + start)}: unread lexer code: {here[:120]!r}")
            rules.append(((action[1].lower(), int(action[2])), ranges, at_eof, self.line(base + start), refs))
            position = action.end()
        if not terminal:
            raise ValueError(f"{self.path}:{self.line(base)}: state has no END_STATE")
        return rules

    def normalized(self, *, require_comment=True):
        masks = []
        if self.text.startswith("/* Automatically @generated by tree-sitter"):
            masks.append((0, self.text.index("\n"), "generator comment"))
        elif require_comment:
            raise ValueError(f"{self.path}: unrecognized generator comment")
        masks.extend(sorted(self.masks))
        spans = []
        parts = []
        cursor = 0
        for start, end, kind in masks:
            if start < cursor or end <= start:
                raise ValueError(f"{self.path}: overlapping mask at {self.line(start)}")
            parts.extend((self.text[cursor:start], f"<{kind}>"))
            spans.append(dict(kind=kind, line=self.line(start), start_byte=self.byte(start), end_byte=self.byte(end)))
            cursor = end
        parts.append(self.text[cursor:])
        return "".join(parts).encode(), spans


def state_actions(rules):
    remaining = ALL
    taken = []
    eof = None
    for action, ranges, at_eof, _, _ in rules:
        if eof is None and at_eof:
            eof = action
        taken.extend((lo, hi, action) for lo, hi in intersect(remaining, ranges))
        remaining = minus(remaining, ranges)
    taken.extend((lo, hi, None) for lo, hi in remaining)
    merged = []
    for lo, hi, action in sorted(taken):
        if merged and merged[-1][1] + 1 == lo and merged[-1][2] == action:
            merged[-1] = (merged[-1][0], hi, action)
        else:
            merged.append((lo, hi, action))
    if not merged or merged[0][0] != 0 or merged[-1][1] != MAX or any(
            a[1] + 1 != b[0] for a, b in zip(merged, merged[1:])):
        raise ValueError("incomplete state action partition")
    return merged, eof


def different_actions(before, after):
    i = j = 0
    while i < len(before) and j < len(after):
        a, b = before[i], after[j]
        lo, hi = max(a[0], b[0]), min(a[1], b[1])
        if lo <= hi and a[2] != b[2]:
            yield lo, hi, a[2], b[2]
        i += a[1] <= b[1]
        j += b[1] <= a[1]


def compare_actions(old, new, action_streams=(None, None), *, upstream=False):
    old_mask, old_spans = old.normalized(require_comment=not upstream)
    new_mask, new_spans = new.normalized()
    result = {
        "old_sha256": sha256(old.raw).hexdigest(), "new_sha256": sha256(new.raw).hexdigest(),
        "structure_equal": old_mask == new_mask, "old_spans": old_spans, "new_spans": new_spans,
        "lexer_counts": {}, "action_changes": [], "lost_allowed_actions": [],
        "unexpected_actions": [], "unpaired_lexers": [], "unpaired_states": {},
    }
    result["unpaired_lexers"] = sorted(old.functions.keys() ^ new.functions.keys())
    for name in sorted(old.functions.keys() | new.functions.keys()):
        old_states, new_states = old.functions.get(name, {}), new.functions.get(name, {})
        if old_states.keys() != new_states.keys():
            result["unpaired_states"][name] = {
                "old_only": sorted(old_states.keys() - new_states.keys()),
                "new_only": sorted(new_states.keys() - old_states.keys()),
            }
        old_hash, new_hash = sha256(), sha256()
        for state in sorted(old_states.keys() | new_states.keys()):
            values = []
            for states, sink, stream in zip((old_states, new_states), (old_hash, new_hash), action_streams, strict=True):
                if state not in states:
                    values.append((None, None))
                    continue
                runs, eof = state_actions(states[state])
                row = json.dumps([state, runs, eof], separators=(",", ":")).encode() + b"\n"
                sink.update(row)
                if stream is not None:
                    stream.write(name.encode() + b"\t" + row)
                values.append((runs, eof))
            (a, eof_a), (b, eof_b) = values
            if a is None or b is None:
                continue
            where = {"lexer": name, "state": state}
            if eof_a != eof_b:
                result["unexpected_actions"].append({**where, "eof": True, "old": eof_a, "new": eof_b})
            for lo, hi, left, right in different_actions(a, b):
                hit = {**where, "old": left, "new": right}
                for start, end in minus(((lo, hi),), ALLOWED_ACTION_DIFF):
                    result["unexpected_actions"].append({**hit, "lo": start, "hi": end})
                for point, _ in intersect(((lo, hi),), ALLOWED_ACTION_DIFF):
                    record = {**hit, "codepoint": point}
                    result["action_changes"].append(record)
                    if left and right is None:
                        result["lost_allowed_actions"].append(record)
        result["lexer_counts"][name] = dict(old_states=len(old_states), new_states=len(new_states), inputs_per_state=MAX + 2,
                                             old_state_actions_sha256=old_hash.hexdigest(),
                                             new_state_actions_sha256=new_hash.hexdigest())
    result["action_bar"] = not (
        result["unexpected_actions"] or result["lost_allowed_actions"]
        or result["unpaired_lexers"] or result["unpaired_states"]
    )
    result["r3_parser_bar"] = result["action_bar"] and result["structure_equal"]
    return result, old_mask, new_mask


def paired_sets(old, new):
    """Retain the F240 written-set comparison alongside the action comparison."""
    reports = {
        "old_entries": len(old["entries"]), "new_entries": len(new["entries"]),
        "old_unread": old["unread"], "new_unread": new["unread"],
        "misses": [], "changed": [], "new_case_folds": [],
    }
    sides = []
    for packet in (old, new):
        states, tables = defaultdict(list), {}
        for entry in packet["entries"]:
            if entry["kind"] == "table":
                tables[entry["name"]] = entry
            else:
                states[entry["lexer"], entry["state"]].append(entry)
        sides.append((states, tables))

    def record(left, right, site):
        before = left["ranges"] if left else ()
        after = right["ranges"] if right else ()
        if before == after and left and right:
            return
        gained, lost = minus(after, before), minus(before, after)
        outside = minus(gained, ALLOWED_ACTION_DIFF)
        change = {
            **site, "old_line": left["line"] if left else None,
            "new_line": right["line"] if right else None,
            "gained": gained, "lost": lost, "gained_outside_allowed": outside,
        }
        reports["changed"].append(change)
        if lost or outside or not (left and right):
            reports["misses"].append(change)
        for letter, point in (("s", 0x017F), ("k", 0x212A)):
            fold = intervals((cp, cp) for cp in (ord(letter), ord(letter.upper()), point))
            if after == fold:
                reports["new_case_folds"].append({
                    **change, "letter": letter, "point": point, "new_action": right.get("action"),
                    "new_target": right.get("target"),
                })

    (old_states, old_tables), (new_states, new_tables) = sides
    paired_tables = defaultdict(list)
    for lexer, raw_state in sorted(old_states.keys() | new_states.keys()):
        key = (lexer, raw_state)
        before, after = old_states.get(key, []), new_states.get(key, [])
        site = {"lexer": lexer, "state": int(raw_state)}
        if len(before) != len(after):
            reports["misses"].append({**site, "old_occurrences": len(before), "new_occurrences": len(after)})
        for i in range(max(len(before), len(after))):
            left = before[i] if i < len(before) else None
            right = after[i] if i < len(after) else None
            where = {**site, "ordinal": i + 1}
            if left and right and (left["kind"], left.get("target")) != (right["kind"], right.get("target")):
                reports["misses"].append({**where, "old_kind": left["kind"], "new_kind": right["kind"],
                                          "old_target": left.get("target"), "new_target": right.get("target")})
            record(left, right, where)
            old_refs = left.get("tables", []) if left else []
            new_refs = right.get("tables", []) if right else []
            for j in range(max(len(old_refs), len(new_refs))):
                names = (old_refs[j] if j < len(old_refs) else None, new_refs[j] if j < len(new_refs) else None)
                paired_tables[names].append({**where, "reference_ordinal": j + 1})

    referenced_old = {old_name for old_name, _ in paired_tables}
    referenced_new = {new_name for _, new_name in paired_tables}
    for name in sorted((old_tables.keys() - referenced_old) | (new_tables.keys() - referenced_new)):
        key = (name if name in old_tables and name not in referenced_old else None,
               name if name in new_tables and name not in referenced_new else None)
        paired_tables[key] = []
    for (left, right), references in paired_tables.items():
        record(old_tables.get(left), new_tables.get(right), {
            "old_table": left, "new_table": right, "references": references,
        })

    reports["bar_as_written"] = (
        not (reports["old_unread"] or reports["new_unread"] or reports["misses"])
        and reports["old_entries"] == reports["new_entries"]
    )
    return reports


def action_main():
    p = argparse.ArgumentParser(description="Compare every generated lexer state under F242")
    p.add_argument("old", type=Path)
    p.add_argument("new", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--write-action-streams", action="store_true")
    p.add_argument("--upstream", action="store_true",
                   help="Report against the upstream committed source, which may have no generator comment")
    args = p.parse_args(sys.argv[2:])
    old, new = LexerSource(args.old), LexerSource(args.new)
    before, after = (
        args.output.with_suffix(f".{side}.actions.tsv").open("wb") if args.write_action_streams else nullcontext()
        for side in ("old", "new")
    )
    with before as old_stream, after as new_stream:
        result, old_mask, new_mask = compare_actions(old, new, (old_stream, new_stream), upstream=args.upstream)
    result["original_sets"] = paired_sets(inventory(args.old), inventory(args.new))
    args.output.write_text(json.dumps(result, indent=2) + "\n")
    if not result["structure_equal"]:
        args.output.with_suffix(".old.masked.c").write_bytes(old_mask)
        args.output.with_suffix(".new.masked.c").write_bytes(new_mask)
    summary = {key: len(value) if isinstance(value, list) else value for key, value in result.items()
               if key not in ("old_spans", "new_spans", "original_sets")}
    original = result["original_sets"]
    summary["original_sets"] = {key: len(value) if isinstance(value, list) else value
                                for key, value in original.items()}
    print(json.dumps(summary))
    if original["old_unread"] or original["new_unread"]:
        return 2
    return not result["r3_parser_bar"] and not args.upstream


if __name__ == "__main__":
    if sys.argv[1:2] == ["actions"]:
        raise SystemExit(action_main())
    main()
