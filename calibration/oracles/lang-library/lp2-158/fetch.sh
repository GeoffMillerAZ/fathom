#!/bin/sh
# Fetches the pinned corpus of LP2-158 into the folder given as $1.
# Then grade it:
#   GOTEMPLATE_CORPUS=$1 go test ./internal/extractor -run TestGoTemplateDefineEnds -v
set -eu
out=$1
while read -r repo commit; do
	dir=$out/$(basename "$repo")
	git init -q "$dir"
	git -C "$dir" fetch -q --depth 1 "https://github.com/$repo" "$commit"
	git -C "$dir" checkout -q FETCH_HEAD
done <<'LIST'
bitnami/charts 1cadd10cd52ce1632757576bd206901daa566e74
prometheus-community/helm-charts 7c50feef89cc0fbba60fdb27cdef746fe1b481f9
argoproj/argo-helm 83cd425b64182c12afa8a0b7ffcb9b2ac4fc38dd
LIST
