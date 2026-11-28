FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY config ./config
COPY crypto ./crypto
COPY client ./client
RUN CGO_ENABLED=0 go build -o /out/client ./client

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /out/client /usr/local/bin/client
COPY --from=builder /app/client/web /app/client/web
COPY --from=builder /app/config /app/config
ENV CLIENT_PORT=3000
ENV WEB_DIR=/app/client/web
ENV SERVER_URL=http://server:8080
EXPOSE 3000
CMD ["/usr/local/bin/client"]
