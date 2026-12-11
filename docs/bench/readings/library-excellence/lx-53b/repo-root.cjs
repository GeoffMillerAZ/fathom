'use strict';

const fs = require('node:fs');
const path = require('node:path');

function findRepoRoot(start) {
  let current = path.resolve(start);
  while (true) {
    if (fs.existsSync(path.join(current, 'go.mod'))) return current;
    const parent = path.dirname(current);
    if (parent === current) throw new Error(`cannot find go.mod above ${start}`);
    current = parent;
  }
}

module.exports = { findRepoRoot };
