# Версии зависимостей и инструментов

Проверено 28.11.2026. Источники: npm registry, proxy.golang.org, Docker Hub,
nginx.org, go.dev, GitHub releases.

## Итоговая таблица

| Компонент | Было | Стало | Почему |
|---|---|---|---|
| Go | 1.24 | **1.27.4** | последний стабильный |
| pgx | 5.7.2 | **5.13.0** | последний, требует Go 1.25+ |
| golang.org/x/sync | 0.10.0 | **0.25.0** | последний |
| golang.org/x/text | 0.21.0 | **0.44.0** | последний |
| jackc/puddle | 2.2.2 | **2.2.4** | последний |
| PostgreSQL | 17 | **19.0** | последний мажор |
| nginx | 1.27.4 | **1.31.10** | последний mainline; stable — 1.30.8 |
| OpenSSL | 3.3.2 | **4.1.0** | последний; nginx 1.31 поддерживает OpenSSL 4.0+ |
| Alpine | 3.21 | **3.24.4** | последний стабильный |
| Bun | 1.4.4 | **1.4.5** | последний |
| Svelte | 5.x | **5.59.2** | последний |
| Vite | 6.4.6 | **8.4.0** | последний |
| @sveltejs/vite-plugin-svelte | 5.1.1 | **7.3.2** | требует Vite 8 и Svelte 5.46+ |
| Tailwind CSS | 4.x | **4.3.5** | последний |
| @tailwindcss/vite | 4.x | **4.3.5** | поддерживает Vite 8 |
| svelte-check | 4.x | **4.7.8** | последний |
| TypeScript | 5.9.3 | **6.0.3** + **7.0.2 (tsgo)** | см. ниже |
| Biome | 2.x | **2.6.9** | последний |

## TypeScript 7 и tsgo

TypeScript 7 — нативный компилятор. `svelte-check` 4.7.8 умеет его
использовать, но требует одновременно TypeScript 6 и TypeScript 7:

```json
{
  "devDependencies": {
    "typescript": "~6.0.3",
    "@typescript/native": "npm:typescript@7.0.2"
  },
  "scripts": {
    "check": "svelte-check --tsconfig ./tsconfig.json --tsgo"
  }
}
```

Проверено: `bun run check` → `svelte-check found 0 errors and 0 warnings`.
Без флага `--tsgo` svelte-check падает с требованием установить оба пакета.

## PostgreSQL 19

Major-обновление: каталог данных PostgreSQL 17 несовместим с 19. Начиная с
PostgreSQL 18 официальный образ хранит PGDATA в
`/var/lib/postgresql/<major>/docker`, поэтому volume монтируется в
`/var/lib/postgresql`, а не в `/var/lib/postgresql/data`. Используется новый
volume `pgdata19`: старый `pgdata` с данными PostgreSQL 17 остаётся для
отката. Перед переключением нужно одно из двух:

1. Пересоздать volume и заново засеять демо (данные синтетические).
2. Сделать `pg_dump` каждой БД, поднять PostgreSQL 19, восстановить дампы.

Порядок для варианта 2:

```bash
docker exec routeproof-postgres-1 pg_dump -U routeproof -Fc \
  -d routeproof_routes > /srv/routeproof-backup/routes.dump
docker exec routeproof-postgres-1 pg_dump -U routeproof -Fc \
  -d routeproof_simulator > /srv/routeproof-backup/simulator.dump
docker exec routeproof-postgres-1 pg_dump -U routeproof -Fc \
  -d routeproof_checker > /srv/routeproof-backup/checker.dump
```

После старта PostgreSQL 19:

```bash
for db in routes simulator checker; do
  docker exec -i routeproof-postgres-1 pg_restore -U routeproof \
    --clean --if-exists --no-owner -d "routeproof_$db" \
    < "/srv/routeproof-backup/$db.dump"
done
```

## Как перепроверить

```bash
# клиент
bun outdated

# Go
cd server && go list -m -u all

# Docker-образы
docker run --rm postgres:19.0-alpine3.24 postgres --version

# nginx/OpenSSL в собранном образе
docker run --rm routeproof-web:latest nginx -V
```
