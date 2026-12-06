"""The pinned grammar refusal reaches the native witness and stops grading."""
from pathlib import Path
import sys

from native_history import Stream
from prepare import document, snapshot

adapter = Stream([Path(sys.argv[1])])
native_valid_grammar_refused = b"def f[T = int](x: T):\n    return x\n\ndef f(x):\n    return x\n"
other = b"def f(x):\n    return x + 1\n"
try:
    before, symbols = snapshot(native_valid_grammar_refused, adapter)
    after, _ = snapshot(other, adapter)
    result = document("synthetic","grammar-control","sample.py",
        (before,symbols), snapshot(other,adapter))
    assert not before["refused"] and before["grammar"] == "grammar-error"
    assert before["unusable"] and symbols and not any(row["admitted"] for row in before["members"])
    assert after["grammar"] == "ok" and not after["unusable"]
    assert result["entries"] == [] and result["equal"] == []
    assert result["coverage_residuals"] == {"unusable-side": [2, 1]}
    print("CPython accepts a type-parameter default the pinned grammar rejects. The witness keeps its withheld member and blocks delta evaluation for that pair.")
finally:
    adapter.close()
