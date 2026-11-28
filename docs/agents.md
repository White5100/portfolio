# Структура агентов

Агенты работают в одном репозитории, но с разными зонами. Один блок — один
issue, одна ветка, один worktree. Автор не ревьюит сам себя.

## Роли

| Агент | Файл | Зона | Не делает |
|---|---|---|---|
| Orchestrator | `.opencode/agents/orchestrator.md` | План, приоритеты, раздача задач, приёмка | Не пишет код без необходимости |
| Architect | `.opencode/agents/architect.md` | Контракты API, границы сервисов, схема данных | Не верстает UI |
| Backend | `.opencode/agents/backend.md` | Go-сервисы, БД, миграции, тесты | Не меняет контракт без architect |
| Frontend | `.opencode/agents/frontend.md` | Svelte 5, Tailwind, карта, экраны | Не читает чужие БД |
| Data | `.opencode/agents/data.md` | Маршруты, остановки, расписания, сценарии, ground truth | Не пишет бизнес-логику чекера |
| QA | `.opencode/agents/qa.md` | Тесты, e2e, нагрузка, приёмка | Не правит прод-код без issue |
| Red Team | `.opencode/agents/red-team.md` | Поиск kill-shot, проверка критериев | Не правит код |
| Demo | `.opencode/agents/demo.md` | Презентация, демо-сценарий, слайды, QR | Не меняет архитектуру |

## Порядок работы

1. **Orchestrator** читает `docs/context.md`, `docs/plan.md`, `tasks/backlog.md`,
   создаёт issues и назначает владельцев.
2. **Architect** фиксирует контракт (`api/openapi.yaml`, `docs/api.md`,
   `docs/data-model.md`). Пока контракт не согласован, backend/frontend не
   придумывают поля.
3. **Data** готовит `demo/routes/*.json` и `demo/scenarios/demo.json` с ground
   truth.
4. **Backend** реализует сервисы по контракту; **Frontend** — экраны по
   контракту и дизайн-токенам.
5. **QA** проверяет сквозной сценарий, 375px, холодный старт, сброс демо.
6. **Red Team** ищет kill-shot перед заморозкой.
7. **Demo** собирает защиту по `docs/demo-script.md`.

## Handoff

| От | Кому | Что передаёт |
|---|---|---|
| Architect | Backend/Frontend | Контракт, схема, примеры, критерии приёмки |
| Data | Backend/Frontend | JSON-маршруты, сценарий, ground truth |
| Backend | Frontend | Реальные ответы API, коды ошибок |
| Frontend | QA | Экраны, состояния, селекторы для e2e |
| QA | Orchestrator | PASS/FAIL с доказательствами |
| Red Team | Orchestrator | REJECT/WARN/PASS + kill-shots |
| Demo | Orchestrator | Сценарий, слайды, план Б |

## Правила коммуникации

- В issue — критерий приёмки и доказательство.
- В PR — `Closes #N`, что проверено, что нет.
- Если контракт меняется — сначала PR в `api/openapi.yaml` и `docs/api.md`,
  потом код.
- Если не хватает данных — issue с вопросом заказчику, не догадка.

## Модели (рекомендация)

| Агент | Модель |
|---|---|
| Orchestrator | deepseek-v4-pro / qwen4-max |
| Backend | kimi-k2.7-code / deepseek-v4-pro |
| Frontend | kimi-k2.7-code |
| Data | deepseek-v4.1-flash |
| QA | deepseek-v4.1-flash + ревью grok-4.7 |
| Red Team | отдельное семейство, не автор кода |
| Demo | gemini-4-argon (мультимодальная) |

Модели — рекомендация; главное правило: ревьюер другого семейства, автор не
проверяет сам себя.
