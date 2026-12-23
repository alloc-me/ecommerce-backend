FROM golang:1.27.3 AS builder
WORKDIR /app
COPY . .
WORKDIR /app/notifier
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /bin/notifier ./cmd/app
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /bin/notifier /app/notifier
USER 10001:10001
ENTRYPOINT ["/app/notifier"]
