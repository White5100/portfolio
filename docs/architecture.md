# Архитектура

## Схема

```
Браузер (Svelte 5 + SVG/Canvas)
   │  /api
   ▼
nginx (HTTP/3, Brotli, TLS, статика SPA)
   ▼
gateway (публичный API, прокси, health)
   ├── routes      :8091
   ├── simulator   :8092
   ├── checker     :8093
   └── reports     :8094
        │
   PostgreSQL (отдельная БД на сервис)
```

## Сервисы

| Сервис | Порт | Ответственность | БД |
|---|---:|---|---|
| gateway | 8080 | публичный API, CORS, прокси, health-агрегация | нет |
| routes | 8091 | маршруты, остановки, расписания | `routeproof_routes` |
| simulator | 8092 | сценарии, генерация точек, ground truth | `routeproof_simulator` |
| checker | 8093 | события, рейсы, вердикты, качество | `routeproof_checker` |
| reports | 8094 | отчёты, CSV/JSON | нет (читает checker) |

## Правила

1. **gateway — единственный публичный процесс.** Внутренние сервисы не
   публикуют порты наружу.
2. **Внутренние вызовы — с `X-Internal-Token`.** Gateway добавляет токен;
   сервисы проверяют его на `/internal/*`.
3. **Сервис не читает чужую БД.** Нужны данные — идём через внутренний API.
4. **Один домен — один сервис.** Новый сервис — только по решению тимлида.
5. **Контракт — `api/openapi.yaml`.** Публичные пути меняются только через PR
   с обновлением контракта.

## Потоки

### Создание сценария

```
клиент → gateway → simulator
simulator → routes (маршруты) → генерация точек + ground truth
simulator → checker (batch точек)
checker → routes (геометрия) → расчёт событий/вердикта
checker → simulator (ground truth) → quality
```

### Live-карта

```
клиент → gateway → simulator /stream        (SSE, кадр раз в секунду)
клиент → gateway → simulator /state?t=...   (откат на polling 1 с)
клиент → gateway → checker /hotspots        (тепловая карта)
клиент → gateway → checker /trips           (список рейсов)
```

### Отчёт

```
клиент → gateway → reports → checker /trips → CSV/JSON
```

## Отказоустойчивость

| Отказ | Поведение |
|---|---|
| routes недоступен | simulator/checker возвращают 503 с кодом `routes_unavailable`; gateway показывает деградацию |
| simulator недоступен | live-карта показывает последнее состояние + ошибку; сценарий не стартует |
| checker недоступен | рейсы и качество показывают ошибку; генерация продолжается |
| reports недоступен | экспорт показывает ошибку, остальное работает |
| БД сервиса недоступна | `/health` сервиса `degraded`; gateway агрегирует |
| внешний интернет пропал | карта работает на локальном SVG/GeoJSON; демо не ломается |

## Порты и окружение

| Переменная | Значение |
|---|---|
| `GATEWAY_PORT` | 8080 |
| `ROUTES_PORT` | 8091 |
| `SIMULATOR_PORT` | 8092 |
| `CHECKER_PORT` | 8093 |
| `REPORTS_PORT` | 8094 |
| `INTERNAL_TOKEN` | общий секрет для внутренних вызовов |
| `*_DATABASE_URL` | строка подключения к БД сервиса |

## Технологические решения

- **Svelte 5 + Vite + Tailwind v4** — быстрый SPA, atomic CSS, runes.
- **Go + stdlib HTTP** — меньше зависимостей, предсказуемая сборка.
- **pgx + простой мигратор** — PostgreSQL без ORM.
- **nginx + ngx_brotli + HTTP/3** — периметр из каркаса; конфиг готов.
- **SVG/Canvas карта** — не зависит от внешних тайлов; Leaflet можно добавить
  позже как слой.

## ADR

- `docs/adr/0001-microservices.md`
- `docs/adr/0002-svelte5-atomic-css.md`
- `docs/adr/0003-http3-brotli.md`
- `docs/adr/0004-offline-map.md`
