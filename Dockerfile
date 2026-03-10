FROM golang:1.23-alpine AS builder
RUN apk add --no-cache gcc musl-dev
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /finance ./cmd/finance

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /finance /app/finance
COPY finance.json /app/finance.json
ENTRYPOINT ["/app/finance"]
