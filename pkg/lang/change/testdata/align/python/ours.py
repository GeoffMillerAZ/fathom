import functools

LIMIT = 20


class Cart:
    """Lines."""

    kind = "cart"

    def __init__(self):
        self.lines = []

    @functools.property
    def total(self):
        return 0

    class Meta:
        name = "c"


def price():
    def inner():
        return 3

    return inner()


if LIMIT:

    def tax():
        return 4
