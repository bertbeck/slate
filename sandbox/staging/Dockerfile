# Build context: the repository root (Slate_dev), so the SDK, mock core and
# plugins are all available. Everything is standard-library Go: no downloads.
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY sdk/go ./sdk/go
COPY sandbox/mock-core ./sandbox/mock-core
COPY sandbox/staging ./sandbox/staging
COPY plugins ./plugins
WORKDIR /src/sandbox/staging
RUN CGO_ENABLED=0 go build -trimpath -o /out/staging ./cmd/staging

FROM alpine:3.20
RUN adduser -D -u 10001 sandbox
COPY --from=build /out/staging /usr/local/bin/staging
USER sandbox
EXPOSE 8040
ENTRYPOINT ["staging"]
