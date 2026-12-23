#!/usr/bin/env python3
"""Module docstring with # no comment."""
# comment with "no string"
import os

PATH = r'\d+#' + b"x\"y" + u'é ü'  # trailing é


class Box:
    '''Doc.

    More.
    '''

    def show(self, width, items):
        head = f"a {width!r:>{width}} {{b}} {items['k']} c"
        deep = f"{f'{width}'}" f"""
line {width=} }} {{
"""
        fmt = rf"\d{width}{{2}}"
        return head, deep, fmt, "# not a comment", """triple
# inside"""
