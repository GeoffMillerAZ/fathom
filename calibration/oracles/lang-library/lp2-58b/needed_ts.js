// Serves, over lines of JSON, the in-tree declarations the TypeScript compiler
// resolves from the changed declarations that lie outside them.
//
//	node needed_ts.js PATH_OF_THE_TYPESCRIPT_PACKAGE   (typescript 5.9.3)
'use strict'
const fs = require('fs')
const path = require('path')
const readline = require('readline')
const ts = require(process.argv[2])

// units are the declarations of a file: the top-level ones and the methods of
// classes and interfaces.
function units(file) {
  const out = []
  const add = (node, name, parent) => {
    if (!name) return
    const line = (pos) => file.getLineAndCharacterOfPosition(pos).line + 1
    out.push({ node, parent, line: line(name.getStart(file)), from: line(node.getStart(file)), to: line(node.getEnd()) })
    return out[out.length - 1]
  }
  const fn = (n) => n && (ts.isArrowFunction(n) || ts.isFunctionExpression(n))
  const statements = (list) => {
    for (const s of list) {
      if (ts.isFunctionDeclaration(s) || ts.isTypeAliasDeclaration(s) || ts.isEnumDeclaration(s)) add(s, s.name)
      else if (ts.isClassDeclaration(s) || ts.isInterfaceDeclaration(s)) {
        const owner = add(s, s.name)
        for (const m of s.members) {
          if (ts.isMethodDeclaration(m) || ts.isMethodSignature(m) || ts.isPropertyDeclaration(m) && fn(m.initializer)) add(m, m.name, owner)
        }
      } else if (ts.isVariableStatement(s)) {
        for (const d of s.declarationList.declarations) if (ts.isIdentifier(d.name)) add(d, d.name)
      } else if (ts.isModuleDeclaration(s) && s.body && s.body.statements) statements(s.body.statements)
    }
  }
  statements(file.statements)
  return out
}

function options(root, name) {
  let dir = path.dirname(path.join(root, name))
  let found = {}
  for (; dir.startsWith(root); dir = path.dirname(dir)) {
    const config = path.join(dir, 'tsconfig.json')
    if (!fs.existsSync(config)) continue
    const read = ts.readConfigFile(config, ts.sys.readFile)
    if (!read.error) found = ts.parseJsonConfigFileContent(read.config, ts.sys, dir).options
    break
  }
  if (found.moduleResolution === undefined) {
    found.moduleResolution = ts.ModuleResolutionKind.Bundler
    found.module = ts.ModuleKind.ESNext
  }
  return { ...found, allowJs: true, noEmit: true, skipLibCheck: true, types: [], composite: false, incremental: false }
}

function needed({ root, lines }) {
  const names = Object.keys(lines).sort()
  const program = ts.createProgram(names.map((n) => path.join(root, n)), options(root, names[0]))
  const checker = program.getTypeChecker()
  const cache = new Map()
  const unitsOf = (file) => {
    if (!cache.has(file)) cache.set(file, new Map(units(file).map((u) => [u.node, u])))
    return cache.get(file)
  }
  const held = new Set()
  for (const name of names) {
    const file = program.getSourceFile(path.join(root, name))
    if (!file) continue
    const all = [...unitsOf(file).values()]
    for (const [a, b] of lines[name]) {
      // A removal, b < 0, changes what holds both lines around it.
      const hit = all.filter((u) => (b < 0 ? u.from < a && u.to >= a : u.from <= b && u.to >= a))
      for (const u of hit) {
        const members = hit.filter((m) => m.parent === u)
        let only = members.length > 0
        for (let at = Math.max(a, u.from); only && at <= Math.min(Math.abs(b), u.to); at++) only = members.some((m) => m.from <= at && m.to >= at)
        if (!only) held.add(u)
      }
    }
  }
  const inside = (u) => {
    for (let n = u.node; n; n = n.parent) {
      const at = unitsOf(u.node.getSourceFile()).get(n)
      if (at && held.has(at)) return true
    }
    return false
  }
  const out = new Map()
  const note = (symbol) => {
    if (!symbol) return
    if (symbol.flags & ts.SymbolFlags.Alias) symbol = checker.getAliasedSymbol(symbol)
    for (const d of symbol.declarations || []) {
      const file = d.getSourceFile()
      const name = path.relative(root, file.fileName).split(path.sep).join('/')
      if (name.startsWith('..') || name.includes('node_modules/')) continue
      const u = unitsOf(file).get(d)
      if (!u) continue
      if (!inside(u)) out.set(name + ':' + u.line, [name, u.line])
      return
    }
  }
  for (const u of held) {
    const visit = (n) => {
      if (ts.isIdentifier(n) || ts.isPrivateIdentifier(n)) {
        if (ts.isShorthandPropertyAssignment(n.parent) && n.parent.name === n) note(checker.getShorthandAssignmentValueSymbol(n.parent))
        else note(checker.getSymbolAtLocation(n))
      }
      ts.forEachChild(n, visit)
    }
    visit(u.node)
  }
  return [...out.values()].sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : a[1] - b[1]))
}

readline.createInterface({ input: process.stdin }).on('line', (line) => {
  let answer
  try {
    answer = { needed: needed(JSON.parse(line)) }
  } catch (e) {
    answer = { error: 'compiler' }
  }
  process.stdout.write(JSON.stringify(answer) + '\n')
})
