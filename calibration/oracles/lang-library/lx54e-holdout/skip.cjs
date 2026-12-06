'use strict';

// ADR-021, ADR-048 §7 and LB-F10, restricted to the JS/TS dialects
// selected by these instruments. All lengths and cutoffs are in bytes.
function predictedSkip(bytes) {
  if (bytes.subarray(0,8000).includes(0)) return 'binary';
  if (bytes.length > 2*1024*1024) return 'oversize';
  if (!bytes.length) return null;

  const marker = /code generated [^\n]*\bdo not edit\b/i;
  const lineComment = /^[ \t]*\/\//;
  for (const line of bytes.toString('latin1').split('\n',3)) {
    if (lineComment.test(line) && marker.test(line)) return 'generated';
  }
  for (const line of bytes.subarray(0,2048).toString('latin1').split('\n')) {
    if (/^[ \t]*(?:\/\/|\/\*|\*)/.test(line) &&
        (/@generated\b/.test(line) || marker.test(line))) return 'generated';
  }

  const sample = bytes.subarray(0,65536);
  let lines = sample.at(-1) === 10 ? 0 : 1;
  for (const byte of sample) if (byte === 10) lines++;
  return sample.length > 500*lines ? 'generated' : null;
}

module.exports = { predictedSkip };
