#!/bin/sh
# Fills the demo of docker/demo/compose.yaml: sample databases on its three servers, then — through the console's
# own API — the servers, two destinations, a few jobs, three more users and one run of every job.
# Run it once, after `docker compose -f docker/demo/compose.yaml up -d`. Fictitious data only.
set -eu
cd "$(dirname "$0")/.."
dc() { docker compose -f docker/demo/compose.yaml "$@"; }
URL=${URL:-http://127.0.0.1:8090}
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

echo "waiting for the console and the databases…"
for i in $(seq 1 60); do
  curl -fs "$URL/api/health" > /dev/null 2>&1 &&
    dc exec -T mariadb sh -c 'mariadb -uroot -p"$MARIADB_ROOT_PASSWORD" -e "select 1"' > /dev/null 2>&1 &&
    dc exec -T mysql sh -c 'mysql -uroot -p"$MYSQL_ROOT_PASSWORD" -e "select 1"' > /dev/null 2>&1 &&
    dc exec -T postgres pg_isready -U postgres > /dev/null 2>&1 && break
  sleep 2
done

echo "sample databases…"
dc exec -T mariadb sh -c 'mariadb -uroot -p"$MARIADB_ROOT_PASSWORD"' <<'SQL'
CREATE DATABASE IF NOT EXISTS shop; CREATE DATABASE IF NOT EXISTS crm; CREATE DATABASE IF NOT EXISTS warehouse;
USE shop; -- the sequence tables (seq_1_to_N) are looked up in the current database
CREATE TABLE IF NOT EXISTS shop.products (id INT PRIMARY KEY, name VARCHAR(80), price DECIMAL(9,2));
REPLACE INTO shop.products SELECT seq, CONCAT('Product ', seq), ROUND(RAND(seq) * 500, 2) FROM seq_1_to_2000;
CREATE TABLE IF NOT EXISTS shop.orders (id INT PRIMARY KEY, product_id INT, quantity INT, placed_at DATETIME);
REPLACE INTO shop.orders SELECT seq, 1 + seq % 2000, 1 + seq % 7, NOW() - INTERVAL seq MINUTE FROM seq_1_to_40000;
CREATE TABLE IF NOT EXISTS crm.contacts (id INT PRIMARY KEY, name VARCHAR(80), email VARCHAR(120));
REPLACE INTO crm.contacts SELECT seq, CONCAT('Contact ', seq), CONCAT('contact', seq, '@example.com') FROM seq_1_to_5000;
-- large enough for a run to be seen in progress
CREATE TABLE IF NOT EXISTS warehouse.movements (id INT PRIMARY KEY, item VARCHAR(40), note VARCHAR(200), moved_at DATETIME);
REPLACE INTO warehouse.movements SELECT seq, CONCAT('item-', seq % 9000), REPEAT(MD5(seq), 5), NOW() - INTERVAL seq SECOND FROM seq_1_to_1500000;
SQL
dc exec -T mysql sh -c 'mysql -uroot -p"$MYSQL_ROOT_PASSWORD"' <<'SQL'
CREATE DATABASE IF NOT EXISTS billing; CREATE DATABASE IF NOT EXISTS inventory;
CREATE TABLE IF NOT EXISTS billing.invoices (id INT PRIMARY KEY, customer VARCHAR(80), total DECIMAL(10,2));
SET SESSION cte_max_recursion_depth = 100000;
REPLACE INTO billing.invoices WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20000)
  SELECT i, CONCAT('Customer ', i % 700), ROUND(RAND(i) * 3000, 2) FROM n;
CREATE TABLE IF NOT EXISTS inventory.items (id INT PRIMARY KEY, sku VARCHAR(40), stock INT);
REPLACE INTO inventory.items WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 8000)
  SELECT i, CONCAT('SKU-', i), i % 250 FROM n;
SQL
dc exec -T postgres psql -q -U postgres <<'SQL'
SELECT 'CREATE DATABASE analytics' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'analytics') \gexec
SELECT 'CREATE DATABASE app' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'app') \gexec
\c analytics
CREATE TABLE IF NOT EXISTS events (id BIGINT PRIMARY KEY, kind TEXT, at TIMESTAMPTZ);
INSERT INTO events SELECT g, 'event-' || g % 12, now() - g * interval '1 minute' FROM generate_series(1, 60000) g ON CONFLICT DO NOTHING;
\c app
CREATE TABLE IF NOT EXISTS accounts (id INT PRIMARY KEY, name TEXT);
INSERT INTO accounts SELECT g, 'Account ' || g FROM generate_series(1, 3000) g ON CONFLICT DO NOTHING;
SQL
# the bucket of the S3 destination, made with the rclone of the console's image
dc exec -T -e RCLONE_CONFIG_DEMO_TYPE=s3 -e RCLONE_CONFIG_DEMO_PROVIDER=Other -e RCLONE_CONFIG_DEMO_ENDPOINT=http://rustfs:9000 \
  -e RCLONE_CONFIG_DEMO_ACCESS_KEY_ID=demoaccess -e RCLONE_CONFIG_DEMO_SECRET_ACCESS_KEY=demo-secret-2026 \
  webbackup rclone mkdir demo:demo-backups

# the console's API: a session cookie, and the header it demands on writes
api() { # api METHOD PATH [JSON]
  curl -fsS -b "$JAR" -c "$JAR" -X "$1" -H 'X-Requested-With: webbackup' -H 'Content-Type: application/json' ${3:+-d "$3"} "$URL/api$2"
}
id() { sed -E 's/^\{"id":([0-9]+).*/\1/'; }
api POST /auth/login '{"username":"admin","password":"demo-admin-2026"}' > /dev/null

echo "servers, destinations, jobs, users…"
MARIA=$(api POST /servers '{"name":"db-maria-01","engine":"mysql","host":"mariadb","port":3306,"db_user":"root","db_password":"demo-maria-2026","mode":"direct"}' | id)
MYSQL=$(api POST /servers '{"name":"db-mysql-01","engine":"mysql","host":"mysql","port":3306,"db_user":"root","db_password":"demo-mysql-2026","mode":"direct"}' | id)
PG=$(api POST /servers '{"name":"db-pg-01","engine":"postgres","host":"postgres","port":5432,"db_user":"postgres","db_password":"demo-postgres-2026","mode":"direct"}' | id)
for s in $MARIA $MYSQL $PG; do api POST "/servers/$s/test" > /dev/null; done
DISK=$(api POST /storages '{"name":"local-disk","kind":"local","path":"/data/backups"}' | id)
S3=$(api POST /storages '{"name":"s3-offsite","kind":"s3","endpoint":"http://rustfs:9000","region":"us-east-1","bucket":"demo-backups","prefix":"databases","access_key":"demoaccess","secret_key":"demo-secret-2026","path_style":true}' | id)
for s in $DISK $S3; do api POST "/storages/$s/test" > /dev/null; done

job() { # job NAME SERVER STORAGE SCOPE DATABASES CRON DAYS MONTHS YEARS
  api POST /jobs "{\"name\":\"$1\",\"server_id\":$2,\"storage_id\":$3,\"scope\":\"$4\",\"databases\":$5,\"exclude\":[],\"critical\":[],\"cron\":\"$6\",\"retention_days\":$7,\"retention_months\":$8,\"retention_years\":$9,\"enabled\":true,\"notify\":\"never\",\"recipients\":\"\"}" | id
}
J1=$(job shop-and-crm-nightly "$MARIA" "$S3" selected '["shop","crm"]' '5 3 * * *' 7 3 1)
J2=$(job warehouse-nightly "$MARIA" "$S3" selected '["warehouse"]' '30 2 * * *' 14 6 0)
J3=$(job billing-every-6h "$MYSQL" "$DISK" selected '["billing"]' '0 */6 * * *' 7 0 0)
J4=$(job mysql-all-weekly "$MYSQL" "$S3" all '[]' '30 2 * * 0' 30 12 2)
J5=$(job postgres-nightly "$PG" "$S3" all '[]' '15 3 * * *' 7 3 1)
# one job that names a database the server does not have: its run ends partial, as a real one would
J6=$(job reports-monthly "$MARIA" "$DISK" selected '["crm","reports_2019"]' '0 4 1 * *' 0 0 0)

api POST /users '{"username":"maria.silva","full_name":"Maria Silva","role":"operator","enabled":true,"password":"demo-operator-2026"}' > /dev/null
api POST /users '{"username":"joao.souza","full_name":"João Souza","role":"read","enabled":true,"password":"demo-readonly-2026"}' > /dev/null
api POST /users '{"username":"auditor","full_name":"Audit Report","role":"report","enabled":true,"password":"demo-report-2026"}' > /dev/null

echo "one run of every job…"
for j in $J1 $J3 $J4 $J5 $J6 $J2 $J1 $J3; do
  api POST "/jobs/$j/run" > /dev/null
  for i in $(seq 1 90); do api GET /jobs | grep -q '"active":true' || break; sleep 1; done
done
echo "done: $URL  (admin / demo-admin-2026)"
