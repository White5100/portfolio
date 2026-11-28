# CLAUDE.md

RouteProof — микросервисный проект под кейс «Симулятор телематики и контроль
маршрутов».

Стек: Svelte 5 + TypeScript + Vite + Tailwind v4 (atomic CSS) · Go 1.27+
(gateway, routes, simulator, checker, reports) · PostgreSQL 19+ · nginx HTTP/3 +
Brotli · Docker Compose.

Главные документы:

- `AGENTS.md` — правила работы.
- `docs/context.md` — контекст кейса.
- `docs/plan.md` — план и тайминг.
- `docs/architecture.md` — границы сервисов.
- `docs/api.md` — контракты.
- `docs/checker-rules.md` — правила вердикта.
- `docs/demo-script.md` — сценарий защиты.

Команды:

```bash
bun install
bun run dev:client
bun run dev:services
bun run check
bun run db:up
bun run seed
bun run hooks:install
```

Правила: контракт API первым; сервис не читает чужую БД; gateway — единственный
публичный процесс; внутренние вызовы — с `X-Internal-Token`; никаких внешних
тайлов в runtime демо.
