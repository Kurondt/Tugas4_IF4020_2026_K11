.PHONY: all build build-server build-client compile test bench run-server run-client run docker-up docker-down report clean

BIN_DIR := bin
FRONTEND_DIR := client/frontend

all: build
	$(MAKE) test

compile:
	go build ./...

build: build-server build-client

build-server:
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/server ./server

$(FRONTEND_DIR)/node_modules/.package-lock.json: $(FRONTEND_DIR)/package.json $(FRONTEND_DIR)/package-lock.json
	npm --prefix $(FRONTEND_DIR) ci --include=dev

build-client: $(FRONTEND_DIR)/node_modules/.package-lock.json
	npm --prefix $(FRONTEND_DIR) run build
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/client ./client

test:
	go test -v ./...

bench:
	go run ./cmd/bench -out-dir benchmarks -warmup 5 -runs 30

run-server: build-server
	./$(BIN_DIR)/server

run-client: build-client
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

report:
	$(MAKE) -C docs/laporan

clean:
	rm -rf $(BIN_DIR) $(FRONTEND_DIR)/dist
