FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY config ./config
COPY crypto ./crypto
COPY frontend ./frontend
RUN CGO_ENABLED=0 go build -o /out/frontend ./frontend

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /out/frontend /app/frontend
COPY --from=builder /app/frontend/web /app/frontend/web
COPY --from=builder /app/config /app/config
ENV FRONTEND_PORT=3000
ENV WEB_DIR=/app/frontend/web
ENV BACKEND_URL=http://backend:8080
EXPOSE 3000
CMD ["/app/frontend"]
