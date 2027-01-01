import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from lx40_closure_native import selection
from lx61_closures import tally


class JSClosures(unittest.TestCase):
    def setUp(self):
        paths = ['a.js', 'b.js', 'c.js', 'd.js']
        self.pin = dict(name='demo', commit='rev', files=len(paths), selectionSHA256=selection(paths))
        self.truth = dict(subject='demo', commit='rev', selected=paths, selection_sha256=selection(paths),
                          gaps={}, files={p: {'items': []} for p in paths})
        self.rows = [dict(path=p, tree_complete=False, closure_complete=False, has_truth=True,
                          native_items=0, lib_items=0, lib_only=[], native_only=[],
                          stoppers=[{'id': 'f:a.js', 'codes': ['external-unpinned'], 'class': 'may'}])
                     for p in paths]
        self.doc = dict(subject='demo', lang='js', deps_kinds=['embed', 'import'], files=self.rows)

    def test_file_codes_alone_and_native_agreement_are_different_counts(self):
        self.rows[1]['lib_items'] = 1
        self.rows[1]['lib_only'].append({'item': 'file:extra.js'})
        self.rows[2]['stoppers'].append({'id': 'f:y.js', 'class': 'may', 'codes': ['parse-error']})
        self.rows[3].update(stoppers=[], tree_complete=True, closure_complete=True)
        self.assertEqual(tally(self.pin, self.truth, self.doc), dict(
            selected=4, complete=1, tree_complete=1, tree_equal=1,
            stopped=3, alone=2, alone_equal=1, alone_tree_complete=0))

    def test_wrong_population_or_missing_truth_refused(self):
        for obj, key, value in [
            (self.truth, 'commit', 'other'), (self.truth, 'selected', ['x.js'] * 4),
            (self.truth, 'gaps', {'a.js': 'unknown'}), (self.doc, 'deps_kinds', ['import']),
            (self.doc, 'files', self.rows[1:] + [self.rows[1]]),
            (self.rows[1], 'has_truth', False), (self.rows[1], 'tree_complete', True),
            (self.rows[1], 'lib_items', 1), (self.rows[1], 'native_only', None)
        ]:
            with self.subTest(key=key):
                old, obj[key] = obj[key], value
                with self.assertRaises(ValueError):
                    tally(self.pin, self.truth, self.doc)
                obj[key] = old


if __name__ == '__main__':
    unittest.main()
