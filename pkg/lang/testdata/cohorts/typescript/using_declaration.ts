declare function open(): Disposable;
function f() {
  using r = open();
}
