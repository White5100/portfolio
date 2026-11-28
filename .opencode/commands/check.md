---
description: Полная проверка проекта перед PR
---

Запусти и покажи результат:

```bash
bun run lint
bun --cwd client run check
bun --cwd client run build
cd server && go vet ./... && go test ./... && go build ./...
docker compose config
```

Если Go не установлен локально:

```bash
MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/src" -w /src/server golang:1.27.4-alpine3.24 sh -c "go vet ./... && go test ./... && go build ./..."
```

В ответе раздели: что прошло, что упало, что не проверялось и почему.
