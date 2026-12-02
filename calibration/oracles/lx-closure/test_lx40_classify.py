import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import lx40_classify as C


def arc(src, target, kind='import', line=1, raw='', res='file'):
    return {'from': src, 'target': target, 'kind': kind, 'line': line, 'raw': raw, 'res': res}


class Rules(unittest.TestCase):
    def ctx(self, root='.', **kw):
        base = {'ignored': set(), 'excluded_dirs': set(), 'alt': set(), 'guards': C.Guards(root),
                'native_with_seed': set()}
        base.update(kw)
        return base

    def classify(self, lang, items, **kw):
        f = {'path': 'a/seed.py', 'lib_only': [{'item': k, 'in': v} for k, v in items.items()]}
        return C.classify_file(lang, f, self.ctx(**kw))

    def test_rc1_config_ref(self):
        r = self.classify('ts', {'file:tsconfig.json': [arc('f:a/x.ts', 'f:tsconfig.json', 'config-ref', 0)]})
        self.assertEqual(r['file:tsconfig.json'], 'RC1')

    def test_rc2_expansion(self):
        r = self.classify('go', {'file:README.md': [arc('d:a/', 'f:README.md', 'expansion', 0)]})
        self.assertEqual(r['file:README.md'], 'RC2')

    def test_rc3_go_ignored_source(self):
        r = self.classify('go', {'dir:z': [arc('f:a/ign.go', 'd:z/')]}, ignored={'a/ign.go'})
        self.assertEqual(r['dir:z'], 'RC3')

    def test_rc3_go_cgo_alt_context(self):
        r = self.classify('go', {'dir:z': [arc('f:a/x.go', 'd:z/')]}, alt={'dir:z'})
        self.assertEqual(r['dir:z'], 'RC3')

    def test_rc4_triple_slash_and_declaration(self):
        r = self.classify('ts', {'file:a/t.ts': [arc('f:a/x.ts', 'f:a/t.ts', 'config-ref', 3)],
                                 'file:a/g.d.ts': [arc('f:a/x.ts', 'f:a/g.d.ts', 'import', 2)]})
        self.assertEqual(r, {'file:a/t.ts': 'RC4', 'file:a/g.d.ts': 'RC4'})

    def test_rc5_parent_init(self):
        r = self.classify('py', {'file:p/__init__.py': [arc('f:p/q.py', 'f:p/__init__.py', raw='.')]},
                          native_with_seed={'file:p/q.py'})
        self.assertEqual(r['file:p/__init__.py'], 'RC5')

    def test_rc7_bare_specifier_local(self):
        r = self.classify('py', {'file:m.py': [arc('f:a/seed.py', 'f:m.py', raw='m')]})
        self.assertEqual(r['file:m.py'], 'RC7')

    def test_rc8_python_guards(self):
        src = ('from typing import TYPE_CHECKING\nif TYPE_CHECKING:\n    from . import b\n'
               'try:\n    from . import c\nexcept ImportError:\n    pass\nfrom . import d\n')
        self.assertEqual(sorted(C.python_guarded_lines(src)), [3, 5, 7])

    def test_rc8_js_try(self):
        src = 'const a = require("./a");\ntry {\n  const b = require("./b");\n} catch (e) {\n  const c = require("./c");\n}\nconst d = require("./d");\n'
        self.assertEqual(sorted(C.js_try_lines(src)), [2, 3, 4, 5])

    def test_rc8_end_to_end(self):
        with tempfile.TemporaryDirectory() as d:
            Path(d, 'a').mkdir()
            Path(d, 'a/seed.py').write_text('try:\n    from . import b\nexcept ImportError:\n    pass\n')
            f = {'path': 'a/seed.py', 'lib_only': [{'item': 'file:a/b.py', 'in': [arc('f:a/seed.py', 'f:a/b.py', line=2, raw='.')]}]}
            self.assertEqual(C.classify_file('py', f, self.ctx(d))['file:a/b.py'], 'RC8')

    def test_unclassified_is_a_miss(self):
        r = self.classify('py', {'file:q.py': [arc('f:a/seed.py', 'f:q.py', raw='.q', line=1)]})
        self.assertIsNone(r['file:q.py'])

    def test_inheritance_from_explained_source(self):
        r = self.classify('ts', {'file:cfg.json': [arc('f:a/x.ts', 'f:cfg.json', 'config-ref', 0)],
                                 'file:b.ts': [arc('f:cfg.json', 'f:b.ts', 'import', 4, raw='.b')]})
        self.assertEqual(r['file:b.ts'], 'RC1')

    def test_one_unexplained_arc_is_a_miss(self):
        r = self.classify('ts', {'file:t.d.ts': [arc('f:a/x.ts', 'f:t.d.ts'), arc('f:a/y.ts', 'f:t.d.ts')],
                                 'file:c.ts': [arc('f:a/x.ts', 'f:c.ts', raw='.c'), arc('f:a/y.ts', 'f:c.ts', 'config-ref', 5)]})
        self.assertEqual(r['file:t.d.ts'], 'RC4')
        self.assertIsNone(r['file:c.ts'])

    def test_native_only(self):
        f = {'path': 'p/seed.py', 'native_members': ['file:p/__init__.py', 'file:p/m.py']}
        r = C.classify_native_only('py', ['file:p/__init__.py', 'file:p/m.py'], f)
        self.assertEqual(r, {'file:p/__init__.py': 'RC5', 'file:p/m.py': None})

    def test_rc5_requires_proper_ancestor(self):
        f = {'path': 'q/seed.py', 'native_members': ['file:p/__init__.py']}
        r = C.classify_native_only('py', ['file:p/__init__.py'], f)
        self.assertEqual(r, {'file:p/__init__.py': None})

    def test_pending_cycle_is_a_miss(self):
        r = self.classify('py', {'file:a.py': [arc('f:b.py', 'f:a.py', raw='.a')],
                                 'file:b.py': [arc('f:a.py', 'f:b.py', raw='.b')]})
        self.assertEqual(r, {'file:a.py': None, 'file:b.py': None})


if __name__ == '__main__':
    unittest.main()
