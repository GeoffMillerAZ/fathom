'use strict';

// F209-R2 f, loaded with --require and outside the instrument's files. After the first complete read of
// LX54E_CHANGE_FILE (a readFileSync that returns, or a readSync on a descriptor opened on that file that
// reaches its end), the bytes LX54E_CHANGE_BYTES (latin1) are written once at LX54E_CHANGE_OFFSET. The file
// keeps its size. It makes the change no product call precedes: the prior plan of a carry proof between its
// first pass and its read again, and a capture file after the read that hashes it.
const fs = require('node:fs');
const path = require('node:path');

const target = path.resolve(process.env.LX54E_CHANGE_FILE || '');
const offset = Number(process.env.LX54E_CHANGE_OFFSET);
const bytes = Buffer.from(process.env.LX54E_CHANGE_BYTES || '', 'latin1');
const { openSync, readSync, readFileSync, closeSync, writeSync } = fs;
const watched = new Set();
let done = false;
function change(how) {
  if (done) return;
  done = true;
  const fd = openSync(target, 'r+');
  try {
    if (writeSync(fd, bytes, 0, bytes.length, offset) !== bytes.length) throw Error('change-preload: short write');
  } finally { closeSync(fd); }
  process.stderr.write('change-preload: changed ' + bytes.length + ' bytes at ' + offset + ' of ' + path.basename(target) + ' after ' + how + '\n');
}
const isTarget = file => typeof file === 'string' && path.resolve(file) === target;
fs.openSync = function (file, ...rest) {
  const fd = openSync.call(this, file, ...rest);
  if (isTarget(file)) watched.add(fd);
  return fd;
};
fs.readSync = function (fd, ...rest) {
  const n = readSync.call(this, fd, ...rest);
  if (n === 0 && watched.has(fd)) change('a read reached its end');
  return n;
};
fs.closeSync = function (fd) {
  watched.delete(fd);
  return closeSync.call(this, fd);
};
fs.readFileSync = function (file, ...rest) {
  const result = readFileSync.call(this, file, ...rest);
  if (isTarget(file)) change('readFileSync');
  return result;
};
