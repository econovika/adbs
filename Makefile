.PHONY: build run rund services stop clean gen load schema kafka-schema setup teardown streamer-start streamer-stop
.DEFAULT_GOAL = run

# Runs all services in detached mode.
run:
	docker compose --env-file .env.local up -d --build

# Runs all services without detached mode (for debugging).
rund:
	docker compose --env-file .env.local up --build

# Shows all service statuses.
services:
	docker compose ps

# Stops all running services.
stop:
	docker compose down

# Cleans up all resources including volumes.
clean:
	docker compose down -v

# Builds generator and streamer binaries
build:
	mkdir -p bin
	go build -o bin/generator ./service/cmd/generator/main.go
	go build -o bin/streamer ./service/cmd/streamer/main.go ./service/cmd/streamer/exec.go

# Generates dataset CSV files using binary
gen:
	@if [ ! -f bin/generator ]; then \
		go build -o bin/generator ./service/cmd/generator/main.go; \
	fi
	./bin/generator

# Applies cluster schema migrations using goose
schema:
	@if [ -f .env.local ]; then export $$(grep -v '^#' .env.local | xargs); fi; \
	curl -s -f -X POST "http://$${CLICKHOUSE_HOST:-localhost}:$${CLICKHOUSE_HTTP_PORT:-8123}" --data-binary "CREATE DATABASE IF NOT EXISTS $${CLICKHOUSE_DATABASE:-energosbyt} ON CLUSTER energosbyt;" || true; \
	which goose > /dev/null 2>&1 || go install github.com/pressly/goose/v3/cmd/goose@latest; \
	goose -dir migrations clickhouse "clickhouse://$${CLICKHOUSE_USER:-default}:$${CLICKHOUSE_PASSWORD:-}@$${CLICKHOUSE_HOST:-localhost}:$${CLICKHOUSE_PORT:-9000}/$${CLICKHOUSE_DATABASE:-energosbyt}?dial_timeout=10s" up

# Applies Kafka tables and materialized views to shard heads (ch1, ch3, ch5)
kafka-schema:
	@if [ -f .env.local ]; then \
		export $$(grep -v '^#' .env.local | xargs); \
	fi; \
	docker compose exec -T energosbyt_ch1 clickhouse-client --database "$${CLICKHOUSE_DATABASE:-energosbyt}" -n --query "$$(grep -v '^--' migrations/kafka/shard1/00001_kafka_shard1.sql)"; \
	docker compose exec -T energosbyt_ch3 clickhouse-client --database "$${CLICKHOUSE_DATABASE:-energosbyt}" -n --query "$$(grep -v '^--' migrations/kafka/shard2/00001_kafka_shard2.sql)"; \
	docker compose exec -T energosbyt_ch5 clickhouse-client --database "$${CLICKHOUSE_DATABASE:-energosbyt}" -n --query "$$(grep -v '^--' migrations/kafka/shard3/00001_kafka_shard3.sql)"

# Loads CSV datasets into ClickHouse via *_dist tables
load:
	chmod +x ./scripts/load.sh && ./scripts/load.sh

# Complete setup: creates schemas, generates datasets and loads them into ClickHouse
setup: schema kafka-schema gen load

# Drops all tables in the cluster, cleans Keeper and Kafka
teardown:
	@if [ -f .env.local ]; then export $$(grep -v '^#' .env.local | xargs); fi; \
	docker compose exec -T energosbyt_ch1 clickhouse-client -n --query "DROP VIEW IF EXISTS energosbyt.mv_kafka_to_payments_shard1; DROP TABLE IF EXISTS energosbyt.kafka_payments_shard1; DROP VIEW IF EXISTS energosbyt.mv_kafka_to_meter_readings_shard1; DROP TABLE IF EXISTS energosbyt.kafka_gauge_readings_shard1;" || true; \
	docker compose exec -T energosbyt_ch3 clickhouse-client -n --query "DROP VIEW IF EXISTS energosbyt.mv_kafka_to_payments_shard2; DROP TABLE IF EXISTS energosbyt.kafka_payments_shard2; DROP VIEW IF EXISTS energosbyt.mv_kafka_to_meter_readings_shard2; DROP TABLE IF EXISTS energosbyt.kafka_gauge_readings_shard2;" || true; \
	docker compose exec -T energosbyt_ch5 clickhouse-client -n --query "DROP VIEW IF EXISTS energosbyt.mv_kafka_to_payments_shard3; DROP TABLE IF EXISTS energosbyt.kafka_payments_shard3; DROP VIEW IF EXISTS energosbyt.mv_kafka_to_meter_readings_shard3; DROP TABLE IF EXISTS energosbyt.kafka_gauge_readings_shard3;" || true; \
	docker compose exec -T energosbyt_ch1 clickhouse-client --query "DROP DATABASE IF EXISTS energosbyt ON CLUSTER energosbyt" || true; \
	docker compose exec -T energosbyt_kafka kafka-topics --bootstrap-server localhost:9092 --delete --topic ".*" || true; \
	docker compose exec -T energosbyt_keeper1 rm -rf /var/lib/clickhouse/coordination/log/* /var/lib/clickhouse/coordination/snapshots/* || true; \
	docker compose exec -T energosbyt_keeper2 rm -rf /var/lib/clickhouse/coordination/log/* /var/lib/clickhouse/coordination/snapshots/* || true; \
	docker compose exec -T energosbyt_keeper3 rm -rf /var/lib/clickhouse/coordination/log/* /var/lib/clickhouse/coordination/snapshots/* || true

# Runs streamer producer in the background
streamer-start:
	@if [ ! -f bin/streamer ]; then \
		mkdir -p bin && go build -o bin/streamer ./service/cmd/streamer/main.go ./service/cmd/streamer/exec.go; \
	fi
	nohup ./bin/streamer > streamer.log 2>&1 & echo $$! > streamer.pid

# Stops background streamer producer
streamer-stop:
	@if [ -f streamer.pid ]; then \
		PID=$$(cat streamer.pid); \
		if kill -0 $$PID 2>/dev/null; then \
			kill -TERM $$PID 2>/dev/null || true; \
			for i in $$(seq 1 10); do \
				kill -0 $$PID 2>/dev/null || break; \
				sleep 0.5; \
			done; \
			kill -9 $$PID 2>/dev/null || true; \
		fi; \
		rm -f streamer.pid; \
	fi; \
	pkill -x streamer 2>/dev/null || true
