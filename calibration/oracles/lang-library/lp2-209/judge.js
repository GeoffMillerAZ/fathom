// judge lists the declarations of TypeScript files with the tokens the
// TypeScript parser and scanner give each. Usage: node judge.js TS LIST OUT,
// with TS the path of the typescript package and LIST one path per line. Byte
// offsets are UTF-8. A declaration with counted false is one delta may name
// but the row does not count, such as a method of an object literal.
const fs = require('fs')
const ts = require(process.argv[2])
const out = {}
for (const path of fs.readFileSync(process.argv[3], 'utf8').split('\n').filter(Boolean)) {
  const text = fs.readFileSync(path, 'utf8')
  const sf = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true,
    path.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  // at[i] is the UTF-8 offset of the UTF-16 offset i.
  const at = [0]
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i)
    at.push(at[i] + (c < 0x80 ? 1 : c < 0x800 || (c >= 0xd800 && c < 0xe000) ? 2 : 3))
  }
  const bytes = i => at[i]
  const tokens = node => {
    const list = []
    const walk = n => {
      if (n.kind >= ts.SyntaxKind.FirstJSDocNode && n.kind <= ts.SyntaxKind.LastJSDocNode) return
      const kids = n.getChildren(sf)
      if (kids.length) return kids.forEach(walk)
      if (n.kind === ts.SyntaxKind.SyntaxList) return
      const start = n.kind === ts.SyntaxKind.JsxText ? n.pos : n.getStart(sf)
      if (n.end > start) list.push({ t: text.slice(start, n.end), k: n.kind, s: bytes(start), e: bytes(n.end) })
    }
    walk(node)
    return list
  }
  const decls = []
  const add = (node, nameNode, name, counted, heads, kind) => {
    const all = tokens(node)
    let from = 0
    const heading = []
    for (const m of node.modifiers || []) heading.push(...tokens(m).map(t => t.t))
    const lead = node.modifiers ? Math.max(...node.modifiers.map(m => bytes(m.end))) : 0
    while (from < all.length && all[from].s < lead) from++
    let body = all.slice(from)
    while (body.length && (body[body.length - 1].t === ';' || body[body.length - 1].t === ',')) body = body.slice(0, -1)
    decls.push({
      kind, name, counted, start: bytes(node.getStart(sf)), end: bytes(node.end),
      at: bytes(nameNode ? nameNode.getStart(sf) : node.getStart(sf)),
      own: all.map(t => t.t), bare: body.map(t => t.t), heads: heads.concat(heading), tokens: body,
      generic: !!node.typeParameters,
      typeParams: node.typeParameters ? bytes(node.typeParameters.pos) : -1,
      params: node.parameters ? bytes(node.parameters.pos) : -1,
    })
  }
  const visit = (node, heads, counted, path) => {
    const S = ts.SyntaxKind
    let name = node.name && (node.name.text ?? node.name.getText(sf))
    let next = heads, inner = counted, at = path
    const named = node.name && !ts.isObjectBindingPattern(node.name) && !ts.isArrayBindingPattern(node.name)
    switch (node.kind) {
      case S.FunctionDeclaration: case S.ClassDeclaration: case S.InterfaceDeclaration: case S.TypeAliasDeclaration:
      case S.EnumDeclaration: case S.VariableDeclaration:
      case S.MethodDeclaration: case S.MethodSignature: case S.PropertyDeclaration: case S.PropertySignature:
      case S.GetAccessor: case S.SetAccessor: case S.EnumMember: case S.PropertyAssignment:
      case S.FunctionExpression: case S.ClassExpression: case S.ShorthandPropertyAssignment:
        if (named) {
          const counts = counted && ![S.PropertyAssignment, S.ShorthandPropertyAssignment, S.FunctionExpression, S.ClassExpression].includes(node.kind) &&
            !ts.isObjectLiteralExpression(node.parent) && !ts.isTypeLiteralNode(node.parent)
          let h = heads
          if (node.kind === S.VariableDeclaration && node.parent.flags !== undefined) {
            const list = node.parent, statement = list.parent
            h = heads.concat([String(list.flags & (ts.NodeFlags.Const | ts.NodeFlags.Let))],
              (statement.modifiers || []).map(m => m.getText(sf)))
          }
          add(node, node.name, name, counts, h, S[node.kind])
          next = h.concat(name)
          at = path.concat(name)
        }
        break
      case S.Constructor:
        add(node, undefined, 'constructor', counted, heads, 'Constructor')
        break
      case S.ModuleDeclaration:
        if (node.name.kind === S.Identifier) {
          add(node, node.name, name, counted, heads, 'ModuleDeclaration')
        }
        next = heads.concat(name, (node.modifiers || []).map(m => m.getText(sf)))
        break
    }
    // What a function or a method holds is local.
    if (ts.isFunctionLike(node) || ts.isClassStaticBlockDeclaration?.(node)) inner = false
    ts.forEachChild(node, c => visit(c, next, inner, at))
  }
  visit(sf, [], true, [])
  out[path] = { bad: sf.parseDiagnostics.length > 0, decls }
}
fs.writeFileSync(process.argv[4], JSON.stringify(out))
