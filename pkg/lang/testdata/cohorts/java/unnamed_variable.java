class A {
    int f(int[] xs) {
        int n = 0;
        for (int _ : xs) n++;
        return n;
    }
}
