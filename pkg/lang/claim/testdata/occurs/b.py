"""Module text about match and value."""

import os  # value comes from os


def match(value, type=None):
    """Return value
    or the case below.
    """
    match value:
        case _:
            text = f"path {os.sep!r:>{type}} and value {{value}}"
    return text, 'value', match
