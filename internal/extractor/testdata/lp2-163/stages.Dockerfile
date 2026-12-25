# syntax=docker/dockerfile:1
ARG BASE=alpine
ARG \
  VERSION=1

FROM ${BASE} AS build
ARG VERSION
# a comment inside the stage
RUN apk add \
    # a comment inside the instruction
    make \
    gcc

COPY . /src
RUN <<ONE
make
# not a comment
ONE

# comments between stages

FROM scratch AS empty

FROM alpine
COPY <<A <<B /etc/
a
A
b
B
# trailing comment
