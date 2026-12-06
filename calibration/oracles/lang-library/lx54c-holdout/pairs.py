"""Serialize the delivered native comparison stream for the unchanged grader."""
import base64
import bisect
import json


def describe(src, decl):
    return dict(
        start=decl.start, end=decl.end,
        line=bisect.bisect_right(src.offsets, decl.start),
        end_line=bisect.bisect_right(src.offsets, decl.end - 1),
        name=decl.key[-1][1],
    )


def send(bar, path, old, new, selected):
    comparison = []
    for left, right in selected:
        native = {region: content == right.regions[region]
                  for region, content in left.regions.items()} if right else {}
        comparison.append(dict(
            shape=left.shape, before=describe(old, left),
            after=describe(new, right) if right else None,
            equal=native, decorated=left.decorated,
            span_changed=(old.src[left.start:left.end] != new.src[right.start:right.end]) if right else False,
        ))
    if not comparison and bar != "B8":
        return
    print(json.dumps(dict(
        bar=bar, path=path, before=base64.b64encode(old.src).decode(),
        after=base64.b64encode(new.src).decode() if new else None, comparisons=comparison,
    ), separators=(",", ":")))
