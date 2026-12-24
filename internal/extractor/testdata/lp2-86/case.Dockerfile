# syntax=docker/dockerfile:1

FROM --platform=linux/amd64 alpine AS Base
  arg lower
  env lower=1
