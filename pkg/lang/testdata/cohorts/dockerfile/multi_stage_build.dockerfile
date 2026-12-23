FROM alpine AS build
RUN touch /a
FROM alpine
COPY --from=build /a /a
