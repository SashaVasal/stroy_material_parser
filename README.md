# СтройПоиск (stroy_material_parser)

Агрегатор каталогов строительных магазинов Якутска: единый поиск «что где есть и почём».
Фронт и бэк — один Go-проект, один бинарник. Архитектура — DDD-модульный монолит,
гексагональная структура модулей (правила — во внутреннем архитектурном гайде).

## Модули

- `modules/catalog` — ядро: магазины, товары, нормализация названий, извлечение атрибутов,
  поиск (Postgres FTS + pg_trgm). REST: `GET /api/v1/search`, `GET /api/v1/stores`.
- `modules/scraper` — сбор каталогов: cron-адаптер, клиенты источников
  (`mocksource` для сквозного среза, `bitrixhtml` — заготовка). scraper → catalog через порт.
- `modules/web` — серверный HTML-фронт (`html/template` + htmx), шаблоны и статика в `embed.FS`.
  web → catalog через узкий `ISearchPort`.

## Быстрый старт

```bash
cp .env.example .env
make up                 # postgres в docker
make migrate-up         # схема + сиды магазинов (golang-migrate)
go mod tidy
make scrape             # мок-источник заполнит «Металл Торг» демо-товарами
make run                # http://localhost:8080
```

Проверка среза: открыть http://localhost:8080 и поискать «саморез 3.5х35».
API: `curl 'localhost:8080/api/v1/search?q=саморез'`.

## Команды бинарника

- `rest` — веб + REST API; graceful shutdown по SIGINT/SIGTERM, `GET /health`
  (пингует БД) для healthcheck оркестратора.
- `cron-scrape` — один прогон сбора каталогов. Флаги: `--store <slug>`, `--dry-run`,
  `--timeout` (дедлайн прогона, по умолчанию 3h), `--schedule HH:MM` — режим демона
  (запуск каждый день в указанное время, без внешнего cron).

Миграции — golang-migrate (`/migrations`), в проде через init-сервис `migrate`
(официальный образ `migrate/migrate`), локально — `make migrate-up`.

## Прод

```bash
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --build
```

`migrate` — one-shot init перед стартом (backend/scheduler ждут его через
`service_completed_successfully`); `scheduler` гоняет `cron-scrape --schedule 03:00`.

## Дальше по плану

1. Металл Торг: проверить каталоги локально (у них фильтрация по UA/IP), заполнить
   селекторы в `sourceclient/bitrixhtml`.
2. htmx v1.9.12 уже свендорен в статику (`/static/htmx.min.js`).
3. `make go-generate` + табличные тесты сервисов; golden-набор нормализации пополнять
   реальными названиями с каждого нового источника.

## Вежливый парсинг

≤1 запроса/сек к сайту, браузерный User-Agent, уважение robots.txt; предпочитать
sitemap.xml и YML-фиды. Параллельно договариваться с магазинами об официальных фидах.
