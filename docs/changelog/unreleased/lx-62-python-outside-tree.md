### Changed

- The Python dependency reader reports an absolute import whose top-level name no entry of the repository view can supply as `outside-tree` (raw: the top-level name), with no unresolved edge, instead of `missing-config`. Any symlink, nested `.git`, `.pth` file, archive file (`.zip`, `.egg`, `.whl`, `.pyz`, `.pyzw`, whatever its stem), non-ASCII name, unreadable or uncarriable path, or reached inventory limit in the view keeps `missing-config` for every name. An archive placed on `sys.path` under any other suffix is not covered. The file still reads incomplete.
