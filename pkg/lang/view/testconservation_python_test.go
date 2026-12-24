package view

import (
	"context"
	"reflect"
	"testing"
)

func pySources(old, new string) []TestSource {
	return []TestSource{{Path: "test_a.py", Old: []byte(old), New: []byte(new)}}
}

func pyRead(sources, context_ []TestSource) TestConservation {
	return readPythonTestConservation(context.Background(), sources, context_)
}

func noPyTests() TestConservation {
	return TestConservation{Removed: []TestPosition{}, Renamed: []TestMove{}, Skipped: []TestPosition{},
		Weakened: []TestAssertions{}, Unknown: []ReviewSectionUnknown{}}
}

func TestReadPythonTestConservationClasses(t *testing.T) {
	old := `import unittest
import pytest
from pytest import raises

def test_gone():
    assert 100

def test_old_name():
    assert 2

def test_skip():
    assert 3

def test_weak():
    assert 1
    with raises(ValueError):
        f()

class TestK:
    def test_in_class(self):
        assert 4

class Cases(unittest.TestCase):
    def test_unit(self):
        self.assertEqual(1, 1)
        self.assertTrue(1)

class TestInit:
    def __init__(self):
        pass
    def test_never(self):
        assert 5

if True:
    @pytest.mark.parametrize("x", [1, 2])
    def test_param(x):
        assert x

def helper():
    assert 6
`
	now := `import unittest
import pytest as pt

def test_new_name():
    assert 2

@pt.mark.xfail
def test_skip():
    assert 3

def test_weak():
    assert 1

class TestK:
    pytestmark = pt.mark.skipif(True, reason="r")

    def test_in_class(self):
        assert 4

class Cases(unittest.TestCase):
    def test_unit(self):
        self.assertEqual(1, 1)
`
	want := noPyTests()
	want.Removed = []TestPosition{{"test_a.py", 5, "test_gone"}, {"test_a.py", 36, "test_param"}}
	want.Renamed = []TestMove{{Old: TestPosition{"test_a.py", 8, "test_old_name"}, New: TestPosition{"test_a.py", 4, "test_new_name"}}}
	want.Skipped = []TestPosition{{"test_a.py", 8, "test_skip"}, {"test_a.py", 17, "TestK.test_in_class"}}
	want.Weakened = []TestAssertions{
		{TestPosition{"test_a.py", 11, "test_weak"}, 2, 1},
		{TestPosition{"test_a.py", 21, "Cases.test_unit"}, 2, 1},
	}
	if got := pyRead(pySources(old, now), nil); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestReadPythonTestConservationMovesAndUnknown(t *testing.T) {
	const one = "def test_one():\n    check(1)\n"
	// A body in an unchanged test file of the new tree is a move, not a removal.
	got := pyRead(pySources(one, ""), []TestSource{{Path: "sub/b_test.py", New: []byte("\ndef test_other():\n    check( 1 )  # c\n")}})
	want := noPyTests()
	want.Renamed = []TestMove{{Old: TestPosition{"test_a.py", 1, "test_one"}, New: TestPosition{"sub/b_test.py", 2, "test_other"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unchanged home: got %+v", got)
	}

	for name, c := range map[string]struct {
		sources, context []TestSource
		unknown          []ReviewSectionUnknown
	}{
		"syntax": {pySources(one, "def test_(:\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsUnparsed}}},
		"unread home": {pySources(one, ""), []TestSource{{Path: "test_b.py", NewUnread: "byte-limit"}},
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "old", Reason: TestsMoveUnread},
				{Path: "test_b.py", Side: "new", Reason: "byte-limit"}}},
		"own rules": {pySources(one, ""), []TestSource{{Path: "pyproject.toml", New: []byte("[tool.pytest.ini_options]\npython_functions = \"check_*\"\n")}},
			[]ReviewSectionUnknown{{Path: "pyproject.toml", Side: "new", Reason: TestsCollectionRules}}},
		"own rules ini": {pySources(one, ""), []TestSource{{Path: "setup.cfg", New: []byte("[tool:pytest]\npython_files = x_*.py\n")}},
			[]ReviewSectionUnknown{{Path: "setup.cfg", Side: "new", Reason: TestsCollectionRules}}},
		"base elsewhere": {pySources("class TestA(Base):\n    def test_x(self):\n        check()\n", "class TestA(Base):\n    pass\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "old", Reason: TestsBaseUnread}}},
		"maybe a test case": {pySources("class Things(Base):\n    def test_x(self):\n        check()\n", ""), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "old", Reason: TestsBaseUnread}}},
		"imported mark": {pySources("def test_x():\n    check()\n", "from .compat import needs\n\n@needs\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"imported module mark": {pySources("def test_x():\n    check()\n", "import compat\n\nneeds = compat.needs(3)\npytestmark = [needs]\n\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"known decorator": {pySources("import compat\n\n"+"@compat.needs\ndef test_x():\n    check()\n",
			"import compat\nfrom unittest.mock import patch\n\n@patch('a')\n"+"@compat.needs\ndef test_x():\n    check()\n"), nil, noPyTests().Unknown},
		"helper module": {[]TestSource{{Path: "base.py", Old: []byte("class Base:\n    def test_x(self):\n        check()\n"), New: []byte("")}}, nil,
			[]ReviewSectionUnknown{{Path: "base.py", Side: "old", Reason: TestsBaseUnread}}},
		"local decorator": {pySources("def test_x():\n    check()\n", "import pytest\n\ndef needs(f):\n    return pytest.mark.skipif(True, reason='r')(f)\n\n@needs\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"local decorator factory": {pySources("def test_x():\n    check()\n", "import compat\n\ndef needs(v):\n    return compat.mark(v)\n\nold = needs(3)\n\n@old\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"local decorator gains a skip": {pySources("import compat, pytest\n\ndef needs(f):\n    return compat.wrap(f)\n\n@needs\ndef test_x():\n    check()\n",
			"import compat, pytest\n\ndef needs(f):\n    pytest.skip()\n    return compat.wrap(f)\n\n@needs\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"local decorator read": {pySources("def test_x():\n    check()\n", "import functools\n\ndef logged(f):\n    @functools.wraps(f)\n    def inner():\n        print(f())\n    return inner\n\n@logged\ndef test_x():\n    check()\n"), nil,
			noPyTests().Unknown},
		"star mark": {pySources("def test_x():\n    check()\n", "from compat import *\n\n@needs\ndef test_x():\n    check()\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "new", Reason: TestsSkipUnread}}},
		"base gains a skip": {[]TestSource{{Path: "base.py", Old: []byte("class Base:\n    def test_x(self):\n        assert 1\n"), New: []byte("import pytest\n\nclass Base:\n    @pytest.mark.skip\n    def test_x(self):\n        assert 1\n")}}, nil,
			[]ReviewSectionUnknown{{Path: "base.py", Side: "old", Reason: TestsBaseUnread}}},
		"test file base loses an assertion": {pySources("class Base:\n    def test_x(self):\n        assert 1\n", "class Base:\n    def test_x(self):\n        pass\n"), nil,
			[]ReviewSectionUnknown{{Path: "test_a.py", Side: "old", Reason: TestsBaseUnread}}},
		"base untouched": {[]TestSource{{Path: "base.py", Old: []byte("class Base:\n    def test_x(self):\n        assert 1\n"), New: []byte("X = 1\n\nclass Base:\n    def test_x(self):\n        assert 1\n")}}, nil,
			noPyTests().Unknown},
	} {
		want := noPyTests()
		want.Unknown = c.unknown
		if got := pyRead(c.sources, c.context); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}
