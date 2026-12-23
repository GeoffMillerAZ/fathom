import functools

LIMIT = 10


class Cart:
    """Lines."""

    kind = "cart"

    def __init__(self):
        self.lines = []

    @functools.cached_property
    def total(self):
        return 0

    class Meta:
        name = "c"


def price():
    def inner():
        return 1

    return inner()


if LIMIT:

    def tax():
        return 2
