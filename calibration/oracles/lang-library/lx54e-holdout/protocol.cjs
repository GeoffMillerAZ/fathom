'use strict';
const minima = { b2: 300, b3: 300, b5: 200, b6: 300, b8: 300 };
const shapes = ['class', 'enum', 'function', 'function-variable', 'interface', 'method', 'type', 'variable'];

function verdict({ issues = 0, guard = false, capped = false, population = 0, minimum = 30,
  bodyless = 30, bodylessPopulation = bodyless, bodylessGroupPopulation = bodylessPopulation } = {}) {
  if (issues > 0) return 'FAIL';
  if (guard || capped || population < minimum || bodylessGroupPopulation < bodyless) return 'INCONCLUSIVE';
  return 'PASS';
}

function cellVerdict(current, carried = {}, identityProven = false, campaignGuard = false) {
  const states=shapes.map(shape=>current[shape] || 'INCONCLUSIVE');
  if(states.includes('FAIL')) return 'FAIL';
  if(campaignGuard) return 'INCONCLUSIVE';
  for (const shape of shapes) {
    const now=current[shape] || 'INCONCLUSIVE';
    if(now==='PASS') continue;
    if(shape==='enum') continue;
    if(identityProven && carried[shape]==='PASS') continue;
    return 'INCONCLUSIVE';
  }
  return 'PASS';
}

// T101: the LX-53c side reading is withheld. The entry carries no figure and no verdict.
function lx53cWithheld() {
  return { state: 'withheld', reason: 'T101' };
}

module.exports = { minima, shapes, verdict, cellVerdict, lx53cWithheld };
