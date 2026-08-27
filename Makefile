.PHONY: run build test tidy docker-build docker-up docker-down docker-logs clean mysql-only mysql-init

BIN=bin/server

run:
	go run ./cmd/server

build:
	mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o $(BIN) ./cmd/server

tidy:
	GOPROXY=https://goproxy.cn,direct go mod tidy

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

mysql-only:
	docker compose up -d mysql redis

# Apply schema via the running MySQL container (no local mysql client needed)
mysql-init: mysql-only
	@echo "waiting for mysql..."
	@for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do \
		docker compose exec -T mysql mysqladmin ping -h127.0.0.1 -uroot -p$${MYSQL_ROOT_PASSWORD:-rootpass} --silent && break; \
		sleep 2; \
	done
	docker compose exec -T mysql mysql -uroot -p$${MYSQL_ROOT_PASSWORD:-rootpass} < deploy/mysql/01_schema.sql
	@echo "schema applied"

clean:
	rm -rf bin/
