'use strict';

const assert = require('node:assert/strict');
const native = require('./native.cjs');

const source = `namespace N {
  const hidden = 1;
  export const visible = 2;
}
const topLevel = 3;
`;
const parsed = native.parse('t66-control.ts', source);
assert.ok(parsed.sf, parsed.reason);
const variables = native.list(parsed.sf).filter(entry => entry.shape === 'variable');
const byName = new Map(variables.map(entry => [entry.name, entry]));
assert.deepEqual([...byName.keys()].sort(), ['hidden', 'topLevel', 'visible']);
assert.equal(byName.get('hidden').reason, 'unexported-namespace-variable');
assert.equal(byName.get('visible').reason, undefined);
assert.equal(byName.get('topLevel').reason, undefined);
console.log('T66 namespace-variable eligibility control passed');
