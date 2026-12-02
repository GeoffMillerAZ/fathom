import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import lx40_closure_native as N


class RelativeImportGap(unittest.TestCase):
    def closure(self, files, rel, roots=('.',)):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d).resolve()
            for name, text in files.items():
                p = root / name
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text(text)
            return N.python_closure(root, list(roots), sorted(files), rel, set(sys.stdlib_module_names))

    def test_sibling_relative_import_without_package_is_a_gap(self):
        items, gap = self.closure({'d/main.py': 'x = 1\n', 'd/t.py': 'from .main import x\n'}, 'd/t.py')
        self.assertIsNone(items)
        self.assertEqual(gap, 'native-gap:unresolved-relative-import')

    def test_relative_import_inside_package_resolves(self):
        items, gap = self.closure({'p/__init__.py': '', 'p/a.py': 'from .b import y\n', 'p/b.py': 'y = 1\n'}, 'p/a.py')
        self.assertIsNone(gap)
        self.assertEqual(items, ['file:p/__init__.py', 'file:p/b.py'])


if __name__ == '__main__':
    unittest.main()
