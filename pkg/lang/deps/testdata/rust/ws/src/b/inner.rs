pub fn f() {
    let _ = util::helper();
}

fn h<T: Default>() -> T {
    T::default()
}
