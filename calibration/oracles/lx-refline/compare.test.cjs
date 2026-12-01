const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const {compare} = require('./compare.cjs');

test('pair same-line multiplicity within each identifiable physical owner', t => {
    const subject = fs.mkdtempSync(path.join(os.tmpdir(), 'lx10-compare-'));
    t.after(() => fs.rmSync(subject, {recursive: true}));
    const file = 'sample.c';
    fs.writeFileSync(path.join(subject, file), [
        'void a() {',
        '  g(); g();',
        '  g();',
        '}',
        'void b() {',
        '  g();',
        '}',
        'void duplicate() {',
        '  g();',
        '}',
        'void duplicate() {',
        '  g();',
        '}',
    ].join('\n'));
    const symbol = (key, line) => ({key, name: key, line, end_line: line + (line === 1 ? 3 : 2)});
    const ref = (from, to, lines) => ({from, to, lines});
    const publicRead = path.join(subject, 'public.jsonl');
    fs.writeFileSync(publicRead, JSON.stringify({path: file, result: {
        symbols: [symbol('a', 1), symbol('b', 5), symbol('duplicate', 8), symbol('duplicate', 11)],
        references: [ref('a', 'g', [2, 2, 2]), ref('b', 'g', [6]), ref('duplicate', 'g', [9, 12])],
    }}) + '\n');
    const oracle = path.join(subject, 'native.json');
    const site = (line, col) => ({path: file, name: 'g', line, col, class: 'resolved'});
    fs.writeFileSync(oracle, JSON.stringify({call_sites: [
        site(2, 3), site(2, 8), site(3, 3), site(6, 3), site(9, 3), site(12, 3),
    ]}));
    const report = compare({kind: 'clang', subject, publicRead, oracle});
    assert.equal(report.matched, 3);
    assert.equal(report.nativePaired, 4);
    assert.equal(report.publicPaired, 4);
    assert.equal(report.comparableEdges, 2);
    assert.equal(report.exactComparableFiles, 0);
    assert.equal(report.exclusions['native ambiguous or missing lexical owner: resolved'], 2);
    assert.equal(report.exclusions['public ambiguous or missing owner'], 2);
    assert.deepEqual(report.rows.map(({line, reason}) => [line, reason]), [
        [2, 'public multiplicity exceeds native on line'],
        [3, 'native occurrence has no public site on line'],
    ]);
});

test('unreported recovery keeps a comparable native occurrence in recall', t => {
    const subject = fs.mkdtempSync(path.join(os.tmpdir(), 'lx10-missing-'));
    t.after(() => fs.rmSync(subject, {recursive: true}));
    const file = 'sample.cpp';
    const publicRead = path.join(subject, 'public.jsonl');
    const oracle = path.join(subject, 'oracle.json');
    const presence = path.join(subject, 'presence.jsonl');
    fs.writeFileSync(path.join(subject, file), 'void f() {\n  g();\n  h();\n}\n');
    fs.writeFileSync(publicRead, JSON.stringify({path: file, result: {
        symbols: [{key: 'f', name: 'f', line: 1, end_line: 4}],
        references: [{from: 'f', to: 'recovered.g', line: 0}, {from: 'f', to: 'h', line: 3, lines: [3]},
            {from: 'f', to: 'v.', line: 0}],
    }}) + '\n');
    fs.writeFileSync(oracle, JSON.stringify({call_sites: ['g', 'h'].map((name, i) =>
        ({path: file, name, line: i + 2, col: 3, class: 'resolved'}))}));
    fs.writeFileSync(presence, [
        {path: file, edge: 0, kind: 'no_line'},
        {path: file, edge: 2, kind: 'no_line'},
        {no_line: 2},
    ].map(JSON.stringify).join('\n'));
    const report = compare({kind: 'clang', subject, publicRead, oracle, presence});
    assert.equal(report.publicPaired, 1);
    assert.equal(report.nativePaired, 2);
    assert.equal(report.precision, 1);
    assert.equal(report.recall, 0.5);
    assert.equal(report.rows[0].reason, 'native occurrence has no public site on line');
    assert.deepEqual(report.locationAvailability, {
        'comparable edge, recovery not reported': 1,
        'no comparable written callee key': 1,
    });
});

test('a shared nested boundary cannot earn a match for the wrong owner', t => {
    const subject = fs.mkdtempSync(path.join(os.tmpdir(), 'lx10-boundary-'));
    t.after(() => fs.rmSync(subject, {recursive: true}));
    const file = 'sample.js';
    const publicRead = path.join(subject, 'public.jsonl');
    const oracle = path.join(subject, 'native.json');
    fs.writeFileSync(path.join(subject, file), [
        'function Outer() {',
        '  G(); function Inner() {',
        '    H();',
        '  }; G();',
        '}',
    ].join('\n'));
    fs.writeFileSync(publicRead, JSON.stringify({path: file, result: {
        symbols: [{key: 'Outer', name: 'Outer', line: 1, end_line: 5},
            {key: 'Inner', name: 'Inner', line: 2, end_line: 4}],
        references: [{from: 'Inner', to: 'G', lines: [2, 4]},
            {from: 'Inner', to: 'H', lines: [3]}],
    }}) + '\n');
    const site = (name, line, col) => ({path: file, name, line, col, class: 'resolved'});
    fs.writeFileSync(oracle, JSON.stringify({call_sites: [
        site('G', 2, 3), site('G', 4, 6), site('H', 3, 5),
    ]}));
    const report = compare({kind: 'clang', subject, publicRead, oracle});
    assert.equal(report.matched, 1);
    assert.equal(report.nativePaired, 1);
    assert.equal(report.publicPaired, 1);
    assert.equal(report.comparableEdges, 1);
    assert.equal(report.exclusions['native ambiguous or missing lexical owner: resolved'], 2);
    assert.equal(report.exclusions['public sites with uncertain native owner'], 2);
});
