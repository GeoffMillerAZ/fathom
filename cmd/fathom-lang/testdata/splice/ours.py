import os
from shop import base
from shop import extra


class Cart:
    """A cart."""

    def add(self, item):
        return item, extra

    def drop(self, item):
        return None


def total(cart):
    return 0
