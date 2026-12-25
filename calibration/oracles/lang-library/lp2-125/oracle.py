"""Writes the table TestCallFit reads: signature pairs, calls and the TypeError verdict of
inspect.signature(f).bind. It runs only the stubs it generates.

    python3 -I oracle.py > pkg/lang/view/testdata/callfit/oracle.json
"""

import inspect
import json
import random

NAMES = ["a", "b", "c", "d", "e"]


def signature(rng):
    names = rng.sample(NAMES, rng.randint(0, 4))
    groups = sorted(rng.choice([0, 1, 1, 2]) for _ in names)
    parts, defaulted = [], False
    for i, (name, group) in enumerate(zip(names, groups)):
        if group == 2 and (i == 0 or groups[i - 1] != 2):
            continue
        defaulted = defaulted or rng.random() < 0.3
        parts.append((group, name + ("=None" if defaulted else "")))
    keyword_only = [n + ("=None" if rng.random() < 0.4 else "") for n, g in zip(names, groups) if g == 2]
    positional_only = [p for g, p in parts if g == 0]
    out = positional_only + (["/"] if positional_only else []) + [p for g, p in parts if g == 1]
    if rng.random() < 0.25:
        out.append("*args")
    elif keyword_only:
        out.append("*")
    out += keyword_only
    if rng.random() < 0.25:
        out.append("**kwargs")
    return ", ".join(out)


def call(rng):
    positional = ["1"] * rng.choice([0, 0, 1, 1, 2, 3, 4])
    keywords = rng.sample(NAMES + ["z"], rng.choice([0, 0, 1, 1, 2, 3]))
    return ", ".join(positional + [k + "=1" for k in keywords])


def stub(parameters):
    scope = {}
    exec(f"def f({parameters}):\n    pass", {}, scope)
    return inspect.signature(scope["f"])


def raises(sig, arguments):
    try:
        eval(f"bind({arguments})", {"bind": sig.bind})
    except TypeError:
        return True
    return False


def shape(sig):
    return [(p.name, p.kind, p.default is p.empty) for p in sig.parameters.values()]


def main():
    rng = random.Random(125)
    cases = []
    while len(cases) < 400:
        old, new, arguments = signature(rng), signature(rng), call(rng)
        before, after = stub(old), stub(new)
        if shape(before) == shape(after):
            continue
        cases.append({"old": old, "new": new, "call": arguments,
                      "old_raises": raises(before, arguments), "new_raises": raises(after, arguments)})
    print("[\n" + ",\n".join(json.dumps(c, sort_keys=True) for c in cases) + "\n]")


main()
