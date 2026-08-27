.PHONY: run build test tidy docker-build docker-up docker-down docker-logs clean mysql-only mysql-init

APP=logic-auth
BIN=bin/server
CONFIG?=configs/config.yaml

run:
	go run ./cmd/server -config $(CONFIG)

build:
	mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/server

tidy:
	GOPROXY=https://goproxy.cn,direct GOSUMDB=off go mod tidy

test:
	go test ./...

docker-build:
	docker compose build

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f auth mysql redis

# Start only MySQL + Redis for local `make run`
mysql-only:
	docker compose up -d mysql redis

# Manually apply schema (useful if mysql volume already existed before SQL was added)
mysql-init:
	mysql -h127.0.0.1 -P$${MYSQL_PORT:-3306} -u$${MYSQL_USER:-logic} -p$${MYSQL_PASSWORD:-logic} < deploy/mysql/01_schema.sql

clean:
	rm -rf bin/
