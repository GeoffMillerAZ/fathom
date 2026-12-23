function f(a) {}
const g = (b = 1, a) => {};
const single = (a, b) => a;
function shape({ x }, b) {}
function same({ x /* note */ }, [y] = []) {}
function swapped(a, { b }) {}
function repeated(a, a) {}
function rebound() {}
rebound = wrap(rebound);
let loose = () => 1;
exports.handle = function () {};
Thing.prototype.m = function () {};
class K {
  ['computed'](a) {}
  m(x, a, ...r) {}
}
