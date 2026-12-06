"""Native skip rule for the fixed Python source selection (ADR-021, LB-F10)."""
import re

_GENERATED = re.compile(br"code generated [^\n]*\bdo not edit\b", re.I)
_AT_GENERATED = re.compile(br"@generated\b")


def predicted_skip(raw):
    if b"\0" in raw[:8000]:
        return "binary"
    if len(raw) > 2 * 1024 * 1024:
        return "oversize"
    if not raw:
        return None
    for line in raw.split(b"\n", 3)[:3]:
        if line.lstrip(b" \t").startswith(b"#") and _GENERATED.search(line):
            return "generated"
    for line in raw[:2048].split(b"\n"):
        if line.lstrip(b" \t").startswith(b"#") and (_GENERATED.search(line) or _AT_GENERATED.search(line)):
            return "generated"
    sample = raw[:65536]
    lines = sample.count(b"\n") + (not sample.endswith(b"\n"))
    return "generated" if len(sample) > 500 * lines else None
