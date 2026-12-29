# build stage
# the go image is large (~800 MB), only used to compile
# build on the host architecture and cross-compile for the target (no emulation)
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src

# dependencies first, so this layer is cached when only the code changes
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# static binary, no C libraries
# -s -w: smaller binary
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/api ./cmd/api
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /out/overdue ./cmd/overdue

# runtime stage
# distroless: no shell or package manager, small attack surface
# nonroot: the process does not run as root
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=builder /out/api /api
COPY --from=builder /out/overdue /overdue

ENV PORT=8080

# EXPOSE is documentation only
EXPOSE 8080

ENTRYPOINT ["/api"]