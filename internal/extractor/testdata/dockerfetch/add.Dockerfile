FROM scratch
ADD https://host.invalid/a.tgz /a
ADD --checksum=sha256:0000000000000000000000000000000000000000000000000000000000000000 https://host.invalid/a.tgz /a
ADD "https://host.invalid/${VERSION}/a.tgz" /a
ADD --checksum=sha256:${SUM} https://host.invalid/a.tgz /a
ADD https://host.invalid/r.git#v1 /r
ADD https://host.invalid/r.git#aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa:sub /r
ADD git@host.invalid:o/r.git?ref=${REF} /r
ADD ["https://host.invalid/b", "/b"]
ADD --chmod=0644 \
    # a comment
    https://host.invalid/c /c
ADD local.tgz /l
