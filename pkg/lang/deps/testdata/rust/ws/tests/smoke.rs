use app_glob::*;
mod helpers {
    pub fn go() {}
}

#[test]
fn smoke() {
    helpers::go();
    my_macro!();
}
