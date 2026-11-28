#!/bin/sh
# Сквозная проверка демо-сценария RouteProof через публичный API.
#
# Проходит весь путь защиты: здоровье стека -> маршруты -> создание сценария ->
# live-состояние -> рейсы и вердикты -> качество против ground truth ->
# события рейса -> экспорт CSV/JSON -> сброс сценария.
#
# Использование:
#   sh scripts/e2e-demo.sh                 # http://127.0.0.1:8080
#   BASE_URL=https://host sh scripts/e2e-demo.sh
#   CURL_FLAGS=-k BASE_URL=https://localhost sh scripts/e2e-demo.sh   # самоподписанный сертификат
#
# Требует: curl, jq. Возвращает 0, только если прошли все шаги.

set -eu

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
# Extra curl flags. Use CURL_FLAGS=-k for a stand with a self-signed certificate.
CURL_FLAGS="${CURL_FLAGS:-}"
BUS_COUNT="${BUS_COUNT:-100}"
SEED="${SEED:-6}"
EXPECTED_ROUTES="${EXPECTED_ROUTES:-37}"
MIN_STOPS="${MIN_STOPS:-772}"

checks=0
failures=0

pass() {
  checks=$((checks + 1))
  printf '  ok   %s\n' "$1"
}

fail() {
  checks=$((checks + 1))
  failures=$((failures + 1))
  printf '  FAIL %s\n' "$1"
}

json() {
  curl -fsS $CURL_FLAGS -m 60 -H 'Content-Type: application/json' "$@"
}

echo "RouteProof e2e: $BASE_URL"

# 1. Стек поднялся.
tries=0
until json "$BASE_URL/api/health" >/dev/null 2>&1; do
  tries=$((tries + 1))
  if [ "$tries" -ge 60 ]; then
    echo "  FAIL стек не отвечает за 120 с" >&2
    exit 1
  fi
  sleep 2
done

health="$(json "$BASE_URL/api/health")"
[ "$(echo "$health" | jq -r '.status')" = "ok" ] && pass "health: ok" || fail "health: не ok"

downstream_bad="$(echo "$health" | jq -r '[.downstream[] | select(.status != "ok")] | length')"
[ "$downstream_bad" = "0" ] && pass "все downstream: ok" || fail "downstream с ошибкой: $downstream_bad"

# 2. Маршруты и остановки.
routes="$(json "$BASE_URL/api/routes")"
route_count="$(echo "$routes" | jq 'length')"
stop_count="$(echo "$routes" | jq '[.[].stops | length] | add // 0')"
[ "$route_count" = "$EXPECTED_ROUTES" ] && pass "маршрутов: $route_count" || fail "маршрутов: $route_count, ожидалось $EXPECTED_ROUTES"
[ "$stop_count" -ge "$MIN_STOPS" ] && pass "остановок: $stop_count (>= $MIN_STOPS)" || fail "остановок: $stop_count, нужно >= $MIN_STOPS"

# 3. Создание сценария.
# Same six-incident mix as the "Сгенерировать демо" button: four detectable
# events plus two visual-only road markers.
scenario="$(json -X POST "$BASE_URL/api/scenarios" -d "{\"name\":\"e2e\",\"bus_count\":$BUS_COUNT,\"route_ids\":[\"route-31\",\"route-40\",\"route-28\"],\"events\":[\"deviation\",\"gps_loss\",\"outlier\",\"delay\",\"accident\",\"congestion\"],\"incident_count\":6,\"seed\":$SEED,\"duration_s\":7200}")"
scenario_id="$(echo "$scenario" | jq -r '.id // empty')"
[ -n "$scenario_id" ] && pass "сценарий создан: $scenario_id" || fail "сценарий не создан"

points="$(echo "$scenario" | jq -r '.points // 0')"
[ "$points" -gt 0 ] && pass "сгенерировано точек: $points" || fail "точек нет"

gt="$(echo "$scenario" | jq -r '.ground_truth_count // 0')"
[ "$gt" = "6" ] && pass "заложено событий: 6 (4 детектируемых + 2 визуальных)" || fail "заложено событий: $gt, ожидалось 6"
visual="$(json "$BASE_URL/api/scenarios/$scenario_id" | jq '[.ground_truth[] | select(.visual_only == true)] | length')"
[ "$visual" = "2" ] && pass "визуальных маркеров: 2" || fail "визуальных маркеров: $visual, ожидалось 2"

# 4. Live-состояние без параметра t (так его запрашивает клиент).
state="$(json "$BASE_URL/api/scenarios/$scenario_id/state")"
buses="$(echo "$state" | jq '.buses | length')"
[ "$buses" = "$BUS_COUNT" ] && pass "на карте автобусов: $buses" || fail "на карте автобусов: $buses, ожидалось $BUS_COUNT"

# 5. Рейсы и вердикты.
trips="$(json "$BASE_URL/api/trips?scenario_id=$scenario_id")"
trip_total="$(echo "$trips" | jq 'length')"
verdict_pass="$(echo "$trips" | jq '[.[] | select(.verdict == "pass")] | length')"
verdict_fail="$(echo "$trips" | jq '[.[] | select(.verdict == "fail")] | length')"

[ "$trip_total" = "$BUS_COUNT" ] && pass "рейсов: $trip_total" || fail "рейсов: $trip_total, ожидалось $BUS_COUNT"
[ "$verdict_fail" -ge 1 ] && pass "рейсов с нарушениями: $verdict_fail" || fail "нет ни одного «незачёта», события не найдены"
[ "$verdict_pass" -ge $((BUS_COUNT * 9 / 10)) ] && pass "рейсов без нарушений: $verdict_pass" || fail "«зачётов» слишком мало: $verdict_pass"

reasons="$(echo "$trips" | jq -r '[.[] | select(.verdict == "fail") | .reasons[]] | unique | join(" | ")')"
[ -n "$reasons" ] && pass "причины есть: $reasons" || fail "у нарушений нет причин"

# 6. Качество против ground truth.
quality="$(json "$BASE_URL/api/scenarios/$scenario_id/quality")"
matched="$(echo "$quality" | jq -r '.matched // 0')"
detectable="$(echo "$quality" | jq -r '.ground_truth // 0')"
precision="$(echo "$quality" | jq -r '.precision // 0')"
recall="$(echo "$quality" | jq -r '.recall // 0')"
[ "$detectable" = "4" ] && pass "детектируемых событий: 4 (визуальные исключены)" || fail "детектируемых событий: $detectable, ожидалось 4"
[ "$matched" = "4" ] && pass "найдено событий: 4 из 4" || fail "найдено событий: $matched из 4"
[ "$precision" = "1" ] && pass "precision: 1" || fail "precision: $precision"
[ "$recall" = "1" ] && pass "recall: 1" || fail "recall: $recall"

# 7. Карточка рейса: метрики, события, GPS-трек.
failed_trip="$(echo "$trips" | jq -r '[.[] | select(.verdict == "fail" and (.metrics.events_count // 0) > 0)][0].id // empty')"
if [ -n "$failed_trip" ]; then
  trip="$(json "$BASE_URL/api/trips/$failed_trip")"
  [ "$(echo "$trip" | jq -r '.verdict')" = "fail" ] && pass "карточка рейса отдаёт вердикт" || fail "карточка рейса без вердикта"
  # A bus that deviates can legitimately miss stops during the detour, so the
  # per-trip check is loose; the fleet-level check below is the real one.
  stops_pct="$(echo "$trip" | jq -r '.metrics.stops_passed_pct // 0')"
  [ "$(echo "$stops_pct" | cut -d. -f1)" -ge 50 ] && pass "прохождение остановок у нарушителя: $stops_pct%" || fail "прохождение остановок у нарушителя: $stops_pct%"

  healthy="$(echo "$trips" | jq '[.[] | select((.metrics.stops_passed_pct // 0) >= 95)] | length')"
  [ "$healthy" -ge $((BUS_COUNT * 8 / 10)) ] && pass "рейсов с полным прохождением: $healthy из $BUS_COUNT" || fail "рейсов с полным прохождением: $healthy из $BUS_COUNT"

  events_count="$(json "$BASE_URL/api/trips/$failed_trip/events" | jq 'length')"
  [ "$events_count" -ge 1 ] && pass "событий у рейса: $events_count" || fail "у рейса нет событий"

  track_count="$(json "$BASE_URL/api/trips/$failed_trip/points" | jq 'length')"
  [ "$track_count" -gt 0 ] && pass "точек трека рейса: $track_count" || fail "трек рейса пуст"
else
  fail "нет рейса с нарушением для проверки карточки"
fi

# 8. Экспорт.
csv_headers="$(curl -fsS $CURL_FLAGS -m 60 -D - -o /tmp/routeproof-e2e.csv "$BASE_URL/api/reports/trips.csv?scenario_id=$scenario_id" || true)"
echo "$csv_headers" | grep -qi 'text/csv' && pass "CSV: correct content-type" || fail "CSV: неверный content-type"

if [ -s /tmp/routeproof-e2e.csv ]; then
  first_bytes="$(head -c 3 /tmp/routeproof-e2e.csv | od -An -tx1 | tr -d ' \n')"
  [ "$first_bytes" = "efbbbf" ] && pass "CSV: BOM для Excel" || fail "CSV: нет BOM (Excel сломает кириллицу)"
  grep -q ';' /tmp/routeproof-e2e.csv && pass "CSV: разделитель ;" || fail "CSV: разделитель не ;"
  # Вердикт в CSV латиницей (pass/fail), кириллица живёт в колонке причин.
  grep -q 'Критичных\|нарушени\|Пропущено\|Сход\|Потеря' /tmp/routeproof-e2e.csv \
    && pass "CSV: кириллица в причинах читается" || fail "CSV: кириллица не найдена"
  rm -f /tmp/routeproof-e2e.csv
else
  fail "CSV: пустой файл"
fi

json_rows="$(json "$BASE_URL/api/reports/trips?scenario_id=$scenario_id" | jq 'length' 2>/dev/null || echo 0)"
[ "$json_rows" -gt 0 ] && pass "JSON-отчёт: $json_rows рейсов" || fail "JSON-отчёт пуст"

# 9. Сброс сценария.
reset_code="$(curl -s $CURL_FLAGS -o /dev/null -w '%{http_code}' -m 60 -X POST "$BASE_URL/api/scenarios/$scenario_id/reset")"
[ "$reset_code" = "200" ] || [ "$reset_code" = "204" ] && pass "сброс сценария: $reset_code" || fail "сброс сценария: HTTP $reset_code"

echo
if [ "$failures" -eq 0 ]; then
  echo "PASS: $checks проверок, ошибок нет"
  exit 0
fi

echo "FAIL: $failures из $checks проверок провалено"
exit 1
