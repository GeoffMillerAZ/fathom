"use strict";

// Seeded candidates arrive in the recorded order within each shape.
// A pooled floor may use spare supply without weakening a shape floor.
function stratify(groups, quotas, floor) {
    const selected = {};
    const start = {};
    for (const [name, population] of Object.entries(groups)) {
        const quota = quotas[name];
        if (!Number.isInteger(quota) || quota < 0) {
            throw new Error(`missing supported quota for ${name}`);
        }
        selected[name] = population.slice(0, quota);
        start[name] = selected[name].length;
    }
    let retained = Object.values(start).reduce((sum, count) => sum + count, 0);
    while (retained < floor) {
        const prior = retained;
        for (const [name, population] of Object.entries(groups)) {
            const admitted = selected[name];
            if (admitted.length < population.length) {
                admitted.push(population[admitted.length]);
                retained++;
            }
            if (retained === floor) {
                break;
            }
        }
        if (prior === retained) {
            break;
        }
    }
    return {
        selected,
        pooledShort: Math.max(0, floor - retained),
        shapeShort: Object.fromEntries(Object.keys(groups).map((name) => [name, Math.max(0, quotas[name] - start[name])])),
    };
}

module.exports = {stratify};
