// Reads file names on stdin and prints, per file, the ESLint and TypeScript
// directives in the comments the TypeScript scanner finds, with the
// declaration the TypeScript parser puts each in. TOOL_DIR holds typescript.
//
// ESLint: eslint-disable-line and eslint-disable-next-line in either comment
// form, eslint-disable in a block comment; rules until " -- ".
// TypeScript: @ts-ignore and @ts-expect-error at the start of a line comment,
// or of the last line of a block comment.
import { createRequire } from 'node:module'
import { readFileSync } from 'node:fs'
import { createInterface } from 'node:readline'
import path from 'node:path'

const ts = createRequire(path.join(process.env.TOOL_DIR, 'x.js'))('typescript')

function list(name, text) {
  const file = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, true)
  if (file.parseDiagnostics.length) return null
  const lineOf = (pos) => file.getLineAndCharacterOfPosition(pos).line + 1
  const decls = []
  const comments = new Map()
  const walk = (node, prefix) => {
    let inner = prefix
    const named = node.name && (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name) || ts.isPrivateIdentifier(node.name))
    const declares = ts.isFunctionDeclaration(node) || ts.isClassDeclaration(node) || ts.isInterfaceDeclaration(node) ||
      ts.isTypeAliasDeclaration(node) || ts.isEnumDeclaration(node) || ts.isMethodDeclaration(node) ||
      ts.isPropertyDeclaration(node) || ts.isModuleDeclaration(node) ||
      (ts.isVariableDeclaration(node) && ts.isSourceFile(node.parent.parent.parent))
    if (named && declares) {
      inner = prefix + node.name.text + '.'
      const start = ts.isVariableDeclaration(node) ? node.parent.parent : node
      decls.push({ name: inner, from: lineOf(start.getStart(file)), to: lineOf(node.end) })
    }
    // Every comment is leading or trailing trivia of some token.
    const children = node.getChildren(file)
    if (!children.length) {
      for (const c of [...(ts.getLeadingCommentRanges(text, node.pos) ?? []), ...(ts.getTrailingCommentRanges(text, node.end) ?? []),
        ...(ts.getTrailingCommentRanges(text, node.pos) ?? [])]) comments.set(c.pos, c)
    }
    for (const child of children) if (child.kind < ts.SyntaxKind.FirstJSDocNode || child.kind > ts.SyntaxKind.LastJSDocNode) walk(child, inner)
  }
  walk(file, '')
  const lines = text.split('\n')
  const markers = []
  for (const c of [...comments.values()].sort((a, b) => a.pos - b.pos)) {
    const raw = text.slice(c.pos, c.end)
    const block = raw.startsWith('/*')
    const body = block ? raw.slice(2, -2) : raw.slice(2)
    let found = []
    let at = c.pos
    const eslint = /^\s*eslint-disable(-next-line|-line)?(?=\s|$)/.exec(body)
    const directive = block ? /(?:^|\n)[ \t]*\*?[ \t]*(@ts-(?:ignore|expect-error))\b[^\n]*$/.exec(body.replace(/\s+$/, ''))
      : /^\/*\s*(@ts-(?:ignore|expect-error))\b/.exec(body)
    if (eslint && (block || eslint[1])) {
      at = c.pos + raw.indexOf('eslint-disable')
      const rules = body.slice(eslint[0].length).split(/\s-{2,}(?:\s|$)/)[0].split(',').map((r) => r.trim())
      const named = rules.filter(Boolean)
      found = (named.length ? named : ['']).map((rule) => ['eslint-disable', rule, !eslint[1]])
    } else if (directive) {
      at = c.pos + raw.indexOf(directive[1])
      found = [[directive[1].slice(1), '', false]]
    }
    if (!found.length) continue
    const line = lineOf(at)
    let next = lineOf(c.pos)
    if (/^\s*(\{?\/\*|\/\/|\*)/.test(lines[next - 1])) {
      while (next < lines.length && /^\s*(\{?\/\*|\/\/|\*|@)/.test(lines[next - 1])) next++
    }
    const holding = (at) => decls.filter((d) => d.from <= at && at <= d.to).sort((a, b) => (a.to - a.from) - (b.to - b.from))[0]
    for (const [tool, rule, whole] of found) {
      let decl = holding(next)
      if (!decl || decl.from <= line) decl = holding(line)
      markers.push({ line, tool, rule, symbol: whole || !decl ? '' : decl.name })
    }
  }
  return markers
}

for await (const name of createInterface({ input: process.stdin })) {
  const markers = list(name, readFileSync(name, 'utf8'))
  process.stdout.write(JSON.stringify({ file: name, ok: markers !== null, markers: markers ?? [] }) + '\n')
}
