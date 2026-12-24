import unittest

import pytest
from pytest import mark, raises

slow = mark.skipif(True, reason="slow")


def test_now_named():
    assert len("renamed") == 7


@mark.xfail
def test_skip_mark():
    assert 1 == 1


def test_skip_call():
    pytest.skip("later")
    assert 2 == 2


@slow
def test_alias():
    assert 3 == 3


def test_weakened():
    assert 4 == 4


@pytest.mark.parametrize("value", [1, 2])
def test_parametrized(value):
    assert value


if True:

    def test_under_if():
        pass


class Base:
    def test_inherited(self):
        assert 6 == 6


class TestChild(Base):
    def test_own(self):
        assert 8 == 8


class TestMarked:
    pytestmark = [pytest.mark.skip]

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

    @unittest.skip("later")
    def test_unit_skip(self):
        self.assertTrue(True)
