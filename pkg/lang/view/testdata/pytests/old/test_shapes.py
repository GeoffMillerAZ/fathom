import unittest

import pytest
from pytest import mark, raises

slow = mark.skipif(True, reason="slow")


def test_removed():
    assert len("removed") == 7


def test_renamed():
    assert len("renamed") == 7


def test_moved():
    assert len("moved") == 5


def test_skip_mark():
    assert 1 == 1


def test_skip_call():
    assert 2 == 2


def test_alias():
    assert 3 == 3


def test_weakened():
    assert 4 == 4
    with raises(ValueError):
        int("x")


@pytest.mark.parametrize("value", [1, 2])
def test_parametrized(value):
    assert value
    assert value > 0


if True:

    def test_under_if():
        assert 5 == 5


class Base:
    def test_inherited(self):
        assert 6 == 6
        assert 7 == 7


class TestChild(Base):
    def test_own(self):
        assert 8 == 8


class TestMarked:
    def test_in_class(self):
        assert 9 == 9


class TestInit:
    def __init__(self):
        pass

    def test_not_collected(self):
        assert 0


class Cases(unittest.TestCase):
    def test_unit(self):
        self.assertEqual(10, 10)
        self.assertTrue(True)

    def test_unit_skip(self):
        self.assertTrue(True)
