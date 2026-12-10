#!/usr/bin/env bash
set -e

if [ -f .env.local ]; then
  export $(grep -v '^#' .env.local | xargs)
fi

CH_URL="http://${CLICKHOUSE_HOST:-localhost}:${CLICKHOUSE_HTTP_PORT:-8123}?database=${CLICKHOUSE_DATABASE:-energosbyt}"

create_kafka_for_shard() {
  local shard=$1
  local host=$2

  local url="http://${host}:8123?database=${CLICKHOUSE_DATABASE:-energosbyt}"

  echo "Configuring Kafka tables and MVs on ${host} for shard ${shard}..."

  curl -s -f -X POST "${url}" --data-binary "
    CREATE TABLE IF NOT EXISTS energosbyt.kafka_gauge_readings_shard${shard}
    (
        realty_id UInt64,
        user_id UInt64,
        tariff_id UInt64,
        gauge_id UInt64,
        reading_date Date,
        day_kw UInt32,
        night_kw UInt32,
        created_at DateTime
    )
    ENGINE = Kafka
    SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
             kafka_topic_list = 'gauges_shard${shard}',
             kafka_group_name = 'clickhouse_gauges_shard${shard}',
             kafka_format = 'JSONEachRow',
             kafka_num_consumers = 1;
  "

  curl -s -f -X POST "${url}" --data-binary "
    CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_meter_readings_shard${shard}
    TO energosbyt.fact_meter_readings
    AS SELECT
        realty_id,
        user_id,
        tariff_id,
        gauge_id,
        reading_date,
        day_kw,
        night_kw,
        created_at
    FROM energosbyt.kafka_gauge_readings_shard${shard};
  "

  curl -s -f -X POST "${url}" --data-binary "
    CREATE TABLE IF NOT EXISTS energosbyt.kafka_payments_shard${shard}
    (
        realty_id UInt64,
        user_id UInt64,
        price UInt64,
        invoice_deadline Date,
        created_at DateTime
    )
    ENGINE = Kafka
    SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
             kafka_topic_list = 'payments_shard${shard}',
             kafka_group_name = 'clickhouse_payments_shard${shard}',
             kafka_format = 'JSONEachRow',
             kafka_num_consumers = 1;
  "

  curl -s -f -X POST "${url}" --data-binary "
    CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_payments_shard${shard}
    TO energosbyt.fact_payments
    AS SELECT
        realty_id,
        user_id,
        price,
        invoice_deadline,
        created_at
    FROM energosbyt.kafka_payments_shard${shard};
  "
}

# Apply via docker compose exec or direct HTTP
docker compose exec energosbyt_ch1 clickhouse-client -n --query "
CREATE TABLE IF NOT EXISTS energosbyt.kafka_gauge_readings_shard1
(
    realty_id UInt64,
    user_id UInt64,
    tariff_id UInt64,
    gauge_id UInt64,
    reading_date Date,
    day_kw UInt32,
    night_kw UInt32,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'gauges_shard1',
         kafka_group_name = 'clickhouse_gauges_shard1',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_meter_readings_shard1
TO energosbyt.fact_meter_readings
AS SELECT realty_id, user_id, tariff_id, gauge_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.kafka_gauge_readings_shard1;

CREATE TABLE IF NOT EXISTS energosbyt.kafka_payments_shard1
(
    realty_id UInt64,
    user_id UInt64,
    price UInt64,
    invoice_deadline Date,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'payments_shard1',
         kafka_group_name = 'clickhouse_payments_shard1',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_payments_shard1
TO energosbyt.fact_payments
AS SELECT realty_id, user_id, price, invoice_deadline, created_at
FROM energosbyt.kafka_payments_shard1;
"

docker compose exec energosbyt_ch3 clickhouse-client -n --query "
CREATE TABLE IF NOT EXISTS energosbyt.kafka_gauge_readings_shard2
(
    realty_id UInt64,
    user_id UInt64,
    tariff_id UInt64,
    gauge_id UInt64,
    reading_date Date,
    day_kw UInt32,
    night_kw UInt32,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'gauges_shard2',
         kafka_group_name = 'clickhouse_gauges_shard2',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_meter_readings_shard2
TO energosbyt.fact_meter_readings
AS SELECT realty_id, user_id, tariff_id, gauge_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.kafka_gauge_readings_shard2;

CREATE TABLE IF NOT EXISTS energosbyt.kafka_payments_shard2
(
    realty_id UInt64,
    user_id UInt64,
    price UInt64,
    invoice_deadline Date,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'payments_shard2',
         kafka_group_name = 'clickhouse_payments_shard2',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_payments_shard2
TO energosbyt.fact_payments
AS SELECT realty_id, user_id, price, invoice_deadline, created_at
FROM energosbyt.kafka_payments_shard2;
"

docker compose exec energosbyt_ch5 clickhouse-client -n --query "
CREATE TABLE IF NOT EXISTS energosbyt.kafka_gauge_readings_shard3
(
    realty_id UInt64,
    user_id UInt64,
    tariff_id UInt64,
    gauge_id UInt64,
    reading_date Date,
    day_kw UInt32,
    night_kw UInt32,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'gauges_shard3',
         kafka_group_name = 'clickhouse_gauges_shard3',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_meter_readings_shard3
TO energosbyt.fact_meter_readings
AS SELECT realty_id, user_id, tariff_id, gauge_id, reading_date, day_kw, night_kw, created_at
FROM energosbyt.kafka_gauge_readings_shard3;

CREATE TABLE IF NOT EXISTS energosbyt.kafka_payments_shard3
(
    realty_id UInt64,
    user_id UInt64,
    price UInt64,
    invoice_deadline Date,
    created_at DateTime
)
ENGINE = Kafka
SETTINGS kafka_broker_list = 'energosbyt_kafka:29092',
         kafka_topic_list = 'payments_shard3',
         kafka_group_name = 'clickhouse_payments_shard3',
         kafka_format = 'JSONEachRow',
         kafka_num_consumers = 1;

CREATE MATERIALIZED VIEW IF NOT EXISTS energosbyt.mv_kafka_to_payments_shard3
TO energosbyt.fact_payments
AS SELECT realty_id, user_id, price, invoice_deadline, created_at
FROM energosbyt.kafka_payments_shard3;
"

echo "Kafka schema applied successfully."
