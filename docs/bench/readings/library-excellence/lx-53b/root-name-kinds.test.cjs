'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { rootNameKinds, siteKey, isCountableReaderSymbol } = require('./root-name-kinds.cjs');

test('K1 counts reader React refinements as their canonical top-level declarations', () => {
  assert.equal(rootNameKinds.has('JSHook'), false, 'hooks are admitted only at ruled T83 sites');
  assert.equal(rootNameKinds.has('JSClassComponent'), false, 'class components are admitted only at ruled T83 sites');
  const sites = new Map([
    [siteKey('pool', 'file.tsx', 'Widget'), new Set(['JSClassComponent'])],
    [siteKey('pool', 'hook.ts', 'useWidget'), new Set(['JSHook'])],
  ]);
  assert.equal(isCountableReaderSymbol('JSClassComponent', 'pool', 'file.tsx', 'Widget', new Set(['Widget']), sites), true);
  assert.equal(isCountableReaderSymbol('JSClassComponent', 'pool', 'other.tsx', 'Widget', new Set(['Widget']), sites), false);
  assert.equal(isCountableReaderSymbol('JSClassComponent', 'pool', 'file.tsx', 'Widget', new Set(), sites), false);
  assert.equal(isCountableReaderSymbol('JSHook', 'pool', 'hook.ts', 'useWidget', new Set(['useWidget']), sites), true);
  assert.equal(rootNameKinds.has('JSFunc'), true);
  assert.equal(rootNameKinds.has('JSClass'), true);
});
