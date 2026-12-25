build_compile_v2() { go build ./...; }
build_pack_v2() { tar -czf out.tgz bin; }
build_all() { old_compile && old_pack; }
