FROM golang:1.27.3 AS build
WORKDIR /app
COPY . .
WORKDIR /app/gateway
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /gateway ./cmd/app
FROM alpine:3.20
RUN apk add --no-cache ca-certificates
COPY --from=build /gateway /app/gateway
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]
