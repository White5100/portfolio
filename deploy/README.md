# Деплой «Контроль маршрутов»

Прод живёт на сервере `95.174.92.200` (`cool-domain.online`, Ubuntu 24.04,
2 vCPU / 3.8 ГБ RAM). Публичный вход — nginx из контейнера `routeproof-web-1`
с HTTP/3 и Brotli. TLS-сертификат — Let's Encrypt
`/etc/letsencrypt/live/cool-domain.online/`.

## Как это работает

```
GitHub main ──(git fetch раз в минуту)──▶ /srv/routeproof
                                             │
                                  systemd routeproof-deploy.timer
                                             │
                                  docker compose build + up
                                             ▼
                        https://cool-domain.online (80/443, 443/udp)
```

- `routeproof-deploy.timer` запускает `routeproof-deploy` раз в минуту.
- Если `origin/main` не изменился, стек просто проверяется и поднимается.
- Если изменился — `git reset --hard origin/main`, пересборка образов,
  `docker compose up -d`, проверка `/api/health`.
- Параллельная сборка ограничена `COMPOSE_PARALLEL_LIMIT=1`: на 3.8 ГБ RAM
  это медленнее, но не падает по OOM.
- Секреты лежат только на сервере: `/srv/routeproof/.env` и
  `/etc/routeproof/routeproof.env` (0600). В репозиторий они не попадают.

## Файлы на сервере

| Путь | Что |
|---|---|
| `/srv/routeproof` | git-клон `main` |
| `/srv/routeproof/.env` | `INTERNAL_TOKEN` и параметры compose |
| `/etc/routeproof/docker-compose.prod.yml` | прод-override: порты, TLS, домен |
| `/etc/routeproof/routeproof.env` | параметры деплоя |
| `/usr/local/bin/routeproof-deploy` | скрипт деплоя |
| `/etc/systemd/system/routeproof-deploy.{service,timer}` | автодеплой |
| `/etc/letsencrypt/renewal-hooks/deploy/routeproof-web.sh` | рестарт web после продления сертификата |

## Установка с нуля

На сервере, из каталога с этими файлами:

```bash
sudo PUBLIC_BIND_IP=95.174.92.200 \
     PUBLIC_SERVER_NAME=cool-domain.online \
     ./install.sh
```

Скрипт клонирует репозиторий, создаёт `.env`, ставит systemd-юниты,
запускает первую сборку и включает таймер.

GitHub-репозиторий приватный, поэтому сервер ходит в него по deploy key
(`/etc/routeproof/deploy_key`, read-only, добавлен в Settings → Deploy keys).
Повторная установка с этим ключом:

```bash
sudo REPO_URL=git@github.com:niktar411/HAKATON-28-11-2026.git \
     SSH_KEY=/etc/routeproof/deploy_key \
     PUBLIC_BIND_IP=95.174.92.200 \
     PUBLIC_SERVER_NAME=cool-domain.online \
     ./install.sh
```

Перед первым запуском освободите 80/443, если их занимает другой сайт:

```bash
sudo docker stop hackathon-web-1
```

## Ручные операции

```bash
# принудительный деплой текущего main
sudo FORCE_DEPLOY=1 /usr/local/bin/routeproof-deploy

# логи деплоя
journalctl -u routeproof-deploy.service -n 100 --no-pager -f

# статус таймера и контейнеров
systemctl list-timers routeproof-deploy.timer
sudo docker compose -f /srv/routeproof/docker-compose.yml \
  -f /etc/routeproof/docker-compose.prod.yml ps

# откат на предыдущий коммит
cd /srv/routeproof
sudo git reset --hard <sha>
sudo FORCE_DEPLOY=1 /usr/local/bin/routeproof-deploy
```

`FORCE_DEPLOY=1` пересобирает образы даже без нового коммита. Обычный
`systemctl start routeproof-deploy` без переменной ничего не пересобирает,
если `main` не двигался.

## Проверка

```bash
curl -fsS https://cool-domain.online/api/health
curl -sI -H 'Accept-Encoding: br' https://cool-domain.online/ | grep -i content-encoding
curl -sI https://cool-domain.online/ | grep -i alt-svc
```

`/api/health` должен вернуть `"status":"ok"` и `commit`, совпадающий с
`git rev-parse --short origin/main`.

## TLS

Сертификат продлевается `certbot.timer`. Хук
`/etc/letsencrypt/renewal-hooks/deploy/routeproof-web.sh` перезапускает
`routeproof-web-1`, чтобы контейнер перечитал обновлённые файлы из `live/`.

Проверка:

```bash
sudo certbot renew --dry-run
```

## Зеркало GitLab.com

Публичное зеркало нужно для чекпоинтов и оценки. Создаётся один раз:

```bash
sudo GITLAB_TOKEN=<personal access token со scope api> ./setup-gitlab-mirror.sh
```

Скрипт создаёт публичный проект `routeproof` в namespace владельца токена,
пишет `/etc/routeproof/gitlab.env` (0600) и делает первый push `main` + теги.
Дальше каждый успешный деплой пушит `main` в GitLab (force, потому что это
зеркало: правки вносятся только в GitHub). Токен не попадает в git и логи:
для пароля используется `GIT_ASKPASS`.

Проверка:

```bash
sudo cat /etc/routeproof/gitlab.env | grep GITLAB_REMOTE
```

## Ограничения

- Сборка идёт на сервере: первый деплой занимает 10–20 минут, дальше быстрее
  за счёт кеша Docker.
- Порт `8080` (gateway) и `55433` (postgres) слушают только `127.0.0.1`.
- Публичный listener привязан к `PUBLIC_BIND_IP`, а не `0.0.0.0`: на хосте
  уже занят `10.77.0.1:80` (Gitea из старого проекта).
- Старый стек прошлого проекта остановлен, но не удалён: контейнеры и тома
  можно вернуть для отката.
