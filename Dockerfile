# syntax=docker/dockerfile:1
# Build stage: compile a static binary for the target platform.
FROM --platform=$BUILDPLATFORM golang:1.26 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" -o /out/evimpact ./cmd/evimpact

# Runtime stage: minimal image carrying only the binary and sample data.
FROM alpine:3.20 AS runtime
RUN addgroup -S evimpact && adduser -S -G evimpact evimpact \
    && mkdir -p /work /work/output && chown -R evimpact:evimpact /work
COPY --from=builder /out/evimpact /usr/local/bin/evimpact
COPY config.json /config.json
COPY examples /examples
USER evimpact
WORKDIR /work
ENTRYPOINT ["evimpact"]
