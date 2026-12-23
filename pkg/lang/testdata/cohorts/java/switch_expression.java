class A {
    int f(int v) {
        return switch (v) {
            case 1 -> 2;
            default -> 3;
        };
    }
}
