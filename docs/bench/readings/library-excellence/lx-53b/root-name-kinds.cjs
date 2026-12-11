'use strict';

// K1 compares native top-level declarations with their canonical reader kind.
// React refines functions and classes into these dialect-specific kinds.
const rootNameKinds = new Set([
  'JSClass', 'JSComponent', 'JSConst', 'JSEnum', 'JSField',
  'JSFunc', 'TSClass', 'TSEnum', 'TSInterface', 'TSType',
  'TSFunction', 'JSMethod',
]);

const specializedKinds = new Set(['JSHook', 'JSClassComponent']);
const siteKey = (pool, file, name) => `${pool}\0${file}\0${name}`;
function isCountableReaderSymbol(kind, pool, file, name, nativeNames, specializedSites) {
  if (specializedKinds.has(kind)) {
    const expectedKinds = specializedSites.get(siteKey(pool, file, name));
    return nativeNames.has(name) && expectedKinds?.has(kind) === true;
  }
  return rootNameKinds.has(kind);
}

module.exports = { rootNameKinds, siteKey, isCountableReaderSymbol };
