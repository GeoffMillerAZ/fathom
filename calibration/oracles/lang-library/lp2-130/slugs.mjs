// Compares heading slugs with github-slugger 2.0.0. Usage, in a scratch folder
// that holds github-slugger@2.0.0, mdast-util-from-markdown and
// mdast-util-to-string:
//   node slugs.mjs DUMP.jsonl TREE
// DUMP.jsonl is what TestMarkdownAnchorSlugs writes for TREE. Output is counts
// and the paths of differing files, never heading text.
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const require = createRequire(join(process.cwd(), 'x.js'))
const load = (name) => import(pathToFileURL(require.resolve(name)).href)
const { default: Slugger } = await load('github-slugger')
const { fromMarkdown } = await load('mdast-util-from-markdown')
const { toString } = await load('mdast-util-to-string')

// Front matter is data, not Markdown: blank it as the reader does.
function body(text) {
  const lines = text.split('\n')
  const fence = lines[0].trim()
  if (fence !== '---' && fence !== '+++') return text
  let key = false
  for (let i = 1; i < lines.length && i <= 200; i++) {
    const t = lines[i].trim()
    if (t === fence || (fence === '---' && t === '...')) {
      return key ? '\n'.repeat(i + 1) + lines.slice(i + 1).join('\n') : text
    }
    if (/^[^\s#:=][^:=]*[:=]/.test(t)) key = true
  }
  return text
}

const [dump, tree] = process.argv.slice(2)
let files = 0
let headings = 0
const differing = []
for (const line of readFileSync(dump, 'utf8').split('\n').filter(Boolean)) {
  const { path, slugs } = JSON.parse(line)
  const slugger = new Slugger()
  const want = []
  const walk = (node) => {
    if (node.type === 'heading') want.push(slugger.slug(toString(node, { includeImageAlt: false, includeHtml: false })))
    for (const child of node.children ?? []) walk(child)
  }
  walk(fromMarkdown(body(readFileSync(join(tree, path), 'utf8'))))
  files++
  headings += want.length
  if (JSON.stringify(want) !== JSON.stringify(slugs ?? [])) differing.push(path)
}
console.log(JSON.stringify({ files, headings, differences: differing.length, differing: differing.sort() }))
