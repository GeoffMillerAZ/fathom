# escape=`
FROM alpine AS a
RUN echo `
  hi
ARG Z
FROM a AS z
