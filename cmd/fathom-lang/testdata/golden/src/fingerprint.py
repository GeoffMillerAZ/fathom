from __future__ import annotations


class Counter:
    @classmethod
    def describe(cls, value: int) -> str:
        return f"{value = }"


default_count: int = 1
