load("@bazel_tools//tools/build_defs/repo:http.bzl", "http_archive", "http_file", jar = "http_jar")
load("@bazel_tools//tools/build_defs/repo:git.bzl", "git_repository")
load("@bazel_tools//tools/build_defs/repo:utils.bzl", "maybe")

_V = "1.0"

def deps(tag, sums, **kwargs):
    http_archive(
        name = "pinned",
        sha256 = "0000000000000000000000000000000000000000000000000000000000000000",
        urls = ["https://example.test/a.tgz"],
    )
    native.http_archive(name = "sri", integrity = "sha256-AAAA", url = "https://example.test/b.tgz")
    maybe(http_archive, name = "empty", sha256 = "", url = "https://example.test/c.tgz")
    maybe(
        repo_rule = http_file,
        name = "variable",
        sha256 = sums["variable"],
    )
    jar(name = "renamed", url = "https://example.test/d.jar")
    http_archive(name = "splat", **kwargs)
    http_archive(name = "splat_pinned", sha256 = "ab", **kwargs)
    http_archive(name = "p_" + _V, sha256 = sums.get("x"), urls = [])
    git_repository(name = "both", commit = "1111111111111111111111111111111111111111", tag = "v1")
    git_repository(name = "tagged", tag = tag)
    git_repository(name = "branch", branch = "main")
    git_repository(name = "param", commit = tag)
    http_file(name = "none_value", sha256 = None)
