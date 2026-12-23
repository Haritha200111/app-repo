# syntax=docker/dockerfile:1
# Multi-stage build: compile a static binary, ship it on a distroless non-root base.
# Replaces the original single-stage golang:1.10 image (root user, full Go toolchain).
#   docker build -t gceme:dev ci/sample-app      (run from the repo root)

ARG GO_VERSION=1.27

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/app .

FROM gcr.io/distroless/static-debian12:nonroot
ARG VERSION=dev
ARG GIT_SHA=unknown
ARG BUILD_URL=unknown
LABEL org.opencontainers.image.title="gceme" \
      org.opencontainers.image.description="gceme sample app (frontend/backend)" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${GIT_SHA}" \
      org.opencontainers.image.url="${BUILD_URL}" \
      org.opencontainers.image.licenses="Apache-2.0"
COPY --from=build /out/app /app
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app"]
