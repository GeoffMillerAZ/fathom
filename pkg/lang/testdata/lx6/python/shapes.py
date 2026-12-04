"""Module docstring: binds to the module symbol."""
# A comment after the module docstring.

import functools


def plain():
    """Plain is a one-line docstring."""
    return 0


def multi_line():
    """Multi-line docstring,
    over several lines.
    """
    return 0


# A comment block above a def is not a docstring: it reads 0.
def hash_above():
    return 0


def comment_before_docstring():
    # A comment before the docstring does not stop it being the docstring.
    """Docstring after a comment."""
    return 0


def not_first():
    x = 1
    """A string that is not the first statement is not a docstring."""
    return x


@functools.lru_cache(maxsize=None)
def decorated():
    """Decorated has a decorator above it."""
    return 0


async def coroutine():
    """Coroutine is an async def with a docstring."""
    return 0


def one_line(): """One-line def with its docstring on the same line."""


class Widget:
    """Widget is a class docstring."""

    count = 0

    def method(self):
        """Method is a nested docstring."""
        return self.count

    def undocumented(self):
        return 0


def gap():

    """Gap: a blank line before the docstring does not stop it."""
    return 0


def raw_string():
    r"""Raw-string docstring."""
    return 0


def single_quoted():
    'Single-quoted docstring.'
    return 0


def f_string():
    f"""An f-string is not a docstring."""
    return 0


def bytes_doc():
    b"""A bytes literal is not a docstring."""
    return 0


def nested_outer():
    """Outer docstring."""

    def nested_inner():
        """Inner docstring."""
        return 0

    return nested_inner


def undocumented():
    return 0
