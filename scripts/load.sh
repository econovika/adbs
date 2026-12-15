#!/usr/bin/env bash
set -e

if [ -f .env.local ]; then
  export $(grep -v '^#' .env.local | xargs)
fi

CLICKHOUSE_HOST="${CLICKHOUSE_HOST:-localhost}"
CLICKHOUSE_HTTP_PORT="${CLICKHOUSE_HTTP_PORT:-8123}"
CLICKHOUSE_DATABASE="${CLICKHOUSE_DATABASE:-energosbyt}"

CH_URL="http://${CLICKHOUSE_HOST}:${CLICKHOUSE_HTTP_PORT}?database=${CLICKHOUSE_DATABASE}"

echo "Loading CSV files into ClickHouse via distributed wrappers..."

curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+dim_realty_dist+FORMAT+CSV" --data-binary "@data/dim_realty.csv"
curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+dim_gauges_dist+FORMAT+CSV" --data-binary "@data/dim_gauges.csv"
curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+dim_tariffs_dist+FORMAT+CSV" --data-binary "@data/dim_tariffs.csv"
curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+dim_users_dist+FORMAT+CSV" --data-binary "@data/dim_users.csv"
curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+fact_gauge_bindings_dist+FORMAT+CSV" --data-binary "@data/fact_gauge_bindings.csv"
curl -s -f -X POST "${CH_URL}&query=INSERT+INTO+fact_invoice_dist+FORMAT+CSV" --data-binary "@data/fact_invoice.csv"

echo "Data loading completed successfully!"
