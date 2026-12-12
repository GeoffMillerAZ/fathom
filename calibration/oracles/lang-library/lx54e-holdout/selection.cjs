'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const { createHash } = require('node:crypto');

const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const git = (root, ...args) => execFileSync('git', ['--no-pager', '-C', root, ...args], { maxBuffer: 128 * 1024 * 1024 });
const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

function readManifest(filename) {
  const bytes = fs.readFileSync(filename);
  const doc = JSON.parse(bytes);
  if (!Array.isArray(doc.subjects) || !doc.subjects.length) throw Error('manifest needs at least one subject');
  const roots = new Set();
  for (const subject of doc.subjects) {
    if (typeof subject.root !== 'string' || !/^[0-9a-f]{40}$/.test(subject.commit)) throw Error('invalid pin');
    if (subject.pathSHA256 !== undefined && !/^[0-9a-f]{64}$/.test(subject.pathSHA256)) throw Error('invalid selection digest');
    if (subject.paths !== undefined && (!Array.isArray(subject.paths) || subject.paths.some(p=>typeof p!=='string') ||
        new Set(subject.paths).size !== subject.paths.length)) throw Error('invalid exact path selection');
    if (Object.keys(subject).some(k => !['root', 'commit', 'pathSHA256', 'paths'].includes(k))) throw Error('unknown pin property');
    const root = fs.realpathSync(path.resolve(path.dirname(filename), subject.root));
    if (roots.has(root)) throw Error('duplicate subject checkout');
    roots.add(root);
    subject.root = root;
    if (git(root, 'rev-parse', 'HEAD').toString().trim() !== subject.commit) throw Error('checkout does not match peeled pin');
  }
  return { subjects: doc.subjects, sha256: sha(bytes) };
}

function selection(subject) {
  const listing = git(subject.root, 'ls-tree', '--full-tree', '-rz', subject.commit);
  const files = [];
  let at = 0;
  while (at < listing.length) {
    const end = listing.indexOf(0, at);
    const tab = listing.indexOf(9, at);
    if (end < 0 || tab < at || tab > end) throw Error('malformed Git tree receipt');
    const [mode, type, blob] = listing.subarray(at, tab).toString('ascii').split(' ');
    const rawPath = listing.subarray(tab + 1, end);
    at = end + 1;
    const ascii = rawPath.toString('latin1');
    const ext = ascii.match(/(?<!\.d)\.(ts|mts|cts)$/)?.[1];
    if (!ext || ascii.split('/').includes('node_modules')) continue;
    let logical;
    let reason;
    try { logical = utf8.decode(rawPath); }
    catch { reason = 'invalid-utf8-filename'; }
    if (type !== 'blob' || !['100644', '100755'].includes(mode)) reason ||= 'non-regular-tracked-entry';
    if (!/^[0-9a-f]{40}$/.test(blob)) throw Error('malformed Git object identity');
    files.push({ rawPath, logical, ext, blob, reason });
  }
  files.sort((a, b) => Buffer.compare(a.rawPath, b.rawPath));
  if (subject.paths !== undefined) {
    const requested=new Set(subject.paths);
    const matched=files.filter(file=>file.logical!==undefined&&requested.has(file.logical));
    if(matched.length!==requested.size) throw Error('exact path selection is not present as regular tracked TypeScript files');
    const ordered=[...subject.paths].sort((a,b)=>Buffer.compare(Buffer.from(a),Buffer.from(b)));
    if(ordered.some((p,i)=>p!==subject.paths[i])) throw Error('exact path selection must be byte-sorted');
    files.splice(0,files.length,...matched);
  }
  const hash = createHash('sha256');
  for (const file of files) hash.update(file.rawPath).update('\0');
  const digest = hash.digest('hex');
  if (subject.pathSHA256 && subject.pathSHA256 !== digest) throw Error('tracked selection differs from registered digest');
  return { files, digest };
}

function blob(root, oid) {
  const raw = git(root, 'cat-file', 'blob', oid);
  const actual = createHash('sha1').update('blob ' + raw.length + '\0').update(raw).digest('hex');
  if (actual !== oid) throw Error('Git blob verification failed');
  return raw;
}

module.exports = { readManifest, selection, blob, sha };
