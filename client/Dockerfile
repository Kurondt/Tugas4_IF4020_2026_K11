FROM node:24-bookworm-slim AS frontend
WORKDIR /app
COPY client/frontend/package.json client/frontend/package-lock.json ./
RUN npm ci
COPY client/frontend/ ./
RUN npm run build

FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY config ./config
COPY crypto ./crypto
COPY client ./client
RUN CGO_ENABLED=0 go build -o /out/client ./client

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /out/client /usr/local/bin/client
COPY --from=frontend /app/dist /app/client/frontend/dist
COPY --from=builder /app/config /app/config
ENV CLIENT_PORT=3000
ENV CLIENT_HOST=0.0.0.0
ENV SERVER_URL=http://server:8080
EXPOSE 3000
CMD ["/usr/local/bin/client"]
