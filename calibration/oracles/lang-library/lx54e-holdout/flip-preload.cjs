'use strict';

// F194-R4 e, loaded with --require and outside the instrument's files: after the dry stage's plan writer
// closes private-plan.json, and before the plan is read back, one byte in the middle of the file is
// flipped in place. The file keeps its size, so only the read-back digest can see the change.
const fs = require('node:fs');
const path = require('node:path');

const open = fs.openSync, close = fs.closeSync;
const plans = new Map();
fs.openSync = function (file, flags, ...rest) {
  const fd = open.call(this, file, flags, ...rest);
  if (typeof file === 'string' && path.basename(file) === 'private-plan.json' && flags === 'wx') plans.set(fd, file);
  return fd;
};
fs.closeSync = function (fd) {
  const r = close.call(this, fd);
  const file = plans.get(fd);
  if (file !== undefined) {
    plans.delete(fd);
    const at = Math.floor(fs.statSync(file).size / 2), byte = Buffer.alloc(1);
    const rw = open(file, 'r+');
    try {
      if (fs.readSync(rw, byte, 0, 1, at) !== 1) throw Error('flip-preload: read failed');
      byte[0] ^= 0x01;
      if (fs.writeSync(rw, byte, 0, 1, at) !== 1) throw Error('flip-preload: write failed');
    } finally { close(rw); }
    process.stderr.write('flip-preload: flipped byte ' + at + ' of private-plan.json after close\n');
  }
  return r;
};
