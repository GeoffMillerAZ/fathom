FROM golang AS base
WORKDIR /src
COPY Makefile ./
RUN make build
COPY . .
RUN make build && \
    make gone
RUN ["make", "lint"]
WORKDIR web
RUN <<EOF
npm run unit
make check
EOF
FROM base
RUN make test
FROM alpine
RUN make test
COPY web/ /app/
WORKDIR /app
RUN make check && npm run build
RUN cd .. && make build
