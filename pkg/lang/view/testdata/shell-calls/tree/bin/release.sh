. "$(dirname "${BASH_SOURCE[0]}")/../lib/build.sh"
release() {
  old_version
  build_all
  build_compile_v2
  old_changelog | str_upper
  old_publish "$(old_tag)"
}
version_v2() { git describe; }
changelog_v2() { git log; }
publish_v2() { gh release create "$1"; }
tag_v2() { git tag; }
