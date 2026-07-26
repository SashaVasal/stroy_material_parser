# stroy_material_parser

Парсер данных с магазинов стройматериалов.

Go modular monolith: DDD-модули с гексагональной архитектурой (ports & adapters).

## Структура

```
.
├── application/main.go   # точка входа, вызывает cmd.Execute()
├── cmd/                  # Cobra-команды: rest, cron-*
├── modules/              # bounded contexts — весь бизнес-код здесь
├── pkg/                  # общие утилиты без бизнес-логики
└── migrations/           # SQL-миграции, схема на модуль
```

## Запуск

```bash
go run ./application rest   # REST API на :8080
```

## Стек (целевой)

Echo v4 · Cobra · PostgreSQL (database/sql + squirrel) · zerolog · testify · mockery

Пока каркас на stdlib — зависимости подключаются вместе с первым модулем.
