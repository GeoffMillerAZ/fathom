'use strict';

// The private plan's one frame definition (F208, F209-R1 and R5), used by the dry stage's writer in
// holdout.cjs and by the reader in grade.cjs. No code reached by a run, a regrade or a carry proof holds the
// plan, a section of it or a whole capture file as one string.
//
// Frame. The writer's literal frame bytes, with no white space, no escaped spelling of a frame key and
// exactly one final line feed:
//   {"version":V,"manifest":V,"runtime":V,"instrument":V,"subjects":[V,...],"inputDigests":{K:V,...},
//   "nativeFacts":{K:V,...},"bars":{"b2":[V,...],"b3":[V,...],"b5":[V,...],"b6":[V,...]},"base":[V,...],
//   "cappedShapes":{"b2":V,"b3":V,"b5":V,"b6":V,"b8":V}}LF
// K is one JSON string token. V is one element, the bytes up to the next comma or closing bracket at depth 0
// outside strings, decoded as UTF-8 with replacement (as JSON.parse of the whole file decodes it) and handed
// whole to JSON.parse. No repeated key in inputDigests or nativeFacts, and the nativeFacts key sequence as
// written equals the inputDigests key sequence as written. cappedShapes holds the keys b2, b3, b5, b6 and b8
// in that order, as cappedShapes() in holdout.cjs builds them. Nothing deeper is checked.
//
// Reading. Pass A reads the file once in chunks, keeps its SHA-256 and size, matches the frame and parses
// every element once. It keeps the scalars, subjects, inputDigests, cappedShapes, the frozen-population
// digests, each bar's path order, the selected-file set, the non-control base index, and a raw SHA-256 of
// every range that is read again: each nativeFacts element, and each grain of 24 elements of a bar or of
// base. Pass B reads such a range again from the same descriptor and compares its bytes with that digest
// before any value from it is used (F209-R2). A range that changed stops the stage with a reason that names
// the stage and the section.
const fs = require('node:fs');
const { createHash } = require('node:crypto');

const GRAIN = 24;
const CHUNK = 8 * 1024 * 1024;
const BARS = Object.freeze(['b2', 'b3', 'b5', 'b6']);
const CAPS = Object.freeze(['b2', 'b3', 'b5', 'b6', 'b8']);
const FRAME = Object.freeze([
  { key: 'version', kind: 'value' },
  { key: 'manifest', kind: 'value' },
  { key: 'runtime', kind: 'value' },
  { key: 'instrument', kind: 'value' },
  { key: 'subjects', kind: 'array' },
  { key: 'inputDigests', kind: 'object' },
  { key: 'nativeFacts', kind: 'object' },
  { key: 'bars', kind: 'keyed', keys: BARS, inner: 'array' },
  { key: 'base', kind: 'array' },
  { key: 'cappedShapes', kind: 'keyed', keys: CAPS, inner: 'value' },
]);
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const COMMA = 44, QUOTE = 34, BACKSLASH = 92, LF = 10;
const space = c => c === 0x20 || c === 0x09 || c === 0x0a || c === 0x0d;

// ---- Writer ----

// put(string|Buffer) receives the plan's bytes in order. sections[key] is, by kind: a value; an iterable of
// values (an array section), or a function that writes the section's interior itself (a bar copied from its
// spool); an iterable of [key, value] (an object section); an object with exactly the frame's keys in order
// (a keyed section). Each element is one JSON.stringify call, so the bytes equal JSON.stringify of the whole.
function writeFrame(put, sections) {
  put('{');
  FRAME.forEach((field, i) => {
    put((i ? ',' : '') + JSON.stringify(field.key) + ':');
    writeField(put, field, sections[field.key]);
  });
  put('}\n');
}
function writeField(put, field, source) {
  if (field.kind === 'value') {
    const text = JSON.stringify(source);
    if (typeof text !== 'string') throw Error('the plan frame value ' + field.key + ' does not serialize');
    put(text);
  } else if (field.kind === 'array') {
    put('[');
    if (typeof source === 'function') source(put);
    else {
      let i = 0;
      for (const value of source) {
        const text = JSON.stringify(value);
        put((i++ ? ',' : '') + (text === undefined ? 'null' : text));
      }
    }
    put(']');
  } else if (field.kind === 'object') {
    put('{');
    let i = 0;
    for (const [key, value] of source) {
      const text = JSON.stringify(value);
      if (text === undefined) continue;
      put((i++ ? ',' : '') + JSON.stringify(key) + ':' + text);
    }
    put('}');
  } else {
    if (JSON.stringify(Object.keys(source)) !== JSON.stringify(field.keys)) throw Error('the plan frame keys of ' + field.key + ' differ');
    put('{');
    field.keys.forEach((key, i) => {
      put((i ? ',' : '') + JSON.stringify(key) + ':');
      writeField(put, { key: field.key + '.' + key, kind: field.inner }, source[key]);
    });
    put('}');
  }
}

// ---- Reader, pass A ----

const frameError = (at, what) => Error('the private plan does not match the sealed frame at byte ' + at + ': ' + what);
class PlanChanged extends Error {
  constructor(stage, section, detail) {
    super('the private plan changed between reads (stage ' + stage + ', section ' + section + (detail ? ', ' + detail : '') + ')');
    this.stage = stage;
    this.section = section;
  }
}

// One sequential pass over the descriptor. Every readSync is positional and a return of 0 is the end of the
// file. Each chunk is a new buffer, so an element's bytes stay valid while it is being collected.
class Scanner {
  constructor(fd, chunk) {
    this.fd = fd; this.chunk = chunk; this.buf = Buffer.alloc(0); this.i = 0; this.n = 0; this.base = 0;
    this.hash = createHash('sha256'); this.done = false;
  }
  at() { return this.base + this.i; }
  refill() {
    if (this.done) return false;
    const from = this.base + this.n, buf = Buffer.allocUnsafe(this.chunk);
    const n = fs.readSync(this.fd, buf, 0, this.chunk, from);
    if (n === 0) { this.done = true; return false; }
    const bytes = buf.subarray(0, n);
    this.hash.update(bytes);
    this.buf = bytes; this.base = from; this.i = 0; this.n = n;
    return true;
  }
  byte() {
    if (this.i >= this.n && !this.refill()) return -1;
    return this.buf[this.i++];
  }
  unread() { this.i--; }
  literal(text) {
    for (let k = 0; k < text.length; k++) {
      const at = this.at();
      if (this.byte() !== text.charCodeAt(k)) throw frameError(at, 'expected ' + JSON.stringify(text.slice(k)));
    }
  }
  // One JSON string token, then the colon. Returns its decoded value and its bytes as written.
  key() {
    const start = this.at();
    if (this.byte() !== QUOTE) throw frameError(start, 'expected a key');
    const parts = [Buffer.from('"')];
    let escaped = false;
    for (;;) {
      if (this.i >= this.n && !this.refill()) throw frameError(this.at(), 'the plan ends inside a key');
      const buf = this.buf, n = this.n, from = this.i;
      let i = from, closed = false;
      for (; i < n; i++) {
        const c = buf[i];
        if (escaped) escaped = false;
        else if (c === BACKSLASH) escaped = true;
        else if (c === QUOTE) { closed = true; break; }
      }
      parts.push(buf.subarray(from, closed ? i + 1 : i));
      this.i = closed ? i + 1 : i;
      if (closed) break;
    }
    const bytes = Buffer.concat(parts);
    this.literal(':');
    return { value: decode(bytes, start, 'a key'), written: bytes.toString('latin1') };
  }
  // One element up to its terminator, which is consumed and returned.
  element(section) {
    if (this.i >= this.n) this.refill();
    const start = this.at(), parts = [];
    let inString = false, escaped = false, depth = 0;
    for (;;) {
      if (this.i >= this.n && !this.refill()) throw frameError(this.at(), 'the plan ends inside ' + section);
      const buf = this.buf, n = this.n, from = this.i;
      let i = from;
      for (; i < n; i++) {
        const c = buf[i];
        if (inString) {
          if (escaped) escaped = false;
          else if (c === BACKSLASH) escaped = true;
          else if (c === QUOTE) inString = false;
          continue;
        }
        if (c === QUOTE) inString = true;
        else if (c === 123 || c === 91) depth++;
        else if (c === 125 || c === 93) { if (depth === 0) break; depth--; }
        else if (c === COMMA && depth === 0) break;
      }
      parts.push(buf.subarray(from, i));
      if (i < n) {
        this.i = i + 1;
        const bytes = parts.length === 1 ? parts[0] : Buffer.concat(parts);
        if (bytes.length && (space(bytes[0]) || space(bytes[bytes.length - 1]))) throw frameError(start, 'white space in the frame around ' + section);
        return { bytes, start, end: this.base + i, term: buf[i] };
      }
      this.i = n;
    }
  }
}

// Decoded as JSON.parse(buffer) decodes the whole file: UTF-8 with replacement, never fatal (F209-R1 a).
function decode(bytes, at, section) {
  let text;
  try { text = bytes.toString('utf8'); }
  catch { throw Error('the private plan holds an element too large to read in ' + section + ' at byte ' + at); }
  try { return JSON.parse(text); }
  catch (error) {
    if (error instanceof SyntaxError) throw Error('the private plan is not valid JSON in ' + section + ' at byte ' + at + ': ' + error.message);
    throw Error('the private plan holds an element too large to read in ' + section + ' at byte ' + at);
  }
}

function list(s, closer, withKeys, section, handle) {
  const first = s.byte();
  if (first === closer) return;
  if (first === -1) throw frameError(s.at(), 'the plan ends inside ' + section);
  s.unread();
  for (let index = 0; ; index++) {
    const key = withKeys ? s.key() : null;
    const el = s.element(section);
    handle(el, index, key);
    if (el.term === COMMA) continue;
    if (el.term === closer) return;
    throw frameError(el.end, 'a closing bracket that does not close ' + section);
  }
}

// An array section read again in grains of GRAIN elements. Each grain's raw bytes are hashed in pass A.
class Section {
  constructor(view, name, label) {
    this.view = view; this.name = name; this.label = label;
    this.grains = []; this.count = 0; this.frozenHash = createHash('sha256').update('['); this.grain = null;
    this.pathsError = null; this.pathOrder = null;
    this.baseByPath = new Map();
  }
  add(el, value) {
    if (this.count % GRAIN === 0) {
      this.close();
      this.grain = { start: el.start, end: el.end, items: 0, hash: createHash('sha256') };
    } else this.grain.hash.update(','); // the one byte between two elements of a grain
    this.grain.hash.update(el.bytes);
    this.grain.end = el.end;
    this.grain.items++;
    this.frozenHash.update((this.count ? ',' : '') + JSON.stringify(value));
    this.count++;
  }
  close() {
    if (!this.grain) return;
    const { start, end, items, hash } = this.grain;
    this.grains.push({ start, end, items, sha256: hash.digest('hex') });
    this.grain = null;
  }
  finish() {
    this.close();
    this.frozen = { items: this.count, sha256: this.frozenHash.update(']').digest('hex') };
    this.frozenHash = null;
  }
  // The first-appearance order of [p.a.file, p.b.file], as [...new Set(pairs.flatMap(...))] gives it.
  get paths() {
    if (this.pathsError) throw this.pathsError;
    return this.pathOrder;
  }
  *[Symbol.iterator]() {
    for (let g = 0; g < this.grains.length; g++) yield* this.view.grainAt(this, g);
  }
  *batches(size) {
    if (size !== GRAIN) throw Error('a plan section is read in batches of ' + GRAIN);
    for (let g = 0; g < this.grains.length; g++) yield this.view.grainAt(this, g);
  }
}

// nativeFacts by file name, answered as nativeFacts[file] answers it on the parsed object (F209-R1 c): an own
// key reads its element again and checks it; any other name gives what a plain object inherits.
class FactsIndex {
  constructor(view) { this.view = view; this.entries = new Map(); }
  lookup(name) {
    const key = String(name);
    const entry = this.entries.get(key);
    return entry ? this.view.elementAt(entry, 'nativeFacts') : ({})[key];
  }
}

class PlanView {
  constructor(fd, stage, baseLabel) {
    this.fd = fd; this.stage = stage;
    this.subjects = [];
    this.inputDigests = {};
    this.nativeFacts = new FactsIndex(this);
    this.bars = Object.fromEntries(BARS.map(bar => [bar, new Section(this, bar, 'bars.' + bar)]));
    this.base = new Section(this, 'base', baseLabel);
    this.cappedShapes = {};
    this.deferred = null;          // the first failure of the unfrozen-file checks, thrown by run in today's place
    this.selectedSet = new Set();  // the files applyCampaignResourceGuard selects
    this.barsSelectedError = null;
    this.baseFilterError = null;   // the first throw of base.filter(item=>!item.control)
    this.baseIndex = new Map();    // non-control filename to its element index, the last one winning
    this.nonControlCount = 0;
    this.eligibleBaseNames = new Set();
    this.baseEvidenceFiles = [];
    this.pairBaseRecords = [];
    this.pairBasesByPath = new Map();
    this.cache = null;
  }
  get selected() {
    if (this.baseFilterError) throw this.baseFilterError;
    if (this.barsSelectedError) throw this.barsSelectedError;
    return this.selectedSet;
  }
  // base.filter(item=>!item.control) as a lookup by filename (identityProjection's Map) and its length.
  nonControlBase() {
    if (this.baseFilterError) throw this.baseFilterError;
    return this.nonControlIndex();
  }
  // The same, without the filter's throw, for a projector built before the point where today's code filters.
  nonControlIndex() {
    const view = this;
    return {
      count: this.nonControlCount,
      files: {
        size: view.baseIndex.size,
        has: name => view.baseIndex.has(name),
        get: name => view.baseIndex.has(name) ? view.baseItem(view.baseIndex.get(name)) : undefined,
      },
    };
  }
  baseItem(index) {
    const g = Math.floor(index / GRAIN);
    if (!this.cache || this.cache.g !== g) this.cache = { g, items: this.grainAt(this.base, g) };
    return this.cache.items[index % GRAIN];
  }
  readRange(start, end, section) {
    const length = end - start, bytes = Buffer.allocUnsafe(length);
    for (let at = 0; at < length;) {
      const n = fs.readSync(this.fd, bytes, at, length - at, start + at);
      if (n <= 0) throw new PlanChanged(this.stage, section, 'ended early');
      at += n;
    }
    return bytes;
  }
  // Checked before use: the bytes must equal pass A's digest, or no value from them is used.
  grainAt(section, g) {
    const grain = section.grains[g];
    const bytes = this.readRange(grain.start, grain.end, section.label);
    if (sha(bytes) !== grain.sha256) throw new PlanChanged(this.stage, section.label);
    const parts = splitElements(bytes);
    if (parts.length !== grain.items) throw new PlanChanged(this.stage, section.label);
    return parts.map(part => JSON.parse(part.toString('utf8')));
  }
  elementAt(entry, label) {
    const bytes = this.readRange(entry.start, entry.end, label);
    if (sha(bytes) !== entry.sha256) throw new PlanChanged(this.stage, label);
    return JSON.parse(bytes.toString('utf8'));
  }
  close() {
    if (this.fd !== null) { fs.closeSync(this.fd); this.fd = null; }
  }
}

// The top-level elements of checked grain bytes, split at commas at depth 0 outside strings.
function splitElements(bytes) {
  const parts = [];
  let from = 0, inString = false, escaped = false, depth = 0;
  for (let i = 0; i < bytes.length; i++) {
    const c = bytes[i];
    if (inString) {
      if (escaped) escaped = false;
      else if (c === BACKSLASH) escaped = true;
      else if (c === QUOTE) inString = false;
      continue;
    }
    if (c === QUOTE) inString = true;
    else if (c === 123 || c === 91) depth++;
    else if (c === 125 || c === 93) depth--;
    else if (c === COMMA && depth === 0) { parts.push(bytes.subarray(from, i)); from = i + 1; }
  }
  parts.push(bytes.subarray(from));
  return parts;
}

const defineData = (object, key, value) =>
  Object.defineProperty(object, key, { value, writable: true, enumerable: true, configurable: true });

// Pass A. options: stage ('run', 'regrade' or 'carry'), baseLabel (the section name of base in a stop
// reason), chunk (the read size; 8 MiB unless a control sets it).
function readPlan(file, options = {}) {
  const fd = fs.openSync(file, 'r');
  const view = new PlanView(fd, options.stage || 'run', options.baseLabel || 'base');
  try {
    scan(view, new Scanner(fd, options.chunk || CHUNK));
  } catch (error) {
    view.close();
    throw error;
  }
  return view;
}

function scan(view, s) {
  const digestKeys = [], factKeys = new Set();
  const defer = check => { if (view.deferred) return; try { check(); } catch (error) { view.deferred = error; } };
  const handlers = {
    subjects: el => view.subjects.push(decode(el.bytes, el.start, 'subjects')),
    inputDigests: (el, index, key) => {
      const value = decode(el.bytes, el.start, 'inputDigests');
      if (Object.hasOwn(view.inputDigests, key.value)) throw frameError(el.start, 'a repeated key in inputDigests');
      defineData(view.inputDigests, key.value, value);
      digestKeys.push(key.written);
    },
    nativeFacts: (el, index, key) => {
      decode(el.bytes, el.start, 'nativeFacts');
      if (factKeys.has(key.value)) throw frameError(el.start, 'a repeated key in nativeFacts');
      if (digestKeys[index] !== key.written) throw frameError(el.start, 'the nativeFacts keys differ from the inputDigests keys');
      factKeys.add(key.value);
      view.nativeFacts.entries.set(key.value, { start: el.start, end: el.end, sha256: sha(el.bytes) });
    },
    base: el => {
      const b = decode(el.bytes, el.start, view.base.label), index = view.base.count;
      defer(() => { if (!(b.filename in view.inputDigests)) throw Error('coverage references an unfrozen file'); });
      if (!view.baseFilterError) {
        try {
          if (!b.control) {
            view.nonControlCount++;
            view.baseIndex.set(b.filename, index);
            view.selectedSet.add(b.filename);
            if (typeof b.filename === 'string') {
              view.baseEvidenceFiles.push(b.filename);
              if (!Object.hasOwn(b, 'skip') && !Object.hasOwn(b, 'reason')) view.eligibleBaseNames.add(b.filename);
            }
          }
        } catch (error) { view.baseFilterError = error; }
      }
      view.base.add(el, b);
    },
  };
  const bar = section => {
    const seen = new Set();
    section.pathOrder = [];
    return el => {
      const p = decode(el.bytes, el.start, section.label);
      const object = p !== null && typeof p === 'object';
      const hasBase = object && Object.hasOwn(p, 'base');
      const record = { bar: section.name, hasBase, base: hasBase ? p.base : undefined,
        role: object ? p.role : undefined };
      view.pairBaseRecords.push(record);
      defer(() => { for (const side of [p.a, p.b]) if (!(side.file in view.inputDigests)) throw Error('comparison references an unfrozen file'); });
      for (const side of [object ? p.a : undefined, object ? p.b : undefined]) {
        const file = side && typeof side === 'object' ? side.file : undefined;
        if (typeof file !== 'string') continue;
        const sectionRefs = section.baseByPath.get(file) || [];
        sectionRefs.push(record);
        section.baseByPath.set(file, sectionRefs);
        const refs = view.pairBasesByPath.get(file) || [];
        refs.push(record.base);
        view.pairBasesByPath.set(file, refs);
      }
      if (!section.pathsError) {
        try {
          for (const file of [p.a.file, p.b.file]) if (!seen.has(file)) { seen.add(file); section.pathOrder.push(file); }
        } catch (error) { section.pathsError = error; section.pathOrder = null; }
      }
      if (!view.barsSelectedError) {
        try { view.selectedSet.add(p.a.file); view.selectedSet.add(p.b.file); }
        catch (error) { view.barsSelectedError = error; }
      }
      section.add(el, p);
    };
  };
  s.literal('{');
  FRAME.forEach((field, i) => {
    if (i) s.literal(',');
    s.literal(JSON.stringify(field.key) + ':');
    if (field.kind === 'value') {
      const el = s.element(field.key);
      s.unread();
      view[field.key] = decode(el.bytes, el.start, field.key);
    } else if (field.kind === 'array') {
      s.literal('[');
      list(s, 93, false, field.key, handlers[field.key]);
    } else if (field.kind === 'object') {
      s.literal('{');
      list(s, 125, true, field.key, handlers[field.key]);
    } else {
      s.literal('{');
      field.keys.forEach((key, j) => {
        if (j) s.literal(',');
        s.literal(JSON.stringify(key) + ':');
        const label = field.key + '.' + key;
        if (field.inner === 'array') {
          s.literal('[');
          list(s, 93, false, label, bar(view.bars[key]));
          view.bars[key].finish();
        } else {
          const el = s.element(label);
          s.unread();
          defineData(view.cappedShapes, key, decode(el.bytes, el.start, label));
        }
      });
      s.literal('}');
    }
  });
  s.literal('}\n');
  const end = s.at();
  if (s.byte() !== -1) throw frameError(end, 'bytes after the final line feed');
  if (factKeys.size !== digestKeys.length) throw frameError(end, 'the nativeFacts keys differ from the inputDigests keys');
  view.base.finish();
  view.sha256 = s.hash.digest('hex');
  view.size = end;
}

// ---- Captures, files and spools ----

// A capture file is read once (F209-R2 d): one read hashes it, splits it at LF bytes, skips empty lines and
// parses each line, as readFileSync(file,'utf8').split('\n').filter(Boolean).map(JSON.parse) does. LF is
// never part of a UTF-8 multibyte sequence, so a decode per line equals a decode of the whole file. The
// first parse error is held, not thrown, and the lines after it are not parsed.
function readJsonLinesOnce(file, consume, chunk = CHUNK) {
  const fd = fs.openSync(file, 'r'), hash = createHash('sha256');
  let error = null, pending = [], at = 0;
  const line = bytes => {
    if (!bytes.length || error) return;
    let row;
    try { row = JSON.parse(bytes.toString('utf8')); } catch (e) { error = e; return; }
    consume(row);
  };
  try {
    for (;;) {
      const buf = Buffer.allocUnsafe(chunk);
      const n = fs.readSync(fd, buf, 0, chunk, at);
      if (n === 0) break;
      at += n;
      const bytes = buf.subarray(0, n);
      hash.update(bytes);
      let from = 0;
      for (let j = bytes.indexOf(LF); j >= 0; j = bytes.indexOf(LF, j + 1)) {
        pending.push(bytes.subarray(from, j));
        line(pending.length === 1 ? pending[0] : Buffer.concat(pending));
        pending = [];
        from = j + 1;
      }
      if (from < n) pending.push(bytes.subarray(from));
    }
    if (pending.length) line(Buffer.concat(pending));
  } finally { fs.closeSync(fd); }
  return { sha256: hash.digest('hex'), size: at, error };
}

// The SHA-256 of a file read in chunks to its end.
function hashFile(file) {
  const fd = fs.openSync(file, 'r'), hash = createHash('sha256'), buf = Buffer.allocUnsafe(CHUNK);
  try {
    for (let at = 0; ;) {
      const n = fs.readSync(fd, buf, 0, CHUNK, at);
      if (n === 0) break;
      hash.update(buf.subarray(0, n));
      at += n;
    }
  } finally { fs.closeSync(fd); }
  return hash.digest('hex');
}

// An append-only spool, mode 0600 (F209-R1 b). It hashes what it writes. publish() links it to its final
// name, which fails if that name exists as the 'wx' write it replaces does, then removes the spool name.
class Spool {
  constructor(file) {
    this.file = file;
    this.fd = fs.openSync(file, 'wx', 0o600);
    this.hash = createHash('sha256');
    this.bytes = 0;
  }
  append(text) {
    const bytes = Buffer.from(text);
    fs.appendFileSync(this.fd, bytes);
    this.hash.update(bytes);
    this.bytes += bytes.length;
  }
  publish(final) {
    fs.closeSync(this.fd);
    this.fd = null;
    fs.linkSync(this.file, final);
    fs.unlinkSync(this.file);
    this.sha256 = this.hash.digest('hex');
    return final;
  }
  discard() {
    if (this.fd !== null) { try { fs.closeSync(this.fd); } catch {} this.fd = null; }
    try { fs.unlinkSync(this.file); } catch {}
  }
}

module.exports = { FRAME, BARS, CAPS, GRAIN, writeFrame, readPlan, PlanView, Section, FactsIndex, PlanChanged, readJsonLinesOnce, hashFile, Spool, splitElements };
