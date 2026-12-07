FROM alpine:3.23 AS base

RUN apk add --no-cache \
    bash \
    curl \
    jq

WORKDIR /e2e

CMD ["/bin/bash", "-lc", "echo 'runner-api is executor-only; use go run ./tests/tools/runner e2e --suite ...' >&2; exit 2"]

# The multi-service stack supplies the Go fixture as a named build context;
# the default Compose build still targets the unchanged base image below.
FROM golang:1.27.4-alpine AS wsprobe-build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY --from=wsprobe / /src/tests/e2e/wsprobe/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/wsprobe ./tests/e2e/wsprobe

FROM base AS wsprobe-enabled
COPY --from=wsprobe-build /out/wsprobe /usr/local/bin/wsprobe

FROM base AS default
