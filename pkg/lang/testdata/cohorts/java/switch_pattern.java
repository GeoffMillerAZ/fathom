class A {
    int f(Object o) {
        return switch (o) {
            case String s -> s.length();
            default -> 0;
        };
    }
}
