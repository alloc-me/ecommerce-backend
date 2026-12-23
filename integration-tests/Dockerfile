FROM golang:1.27.3
WORKDIR /tests
COPY integration-tests/go.mod integration-tests/go.sum ./
RUN go mod download
COPY integration-tests/ ./
CMD ["go", "test", "-v", "-failfast", "-timeout=5m", "./..."]
