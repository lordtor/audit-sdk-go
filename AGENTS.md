# AGENTS.md — инструкции для AI-агентов (audit-sdk-go)

> Общие правила задают `docs/rules/` корня воркспейса; здесь — только специфика модуля.

## О модуле и месте в платформе

`audit-sdk-go` — импортируемая Go-библиотека (`github.com/lordtor/audit-sdk-go`), реализующая общий контракт `platform.audit.v4` для сервисов-продюсеров аудита. Модуль даёт:

- единую структуру события `audit.Event` и её wire-представление;
- валидацию и redaction до публикации;
- sink `audit.NATSSink`, публикующий в NATS JetStream;
- хелперы обогащения события из `context.Context` и HTTP-запроса.

Потребители — сервисы платформы, которые пишут аудит: продюсеры команд/инструментов и почтовый сервис. Это не сервис: у модуля нет рантайма, хранилища, HTTP-эндпоинтов и фоновых горутин.

Dual-read версий v1–v4 и backfill исторических событий выполняет **audit-service** на стороне consume'ра, не SDK. SDK не хранит и не ретраит события: `Write` возвращает ошибку продюсеру, решение о повторе остаётся за вызывающим сервисом.

## Стек и версии

Сверено с `go.mod`:

- **Go**: `1.26.0`
- **Зависимости**: `github.com/google/uuid` v1.6.0, `github.com/nats-io/nats.go` v1.56.0, `go.opentelemetry.io/otel/trace` v1.47.0
- **CI**: GitHub Actions — `actions/checkout@v4`, `actions/setup-go@v5`

## Структура каталогов

- `audit/event.go` — `Event` (единый контракт), константы схем/типов/перечислений, `DefaultSubject`, `SubjectFor`, `Sink`, `NoopSink`.
- `audit/nats_sink.go` — `Publisher`, `NATSSink`, `NewNATSSink`, `Option` (`WithAllowedSubjects`, `WithMetadataKeys`), `ValidateEvent`, `validateEvent`, `validateMetadata`, `DefaultMetadataKeys`.
- `audit/redact.go` — `ContainsPII`, `ContainsPIIValue`, `RedactString`, `RedactMap`, `RedactValue` (включая циклические структуры).
- `audit/context.go` — `ContextKey`, `WithValues`, `Identity`, `Identity.Apply`, `FromContext`, `FromHTTP`.
- `audit/audit_test.go` — юнит-тесты публичного API.
- `docs/` — обзор, архитектура, API, разработка, эксплуатация.
- `scripts/docs-no-real-urls.sh` — проверка документации на реальные домены и IP.
- `.github/workflows/test.yml` — `go vet` и тесты с `-race` на push/PR.

## Команды

```bash
gofmt -l .                                        # пустой вывод = всё отформатировано
go test ./...                                      # юнит-тесты
go test ./... -race -count=1                       # тесты с детектором гонок, без кэша
go vet ./...                                       # статический анализ
bash scripts/docs-no-real-urls.sh docs *.md        # проверка документации
```

## Правила проекта

1. **`Event` — единственный контракт.** Любое аудируемое событие описывается `audit.Event`. Запрещено создавать параллельные структуры и дублировать wire-поля в продюсерах. Новое поле сначала добавляется в `Event` и фиксируется в `docs/03-api.md`.
2. **Валидация до публикации.** Каждое событие проходит валидацию в `NATSSink.Write` до вызова `Publish`; `ValidateEvent` доступен продюсерам для проверки без отправки. Публиковать событие, минуя валидацию, запрещено.
3. **PubAck обязателен.** Успех публикации — только не-nil `*nats.PubAck`. nil PubAck и ошибка `Publish` превращаются в ошибку `Write`. SDK не ретраит и не сохраняет события.
4. **Никаких секретов и URL в коде.** Не хардкодь реальные адреса, домены, IP, токены и Vault-пути ни в коде, ни в доках: адреса приходят конфигурацией. В документации допустимы только import path `github.com/lordtor/audit-sdk-go` и `nats.DefaultURL` в примерах кода.
5. **Dual-read и backfill — на стороне audit-service.** SDK испускает контракт v4 (легаси-продюсеры могут слать v1–v3). Чтение всех версий и восстановление истории не переносятся в SDK.
6. **Тесты через публичный API.** Тесты табличные, с `t.Run`, лежат рядом с исходниками (`audit/audit_test.go`); хелперы вызывают `t.Helper()`. Приватные методы тестируются через публичный API.
7. **Документация синхронна коду.** Изменение контракта или публичного API обновляет `docs/`, `CHANGELOG.md`, `INDEX.md`, `PROJECT_MAP.md` в той же правке.

## Известные ловушки и частые ошибки

- **Пустой PubAck:** `fakePublisher` без `ack` даёт ошибку `publish audit event: nil PubAck` — это нормальная защита от потери события (`audit/nats_sink.go`).
- **`correlation_id` обязателен:** тег `json:"correlation_id"` без `omitempty`, но пустое/невалидное значение отклоняется валидацией с `invalid audit correlation_id` (`audit/nats_sink.go`).
- **v3/v4 требуют инициатора:** без `initiator_id` и `initiator_type` валидация падает; для v1/v2 они опциональны, потому что consume'р выводит их из легаси-полей (`audit/nats_sink.go`).
- **`decision` обязателен:** допустимы только `allow` и `deny`; пустое значение не проходит (`audit/nats_sink.go`).
- **`RedactMap` применяется только к `metadata`:** ключ `session_id` — корректное v4-поле верхнего уровня и был бы потерян при маскировке по имени ключа (`audit/nats_sink.go`).
- **Subject из события переопределяет subject sink'а:** он проверяется allowlist; по умолчанию шаблон `wf.evt.audit.<service>.write` (`audit/event.go`, `audit/nats_sink.go`).
- **`WithMetadataKeys` заменяет, а не дополняет** `DefaultMetadataKeys`; не забудь перенести нужные ключи (`audit/nats_sink.go`).
- **PII в `actor_user_agent`, `http_route`, `change_summary` — ошибка валидации**, а не автоматическая маскировка; маскируются только строковые поля через `RedactString` (`audit/nats_sink.go`).

## Где что читать

- [INDEX.md](INDEX.md) — аннотированное оглавление.
- [PROJECT_MAP.md](PROJECT_MAP.md) — место в платформе, модули и потоки данных.
- [DESIGN.md](DESIGN.md) — форма события как «дизайн-контракт» библиотеки без UI.
- [docs/01-project-overview.md](docs/01-project-overview.md) — цель, границы, потребители.
- [docs/02-architecture.md](docs/02-architecture.md) — компоненты и поток публикации.
- [docs/03-api.md](docs/03-api.md) — публичный API и wire-контракт v4.
- [docs/04-development.md](docs/04-development.md) — команды, тесты, выпуск тега.
- [docs/05-operations.md](docs/05-operations.md) — подключение, версионирование, совместимость.
