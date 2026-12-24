FROM alpine AS a
RUN [ "a" ] || true
FROM a AS b
