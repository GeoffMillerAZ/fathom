### Changed

- `fathom-lang delta` distinguishes repeated Markdown sections by their source-attested heading paths when section spans tile the document from its first heading on. Such an entry's identity carries `heading_path`, the reported heading names from the outermost ancestor through the section, so its `name` and `occurrence` alone no longer identify it within one document.
