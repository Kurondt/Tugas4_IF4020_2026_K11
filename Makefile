.PHONY: all build compile test run-server run-client run docker-up docker-down clean

BIN_DIR := bin

all: test build

compile:
	go build ./...

build:
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/server ./server
	go build -o $(BIN_DIR)/client ./client

test:
	go test -v ./...

run-server: build
	./$(BIN_DIR)/server

run-client: build
	./$(BIN_DIR)/client

run: build
	@trap 'kill 0' EXIT; \
	./$(BIN_DIR)/server & \
	./$(BIN_DIR)/client & \
	wait

docker-up:
	docker compose up --build

docker-down:
	docker compose down

clean:
	rm -rf $(BIN_DIR)
