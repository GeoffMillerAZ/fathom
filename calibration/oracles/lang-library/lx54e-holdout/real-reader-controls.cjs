'use strict';

// T103-R7: run the real product reader on fixture input and read its real output through the
// instrument's own native helpers and grading path. Usage: real-reader-controls.cjs <reader> <scratch-dir>
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const native = require('./native.cjs');
const { record } = require('./pairs.cjs');
const { gradeNodes } = require('./grade.cjs');
const { lx53cWithheld } = require('./protocol.cjs');

const [readerArg, scratchArg] = process.argv.slice(2);
if (!readerArg || !scratchArg) throw Error('usage: real-reader-controls.cjs <reader-binary> <scratch-dir>');
const reader = path.resolve(readerArg), scratch = path.resolve(scratchArg);
try { fs.accessSync(reader, fs.constants.X_OK); if (!fs.statSync(reader).isFile()) throw 0; }
catch { throw Error('the real reader is missing or not executable: ' + reader); }
const root = path.join(scratch, 'real-reader');
fs.rmSync(root, { recursive: true, force: true });
fs.mkdirSync(root, { recursive: true });

const plain = `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
}
export enum Color { Red, Green }
export function plain(a: number, b: number): number { return a + b; }
export const arrow = (x: number): number => x * 2;
export interface Shape { area(): number }
export type Id = string | number;
export const answer = 42;
`;
const ambient = 'declare const ambA: string;\ndeclare const ambB: number;\ndeclare const ambC: boolean;\n';
const fixtures = [['source-0-0.ts', plain], ['source-0-1.ts', ambient]];

// Build base as the real preflight does: native.list, record, the direct-program ambient variable sites.
const base = fixtures.map(([filename, text]) => {
  fs.writeFileSync(path.join(root, filename), text);
  const parsed = native.parse(filename, Buffer.from(text));
  assert.ok(parsed.sf, filename + ' parses natively');
  const entries = native.list(parsed.sf);
  const direct = e => e.shape === 'variable' && native.ts.isIdentifier(e.node.name) && e.statement?.parent === parsed.sf;
  const lx53c = entries.filter(e => direct(e) && native.isAmbient(e.node, parsed.sf)).map(e => record(e, parsed.sf, filename));
  const lx53cUniverse = entries.filter(direct).map(e => record(e, parsed.sf, filename));
  return { filename, shape: entries.filter(e => !e.reason).map(e => record(e, parsed.sf, filename)), lx53c, lx53cUniverse };
});
const shapeCount = item => item.shape.reduce((m, s) => (m[s.shape] = (m[s.shape] || 0) + 1, m), {});
assert.deepEqual(shapeCount(base[0]), { class: 1, method: 2, enum: 1, function: 1, 'function-variable': 1, interface: 1, type: 1, variable: 1 }, 'native eligible shapes in the plain fixture');
assert.deepEqual(shapeCount(base[1]), {}, 'ambient sites are not offered as shapes');
assert.equal(base[1].lx53c.length, 3, 'the ambient fixture holds 3 native ambient sites');

let graded = 0;
const stat = gradeNodes(base, { reader }, root, { minima: { b8: 300 }, cappedShapes: {} }, [], () => { graded++; });
// (a) every fixture file was graded through the real reader
assert.equal(graded, fixtures.length, 'every fixture file was graded');
// (b) exact offered and graded counts for the real output
assert.equal(stat.offered, 9, 'offered');
assert.equal(stat.graded, 9, 'graded');
assert.deepEqual(stat.shapes, { class: 1, method: 2, enum: 1, function: 1, 'function-variable': 1, interface: 1, type: 1, variable: 1 }, 'graded by shape');
// (c) no issue on real output
assert.deepEqual(stat.issues, {}, 'the real output reads with no issue');
// (d) the LX-53c side is withheld on the ambient fixture
assert.deepEqual(stat.lx53c, { state: 'withheld', reason: 'T101' });
assert.deepEqual(stat.lx53c, lx53cWithheld());
console.log('Real reader controls passed: the instrument read the real product output on fixture input.');
