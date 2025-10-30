# syntax=docker/dockerfile:1.7

# Build the manager binary
FROM --platform=${BUILDPLATFORM} golang:1.22 AS builder
ARG TARGETOS
ARG TARGETARCH
ARG BUILDPLATFORM
ARG VERSION=dev
ARG REVISION=unknown

WORKDIR /workspace
# Copy the Go Modules manifests
COPY go.mod go.mod
COPY go.sum go.sum
# cache deps before building and copying source so that we don't need to re-download as much
# and so that source changes don't invalidate our downloaded layer
RUN go mod download

# Copy the Go source
COPY cmd/ cmd/
COPY api/ api/
COPY internal/ internal/

# Build. CGO disabled + static linking so distroless/static works.
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -a \
    -ldflags "-s -w -X main.version=${VERSION} -X main.revision=${REVISION}" \
    -o manager cmd/main.go

# Distroless static keeps the final image small + non-root by default.
FROM gcr.io/distroless/static:nonroot
ARG VERSION=dev
ARG REVISION=unknown
ARG SOURCE=https://github.com/csye7125-CloudJourney/openproject-mcp-operator

LABEL org.opencontainers.image.title="openproject-mcp-operator" \
      org.opencontainers.image.description="Kubernetes operator for the OpenProject MCP server" \
      org.opencontainers.image.source="${SOURCE}" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.licenses="Apache-2.0"

WORKDIR /
COPY --from=builder /workspace/manager .
USER 65532:65532

ENTRYPOINT ["/manager"]
