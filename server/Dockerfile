FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY config ./config
COPY crypto ./crypto
COPY server ./server
RUN CGO_ENABLED=0 go build -o /out/server ./server

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /app/config /app/config
ENV SERVER_PORT=8080
ENV CATALOG_PATH=/app/config/catalog.json
EXPOSE 8080
CMD ["/app/server"]
