ARG REGISTRY=registry.example.invalid:5000
ARG BASE=${REGISTRY}/team/base:stable
FROM ${BASE} AS Build
ARG BASE
ARG MODEL_TOKEN=arg-sensitive-marker
ENV MODE=release SECRET=env-sensitive-marker
COPY <<'note.txt' /note.txt
heredoc-sensitive-marker
note.txt
FROM build AS final
COPY --from=0 /note.txt /
RUN --mount=type=bind,from=BUILD,target=/mnt true
COPY --from=alternate /tool /
FROM scratch AS empty
