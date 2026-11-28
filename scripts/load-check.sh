#!/bin/sh
# Нагрузочная проверка демо: 100 автобусов, замер /state и /trips (P1-07).
#
# Доказательство для жюри: live-карта опрашивает /state раз в секунду, значит
# ответ должен укладываться в бюджет кадра с большим запасом.
#
# Это конкурентная проверка на curl: CONCURRENCY параллельных клиентов,
# ROUNDS волн на endpoint. Она не заменяет k6, но и не меряет один клиент.
# Для честного load-теста с VU и порогами используйте scripts/load-check.js:
#   k6 run -e BASE_URL=https://localhost -e VUS=20 scripts/load-check.js
#
# Использование:
#   sh scripts/load-check.sh                  # http://127.0.0.1:8080
#   BASE_URL=https://localhost CURL_FLAGS=-k sh scripts/load-check.sh
#
# Переменные: BUSES (100), ROUNDS (50), CONCURRENCY (20),
#             P95_STATE_MS (300), P95_TRIPS_MS (800).

set -eu

# Numbers from curl use a dot; ru_RU locale makes mawk read "0.011" as 0.
export LC_ALL=C

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
CURL_FLAGS="${CURL_FLAGS:-}"
BUSES="${BUSES:-100}"
ROUNDS="${ROUNDS:-50}"
CONCURRENCY="${CONCURRENCY:-20}"
P95_STATE_MS="${P95_STATE_MS:-300}"
P95_TRIPS_MS="${P95_TRIPS_MS:-800}"
TOTAL_REQUESTS=$((ROUNDS * CONCURRENCY))
export CURL_FLAGS

json() {
  curl -fsS $CURL_FLAGS -m 60 -H 'Content-Type: application/json' "$@"
}

percentile() {
  # $1 = файл с числами (секунды), $2 = процентиль (0..100) -> миллисекунды
  sort -n "$1" | awk -v p="$2" '
    { values[NR] = $1 }
    END {
      if (NR == 0) { print 0; exit }
      idx = int((p / 100) * NR + 0.999999)
      if (idx < 1) idx = 1
      if (idx > NR) idx = NR
      printf "%.0f\n", values[idx] * 1000
    }'
}

measure() {
  # $1 = url, $2 = файл "HTTP status time_total", $3 = всего запросов
  : > "$2"
  awk -v n="$3" 'BEGIN { for (i = 1; i <= n; i++) print i }' | xargs -P "$CONCURRENCY" -I{} sh -c \
    'curl -s $CURL_FLAGS -o /dev/null -w "%{http_code} %{time_total}\n" -m 30 "$1"' _ "$1" >> "$2"
}

# Only 2xx responses may enter the latency percentile. A 500 or a refused
# connection must fail the run instead of looking like a fast response.
split_status() {
  # $1 = raw file, $2 = clean times, $3 = label
  awk '$1 ~ /^2[0-9][0-9]$/ { print $2 }' "$1" > "$2"
  bad="$(awk '$1 !~ /^2[0-9][0-9]$/' "$1" | wc -l | tr -d ' ')"
  if [ "$bad" -gt 0 ]; then
    echo "  FAIL ${3}: ${bad} non-2xx или оборванных ответов"
    awk '$1 !~ /^2[0-9][0-9]$/ { counts[$1]++ } END { for (s in counts) printf "       %s x %d\n", s, counts[s] }' "$1"
    failures=$((failures + 1))
  fi
  if [ ! -s "$2" ]; then
    echo "  FAIL ${3}: нет успешных ответов для перцентиля"
    failures=$((failures + 1))
  fi
}

echo "RouteProof load check: $BASE_URL, автобусов $BUSES, ${CONCURRENCY} параллельных клиентов, ${ROUNDS} волн"

# Прогреваем стек, чтобы первый запрос не портил статистику.
json "$BASE_URL/api/health" >/dev/null

scenario="$(json -X POST "$BASE_URL/api/scenarios" -d "{\"name\":\"load\",\"bus_count\":$BUSES,\"route_ids\":[\"route-10\",\"route-31\",\"route-45\"],\"events\":[\"deviation\",\"gps_loss\",\"outlier\",\"delay\"],\"incident_count\":4,\"seed\":42,\"duration_s\":3600}")"
scenario_id="$(echo "$scenario" | jq -r '.id // empty')"
[ -n "$scenario_id" ] || { echo "FAIL: сценарий не создан" >&2; exit 1; }

points="$(echo "$scenario" | jq -r '.points // 0')"
echo "сценарий $scenario_id, точек $points"

tmp_state_raw="$(mktemp)"
tmp_trips_raw="$(mktemp)"
tmp_state="$(mktemp)"
tmp_trips="$(mktemp)"
trap 'rm -f "$tmp_state_raw" "$tmp_trips_raw" "$tmp_state" "$tmp_trips"' EXIT

failures=0

# The fleet size is part of the claim: a fast response with six buses is not
# a 100-bus load test.
buses="$(json "$BASE_URL/api/scenarios/$scenario_id/state" | jq '.buses | length')"
if [ "$buses" = "$BUSES" ]; then
  echo "  ok   /state отдаёт автобусов: $buses"
else
  echo "  FAIL /state отдаёт автобусов: $buses, ожидалось $BUSES"
  failures=$((failures + 1))
fi

started="$(date +%s)"
measure "$BASE_URL/api/scenarios/$scenario_id/state" "$tmp_state_raw" "$TOTAL_REQUESTS"
measure "$BASE_URL/api/trips?scenario_id=$scenario_id" "$tmp_trips_raw" "$TOTAL_REQUESTS"
elapsed=$(( $(date +%s) - started ))
[ "$elapsed" -gt 0 ] || elapsed=1
rps=$(( (TOTAL_REQUESTS * 2) / elapsed ))
echo "всего $((TOTAL_REQUESTS * 2)) запросов за ${elapsed} с (~${rps} req/s при ${CONCURRENCY} клиентах)"

split_status "$tmp_state_raw" "$tmp_state" "/state"
split_status "$tmp_trips_raw" "$tmp_trips" "/trips"

state_p50="$(percentile "$tmp_state" 50)"
state_p95="$(percentile "$tmp_state" 95)"
state_max="$(sort -n "$tmp_state" | tail -1 | awk '{printf "%.0f", $1 * 1000}')"
trips_p50="$(percentile "$tmp_trips" 50)"
trips_p95="$(percentile "$tmp_trips" 95)"
trips_max="$(sort -n "$tmp_trips" | tail -1 | awk '{printf "%.0f", $1 * 1000}')"

echo
echo "GET /api/scenarios/{id}/state   p50 ${state_p50} ms · p95 ${state_p95} ms · max ${state_max} ms"
if [ -s "$tmp_state" ] && [ "$state_p95" -le "$P95_STATE_MS" ]; then
  echo "  ok   p95 ${state_p95} ms <= ${P95_STATE_MS} ms (бюджет кадра 1000 ms)"
else
  echo "  FAIL p95 ${state_p95} ms > ${P95_STATE_MS} ms или нет успешных ответов"
  failures=$((failures + 1))
fi

echo "GET /api/trips?scenario_id=…    p50 ${trips_p50} ms · p95 ${trips_p95} ms · max ${trips_max} ms"
if [ -s "$tmp_trips" ] && [ "$trips_p95" -le "$P95_TRIPS_MS" ]; then
  echo "  ok   p95 ${trips_p95} ms <= ${P95_TRIPS_MS} ms"
else
  echo "  FAIL p95 ${trips_p95} ms > ${P95_TRIPS_MS} ms или нет успешных ответов"
  failures=$((failures + 1))
fi

echo
if [ "$failures" -eq 0 ]; then
  echo "PASS: $BUSES автобусов укладываются в бюджет"
  exit 0
fi
echo "FAIL: $failures проверок не прошли"
exit 1
