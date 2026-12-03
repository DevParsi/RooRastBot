FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/roorastbot ./cmd

FROM alpine:3.22

RUN adduser -D -u 10001 app

WORKDIR /app
COPY --from=builder /out/roorastbot /app/roorastbot

USER app
EXPOSE 8080

ENTRYPOINT ["/app/roorastbot"]
