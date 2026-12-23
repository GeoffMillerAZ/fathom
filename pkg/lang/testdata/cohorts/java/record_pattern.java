record P(int x) {}

class A {
    int f(Object o) {
        return o instanceof P(int x) ? x : 0;
    }
}
