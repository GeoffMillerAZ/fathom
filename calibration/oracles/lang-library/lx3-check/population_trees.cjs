'use strict';

const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const { readFileSync } = require('node:fs');
const { WASI } = require('node:wasi');
const { gunzipSync } = require('node:zlib');

const [blobPath, rawDigest] = process.argv.slice(2);
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
const wasm = gunzipSync(readFileSync(blobPath));
assert.equal(sha256(wasm), rawDigest, 'tree grammar digest differs');

const wasi = new WASI({ version: 'preview1', args: [], env: {}, preopens: {} });
const instance = new WebAssembly.Instance(new WebAssembly.Module(wasm), wasi.getImportObject());
wasi.initialize(instance);
const vm = instance.exports;
const parser = vm.ts_parser_new();
assert(parser && vm.ts_parser_set_language(parser, vm.tree_sitter_python()));
const memory = () => Buffer.from(vm.memory.buffer);

function allocate(size) {
  const pointer = vm.malloc(Math.max(1, size));
  assert(pointer);
  return pointer;
}

function stringAt(pointer) {
  if (!pointer) return null;
  const bytes = memory();
  return bytes.toString('utf8', pointer, bytes.indexOf(0, pointer));
}

// All nodes participate, with the incoming field and child count encoding the
// hierarchy. Anonymous tokens, extras and zero-width nodes are included.
function inspect(root) {
  const hash = createHash('sha256');
  const cursors = [];
  let subscriptedType = false;
  function enter(node, field, parent) {
    const kind = stringAt(vm.ts_node_type(node));
    assert(kind);
    const count = vm.ts_node_child_count(node);
    if (parent === 'type' && (kind === 'generic_type' || kind === 'subscript')) {
      subscriptedType = true;
    }
    hash.update(JSON.stringify([kind, field, memory().readUInt32LE(node),
                                vm.ts_node_end_byte(node), count]) + '\n');
    return { node, kind, count, next: 0 };
  }
  const stack = [enter(root, null, null)];
  try {
    while (stack.length) {
      const top = stack[stack.length - 1];
      if (top.next === top.count) {
        stack.pop();
        continue;
      }
      const depth = stack.length - 1;
      if (cursors[depth] === undefined) cursors[depth] = allocate(24);
      const child = cursors[depth];
      const index = top.next++;
      vm.ts_node_child(child, top.node, index);
      stack.push(enter(child, stringAt(vm.ts_node_field_name_for_child(top.node, index)), top.kind));
    }
  } finally {
    for (const pointer of cursors) vm.free(pointer);
  }
  return { subscripted_type: subscriptedType, tree_sha256: hash.digest('hex') };
}

function compileDiagnostics() {
  const source = Buffer.from('[(ERROR) (MISSING)] @error');
  const text = allocate(source.length);
  const error = allocate(8);
  try {
    source.copy(memory(), text);
    const query = vm.ts_query_new(vm.tree_sitter_python(), text, source.length, error, error + 4);
    assert(query, 'syntax query compilation failed');
    return query;
  } finally {
    vm.free(text);
    vm.free(error);
  }
}

function readTree(row, root, query, cursor, match) {
  const source = Buffer.from(row.source, 'base64');
  assert.equal(sha256(source), row.sha256, 'tree source digest differs');
  const input = allocate(source.length);
  let tree;
  try {
    source.copy(memory(), input);
    vm.ts_parser_reset(parser);
    tree = vm.fathom_parse_bounded(parser, input, source.length, 2000);
    assert(tree && !vm.fathom_take_cancelled(), 'tree parse failed');
    vm.ts_tree_root_node(root, tree);
    vm.fathom_query_cursor_exec_bounded(cursor, query, root, 2000);
    const clean = !vm.ts_query_cursor_next_match(cursor, match);
    assert.equal(vm.fathom_take_cancelled(), 0, 'syntax query cancelled');
    return { sha256: row.sha256, clean, ...inspect(root) };
  } finally {
    if (tree) vm.ts_tree_delete(tree);
    vm.free(input);
  }
}

const root = allocate(24);
const query = compileDiagnostics();
const cursor = vm.ts_query_cursor_new();
assert(cursor);
const match = allocate(12);
try {
  const rows = JSON.parse(readFileSync(0, 'utf8'));
  assert(Array.isArray(rows));
  process.stdout.write(JSON.stringify(rows.map(row => readTree(row, root, query, cursor, match))) + '\n');
} finally {
  vm.free(match);
  vm.ts_query_cursor_delete(cursor);
  vm.ts_query_delete(query);
  vm.free(root);
  vm.ts_parser_delete(parser);
}
