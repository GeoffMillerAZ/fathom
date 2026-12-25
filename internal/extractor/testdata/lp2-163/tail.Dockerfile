FROM alpine AS a
RUN echo \

  hi
FROM a
HEALTHCHECK CMD \
  true