# 04 — Разработка

## Требования

- Go `1.26.0` (см. `go.mod`).
- Доступ к модулям из `go.mod`: `github.com/google/uuid`, `github.com/nats-io/nats.go`, `go.opentelemetry.io/otel/trace`.

## Команды

```bash
gofmt -l .                                   # форматирование: пустой вывод = OK
go test ./...                                 # юнит-тесты
go test ./... -race -count=1                  # тесты с детектором гонок и без кэша
go vet ./...                                  # статический анализ
```

Основная проверка перед отправкой изменений — `go test ./... -race -count=1` и `go vet ./...`. Эти же шаги выполняет CI в `.github/workflows/test.yml` при push и pull request: `actions/checkout@v4`, `actions/setup-go@v5` с `go-version-file: go.mod`, затем `go vet ./...` и `go test ./... -race -count=1`.

## Тесты

Тесты живут рядом с кодом (`audit/audit_test.go`) и проверяют только публичный API. Соглашения:

- табличные тесты через `t.Run` с именем случая;
- хелперы вызывают `t.Helper()`;
- для подмены NATS-соединения используется маленькая fake-реализация интерфейса `Publisher`;
- для HTTP-контекста — `httptest.NewRequest`, для трассировки — `trace.NewSpanContext`.

Фактически тесты написаны на стандартном пакете `testing` без внешних библиотек assertion; новые тесты сохраняют этот стиль. Интеграционные тесты с реальным NATS при необходимости выделяются build-констрейнтом `//go:build integration`.

## Проверка документации (check:docs)

`scripts/docs-no-real-urls.sh` — простой grep по Markdown: ищет реальные IPv4 и домены из списка. Конкретные домены в скрипте не хардкодятся: список передаётся переменной окружения `DOCS_DENY_DOMAINS` (в CI — закрытая переменная). Из IPv4 разрешены только loopback и неспецифический адрес.

```bash
bash scripts/docs-no-real-urls.sh docs *.md
DOCS_DENY_DOMAINS="<denied-domain-1>,<denied-domain-2>" \
  bash scripts/docs-no-real-urls.sh docs *.md
```

Исключения документации модуля — импорт `github.com/lordtor/audit-sdk-go` и идентификатор `nats.DefaultURL` в примерах кода. Если в список запрещённых доменов попадает хост импорта, исключите строку импорта из проверки на стороне CI-конфигурации; в остальном реальные адреса, домены, IP, токены и Vault-пути в документы не добавляются.

## Выпуск тега

1. Убедиться, что `gofmt -l .`, `go vet ./...` и `go test ./... -race -count=1` проходят.
2. Добавить раздел в `CHANGELOG.md` с версией и списком изменений; обновить `INDEX.md` и `PROJECT_MAP.md`, если менялась структура.
3. Выбрать semver: patch — совместимое исправление, minor — новое необязательное поле/опция, major — ломающее изменение контракта или API.
4. Создать и отправить аннотированный тег (пример с гипотетической версией):

```bash
git tag -a v0.2.0 -m "audit-sdk-go v0.2.0"
git push origin v0.2.0
```

5. Потребители подключают версию так: `go get github.com/lordtor/audit-sdk-go@v0.2.0`.

Первый выпуск — `v0.1.0` (см. `CHANGELOG.md`).
