.PHONY: all build compile test run-backend run-frontend run docker-up docker-down clean

BIN_DIR := bin

all: test build

compile:
	go build ./...

build:
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/backend ./backend
	go build -o $(BIN_DIR)/frontend ./frontend

test:
	go test -v ./...

run-backend: build
	./$(BIN_DIR)/backend

run-frontend: build
	./$(BIN_DIR)/frontend

run: build
	@trap 'kill 0' EXIT; \
	./$(BIN_DIR)/backend & \
	./$(BIN_DIR)/frontend & \
	wait

docker-up:
	docker compose up --build

docker-down:
	docker compose down

clean:
	rm -rf $(BIN_DIR)
