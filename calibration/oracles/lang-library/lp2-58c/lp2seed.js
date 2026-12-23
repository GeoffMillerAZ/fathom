'use strict'
// Preloaded into each Node test process: the seeded fault and its V8 call sites.
const fs = require('fs')
globalThis.lp2seed = function () {
  const before = Error.prepareStackTrace
  const limit = Error.stackTraceLimit
  let sites
  Error.stackTraceLimit = 100
  Error.prepareStackTrace = (error, s) => { sites = s; return 'Error: seeded\n    at ' + s.join('\n    at ') }
  const error = new Error('seeded')
  const trace = error.stack
  Error.prepareStackTrace = before
  Error.stackTraceLimit = limit
  const native = sites.map(s => [s.getFileName() || '', s.getLineNumber() || 0])
  try { fs.writeFileSync(process.env.LP2_OUT, JSON.stringify({ trace, native }), { flag: 'wx' }) } catch {}
  throw error
}
