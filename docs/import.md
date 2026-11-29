# Импорт данных кейса

Система принимает телематику в формате кейса и геометрию в WKT/GeoJSON.
Это позволяет прогнать реальные примеры через тот же чекер, что и синтетику.

## 1. Телеметрия CSV

Формат кейса:

```csv
"DeviceCode","Longitude","Latitude","Speed","Course","DeviceTime"
"1403MK1",68.9906717934382,60.99837656675581,21,179,2026-11-24 04:00:00
```

Формат из `point-format.md` тоже подходит:

```csv
vehicle_id,timestamp,latitude,longitude,speed_kmh,course
V01,2025-09-19T06:53:08+05:00,61.036896,76.09333,2,112
```

Правила:

- имена колонок регистронезависимы, порядок любой;
- `DeviceCode`/`vehicle_id`, `DeviceTime`/`timestamp`, `Latitude`/`latitude`,
  `Longitude`/`longitude`, `Speed`/`speed_kmh`, `Course`/`course`;
- необязательный `trip_id` разделяет рейсы одного ТС;
- время без часового пояса трактуется в `timezone_offset_min`
  (по умолчанию `300`, то есть +05:00);
- поддерживаются запятая и точка с запятой, BOM и кавычки.

### Через UI

«Сценарий» → «Импорт реального трека» → выбрать маршрут → выбрать CSV.
Для CSV парсинг идёт на сервере, поэтому формат кейса читается как есть.

### Через API

```bash
curl -X POST "$BASE/api/import/csv" \
  -H 'Content-Type: application/json' \
  -d "$(jq -Rs '{name:"case1",route_id:"case-2-forward",csv:.}' case1.csv)"
```

Ответ содержит `id`, `points`, `vehicles`, `trips`; сценарий сразу проверяется
теми же правилами зачёта.

## 2. Маршрут из WKT/GeoJSON

```bash
curl -X POST "$BASE/api/routes" -H 'Content-Type: application/json' -d '{
  "id": "case-2-forward",
  "name": "Маршрут №2, прямое",
  "direction": "forward",
  "geometry": "LINESTRING (68.99043 60.9982823, 68.990688 60.998291, 69.011364 61.004543)",
  "stops": [
    {"id":"s1","name":"Промышленная","lon":68.99043,"lat":60.9982823,"seq":1,"scheduled_offset_s":0}
  ],
  "schedule": [
    {"trip_id":"case-2-forward-1","direction":"forward","start_time":"09:00","interval_s":0}
  ]
}'
```

`geometry` принимает WKT `LINESTRING`, GeoJSON `LineString`/`Feature` и массив
`[[lon,lat],...]`. Остановка дальше 2 км от линии отклоняется — это ловит
перепутанные широту и долготу.

Направления из кейса импортируются как два маршрута:
`case-2-forward` и `case-2-reverse` с полем `direction`.

## 3. Конвертер файлов кейса

Скрипт `scripts/import-case.py` читает пару WKT, `op_coordinates.csv` и
`Расписание.xls`, исправляет перепутанные `latitude`/`longitude` в CSV и
собирает два route JSON:

```bash
python scripts/import-case.py \
  --dir /path/to/case \
  --id case-2 \
  --name "Маршрут №2 (Ханты-Мансийск)" \
  --out demo/case-routes

curl -X POST "$BASE/api/routes" -H 'Content-Type: application/json' \
  --data-binary @demo/case-routes/case-2-forward.json
curl -X POST "$BASE/api/routes" -H 'Content-Type: application/json' \
  --data-binary @demo/case-routes/case-2-reverse.json
```

Для XLS нужен `olefile` (`pip install olefile`): файл кейса — BIFF8, который
`xlrd` не открывает. Если XLS нет, передайте `--schedule-json` с объектом
`{"forward":{"departures":[...],"stops":[...]},"reverse":{...}}`.

Скрипт печатает предупреждения, если остановка дальше 100 м от геометрии.

### Второй источник: `case2-data.zip`

В архиве лежит `data/routes.json` РНИС (Приобье и Мегион, 5 вариантов,
23 остановки) с `shape` в порядке `[lat, lon]`. Конвертер читает zip напрямую:

```bash
python scripts/import-case.py \
  --routes-json /path/to/case2-data.zip \
  --out demo/case-routes/rnis
```

Готовые файлы уже лежат в `demo/case-routes/rnis/`; импортируются тем же
`POST /api/routes`.

## 4. Контрольные пункты

```bash
curl -X PUT "$BASE/api/routes/case-2-forward/control-points" \
  -H 'Content-Type: application/json' -d '{
  "control_points": [
    {"id":"cp-1","name":"КП Промышленная","lon":68.99043,"lat":60.9982823,"seq":1,"scheduled_offset_s":600}
  ]
}'
```

В UI то же самое: «Сценарий» → «Контрольные пункты» → выбрать маршрут,
добавить точку и плановое время. КП засчитывается в радиусе 100 м и в окне
−10/+15 мин.

## 5. Ограничения

- Один трек без `trip_id` считается одним рейсом; несколько кругов в одном
  файле нужно помечать `trip_id` или грузить отдельными файлами.
- Для маршрута хранится одна геометрия; направления — это отдельные записи
  `case-2-forward` / `case-2-reverse`.
- Реальные треки не содержат ground truth, поэтому precision/recall на них
  пустые; события и вердикт всё равно считаются.
