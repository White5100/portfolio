# Контроль маршрутов — симулятор телематики и контроль рейсов

Репозиторий: <https://github.com/niktar411/HAKATON-28-11-2026>

Проект под кейс Хантатона 2026: **«Симулятор телематики и интеллектуальный контроль выполнения маршрутов»**. Команда: Никита и Игорь.

Один сайт с двумя разделами:

- **Симулятор** — генерирует GPS-треки автобусов по маршрутам, закладывает события и сохраняет эталонную разметку.
- **Контроль** — находит сходы с маршрута, потерю GPS, выбросы и опоздания, выносит объяснимый вердикт «зачёт / незачёт».

## Кейс

Сегодня транспорт проверяют в основном по факту прохождения остановок. Движение между ними остаётся без контроля: автобус может срезать маршрут, объехать участок или потерять GPS, а рейс всё равно будет засчитан. Перевозчику и городу не хватает объективной картины, а разработчикам — реалистичных данных для проверки алгоритмов.

«Контроль маршрутов» закрывает обе задачи: симулятор создаёт воспроизводимый поток телематики с известной эталонной разметкой, а контролёр сравнивает с ним фактические треки и объясняет каждое нарушение. Подробно — в [`docs/context.md`](docs/context.md).

## Стек

| Слой | Технология |
|---|---|
| Frontend | Svelte 5 (runes), TypeScript, Vite, Tailwind CSS v4 (atomic CSS), HTML5 |
| Backend | Go 1.27+, 5 микросервисов |
| База | PostgreSQL 19+ (отдельная БД на сервис) |
| Периметр | nginx с HTTP/3 (QUIC) и Brotli |
| Контейнеры | Docker Compose |
| CI/хуки | Git hooks, GitHub Actions (client, server, compose, stack + web edge) |

## Статус каркаса

Уже проверено локально:

- `svelte-check`: 0 ошибок, 0 предупреждений; `bun run test`: 7/7.
- `vite build`: собирается.
- `go vet ./...`, `go test ./...`, `go build ./...`: зелёные.
- Полный стек в Docker на PostgreSQL 19: образы собраны, миграции применились,
  `/api/routes` отдаёт 37 маршрутов и 772 остановки.
- Shell e2e: 28 проверок, 6 заложенных инцидентов (4 детектируемых + 2
  визуальных), 100 автобусов, 4/4 найдено, precision = recall = 1.
- Playwright: генерация демо → 100 автобусов на карте → рейс → качество →
  экспорт.
- Web edge: `https://localhost`, SPA, CSP, `Alt-Svc`, Brotli и статика; HTTP/3
  проверен `curl --http3` внутри Docker-сети.
- Нагрузка: 100 автобусов, 20 параллельных клиентов, p95 `/state` 15 мс,
  p95 `/trips` 19 мс; k6-пороги проходят.
- `docker compose config`: валиден.
- GitHub Actions: все четыре job зелёные (`client`, `server`, `compose`,
  `stack + web edge + Playwright`) — run 46178643664.

Пока не проверено:

- холодный старт на чистой машине и прод-деплой с реальным DNS.

Проверить сценарий защиты: `docker compose up -d --build`, открыть
`https://localhost` и пройти шаги из `docs/demo-script.md`.

## Архитектура

```
Браузер (Svelte 5)
   │  /api
   ▼
nginx (HTTP/3, Brotli, TLS) ── статика SPA
   ▼
gateway (единственный публичный Go-процесс)
   ├── routes      маршруты, остановки, расписания
   ├── simulator   сценарии, генерация, ground truth
   ├── checker     события, вердикты, качество
   └── reports     отчёты и экспорт
```

Правила:

- gateway — единственный публичный процесс;
- внутренние вызовы — с `X-Internal-Token`;
- сервис не читает чужую БД;
- новый домен — новый сервис только по решению тимлида.

## Быстрый старт

Если `bun` не в PATH (типичный случай на этой машине), используйте
`C:\Users\nikta\.bun\bin\bun.exe` вместо `bun` или добавьте его в PATH.

```bash
# 1. зависимости клиента
bun install

# 2. окружение
cp .env.example .env

# 3. postgres
bun run db:up

# 4. сервисы (в отдельном терминале)
bun run dev:services

# 5. клиент
bun run dev:client
```

Клиент: `http://127.0.0.1:5173` (Vite проксирует `/api` на gateway `:8080`).

Полный стек в Docker:

```bash
docker compose up -d --build
```

Сайт: `https://localhost` (самоподписанный сертификат) или `http://localhost` с редиректом.

## Команды

| Команда | Что делает |
|---|---|
| `bun run dev:client` | Vite dev-сервер |
| `bun run dev:services` | gateway + routes + simulator + checker + reports |
| `bun run build:client` | сборка SPA в `dist/` |
| `bun run gen:api` | генерация TypeScript-типов из `api/openapi.yaml` |
| `bun run check` | lint + route validation + typecheck + client tests + build + Go vet/test/build |
| `bun run test` | Bun-тесты клиента (`client/src/**/*.test.ts`) |
| `bun run validate:routes` | 37 маршрутов, 772 остановки, остановки ≤ 60 м от геометрии |
| `bun run e2e` | shell+curl e2e по публичному API (нужен запущенный стек) |
| `bun run test:e2e` | Playwright smoke: генерация → карта → рейс → качество → экспорт (нужен `https://localhost`) |
| `powershell -File scripts/check.ps1` | проверка на Windows с fallback Go через Docker |
| `bun run db:up` / `db:down` | Postgres в Docker |
| `bun run seed` | загрузка демо-маршрутов |
| `bun run hooks:install` | включить `.githooks` |

## Структура

```
docs/           контекст, план, архитектура, API, правила чекера, демо
tasks/          backlog и план по дням
server/         Go-микросервисы
client/         Svelte 5 + Tailwind
nginx/          HTTP/3 + Brotli + TLS
demo/           маршруты, сценарий, ground truth
.opencode/      агенты и команды
.githooks/      pre-commit, pre-push, commit-msg
scripts/        dev/check/seed/reset
```

## Документы

- `AGENTS.md` — правила для людей и агентов.
- `docs/context.md` — короткий контекст кейса.
- `docs/plan.md` — план проекта и тайминг.
- `docs/architecture.md` — границы сервисов и данные.
- `docs/api.md` — публичный и внутренний API.
- `docs/checker-rules.md` — правила детекции и вердикта.
- `docs/demo-script.md` — сценарий защиты.
- `docs/retrospective.md` — прошлые ошибки и профилактика.
- `tasks/backlog.md` — P0/P1/P2.

## Важно про окружение

Проект лежит на рабочем столе (OneDrive). Для активной разработки лучше сделать
worktree вне OneDrive:

```bash
git worktree add C:/dev/route-control-work main
```

Так меньше конфликтов синхронизации и случайных блокировок файлов.

## Лицензия и данные

Демо-маршруты и сценарии — синтетические, для хакатона. OSM-данные при
добавлении реальных маршрутов использовать с атрибуцией OpenStreetMap.
