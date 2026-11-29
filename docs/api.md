# API

Публичный контракт — `api/openapi.yaml`. Все публичные запросы идут через
gateway. Внутренние вызовы — только с `X-Internal-Token`.

## Публичный API (gateway)

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/api/health` | Агрегированный health: gateway + downstream |
| `GET` | `/api/routes` | Список маршрутов |
| `GET` | `/api/routes/{id}` | Маршрут, остановки, расписание |
| `GET` | `/api/scenarios` | Список сценариев |
| `POST` | `/api/import` | Импорт внешнего GPS-трека как сценария |
| `POST` | `/api/scenarios` | Создать сценарий |
| `POST` | `/api/scenarios/{id}/start` | Запустить playback |
| `POST` | `/api/scenarios/{id}/reset` | Сбросить сценарий |
| `POST` | `/api/scenarios/{id}/incidents` | Добавить инцидент в готовый сценарий и перепроверить |
| `GET` | `/api/scenarios/{id}` | Статус, параметры, ground truth |
| `GET` | `/api/scenarios/{id}/state?t=` | Состояние автобусов на момент t |
| `GET` | `/api/scenarios/{id}/stream` | Состояние потоком (SSE, кадр раз в секунду) |
| `GET` | `/api/scenarios/{id}/quality` | Precision/recall vs ground truth |
| `POST` | `/api/scenarios/{id}/recheck` | Пересчёт событий и вердикта с другими порогами (what-if) |
| `GET` | `/api/scenarios/{id}/hotspots` | Тепловая карта: участки с наибольшим числом событий |
| `GET` | `/api/trips` | Список рейсов (`scenario_id`, фильтры) |
| `GET` | `/api/trips/{id}` | Рейс, метрики, вердикт |
| `GET` | `/api/trips/{id}/events` | События рейса |
| `GET` | `/api/trips/{id}/points` | Фактический GPS-трек рейса |
| `GET` | `/api/reports/trips` | Отчёт по рейсам (JSON) |
| `GET` | `/api/reports/trips.csv` | Отчёт CSV |

## Внутренний API

### routes

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/internal/routes` | Все маршруты |
| `GET` | `/internal/routes/{id}` | Один маршрут |
| `POST` | `/internal/seed` | Загрузить демо-маршруты |
| `GET` | `/health` | Health |

### simulator

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/internal/scenarios` | Создать и сгенерировать сценарий |
| `GET` | `/internal/scenarios` | Список |
| `GET` | `/internal/scenarios/{id}` | Сценарий + ground truth |
| `POST` | `/internal/scenarios/{id}/start` | Старт playback |
| `POST` | `/internal/scenarios/{id}/reset` | Сброс |
| `GET` | `/internal/scenarios/{id}/state?t=` | Позиции на момент t |
| `GET` | `/internal/scenarios/{id}/points` | Все точки (для checker); `?vehicle_id=` — только один автобус |
| `GET` | `/internal/scenarios/{id}/stream` | Состояние потоком (SSE) |
| `POST` | `/internal/scenarios/{id}/incidents` | Добавить тип инцидента и перегенерировать сценарий |
| `GET` | `/health` | Health |

### checker

| Метод | Путь | Назначение |
|---|---|---|
| `POST` | `/internal/check` | Проверить сценарий (`scenario_id`) |
| `GET` | `/internal/trips?scenario_id=` | Рейсы |
| `GET` | `/internal/trips/{id}` | Рейс |
| `GET` | `/internal/trips/{id}/events` | События |
| `GET` | `/internal/trips/{id}/points` | GPS-трек рейса (из simulator) |
| `GET` | `/internal/quality/{scenario_id}` | Качество vs ground truth |
| `POST` | `/internal/scenarios/{id}/recheck` | Пересчёт с порогами из тела (`ThresholdOverrides`) |
| `GET` | `/internal/scenarios/{id}/hotspots` | Агрегация событий по участкам между остановками |
| `GET` | `/health` | Health |

### reports

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/internal/reports/trips?scenario_id=` | JSON |
| `GET` | `/internal/reports/trips.csv?scenario_id=` | CSV |
| `GET` | `/health` | Health |

## Пример создания сценария

```http
POST /api/scenarios
Content-Type: application/json

{
  "name": "demo",
  "bus_count": 60,
  "bus_counts": {"route-10": 20, "route-31": 20, "route-45": 20},
  "route_ids": ["route-10", "route-31", "route-45"],
  "events": ["deviation", "gps_loss", "outlier", "delay"],
  "incident_count": 4,
  "seed": 42,
  "duration_s": 3600,
  "deviation_m": 300,
  "deviation_s": 120,
  "gps_interval_s": 5,
  "gps_loss_s": 360,
  "outlier_m": 1000,
  "delay_s": 420
}
```

`incident_count` задаёт число заложенных инцидентов; типы из `events` распределяются
по кругу. Дополнительные типы `accident` и `congestion` — визуальные метки участка
(авария/пробка), они не входят в precision/recall.

Ответ:

```json
{
  "id": "scn_01J...",
  "status": "generated",
  "bus_count": 100,
  "ground_truth_count": 4
}
```

## Ошибки

Единый формат:

```json
{
  "error": {
    "code": "routes_unavailable",
    "message": "routes service is unavailable",
    "request_id": "..."
  }
}
```

Коды: `bad_request`, `not_found`, `conflict`, `unauthorized`, `forbidden`,
`upstream_unavailable`, `internal`.
