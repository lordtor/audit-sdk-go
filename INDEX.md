# INDEX — оглавление audit-sdk-go

## Корневые документы

| Файл | Что внутри |
|---|---|
| [README.md](README.md) | Короткое описание, быстрый старт, ссылки на документацию. |
| [AGENTS.md](AGENTS.md) | Канонический контракт для AI-агентов: стек, структура, правила, ловушки. |
| [CLAUDE.md](CLAUDE.md) | Одна строка `@AGENTS.md`. |
| [CHANGELOG.md](CHANGELOG.md) | История релизов по semver. |
| [INDEX.md](INDEX.md) | Этот файл: аннотированное оглавление. |
| [PROJECT_MAP.md](PROJECT_MAP.md) | Место в платформе, модули, точки входа, потоки данных. |
| [DESIGN.md](DESIGN.md) | Форма события как дизайн-контракт библиотеки без UI. |

## Документация

| Файл | Что внутри |
|---|---|
| [docs/01-project-overview.md](docs/01-project-overview.md) | Цель, границы, потребители, сценарии. |
| [docs/02-architecture.md](docs/02-architecture.md) | Контекст, компоненты, поток публикации и redaction. |
| [docs/03-api.md](docs/03-api.md) | Публичный API пакета `audit`, wire-типы и обязательные поля v4. |
| [docs/04-development.md](docs/04-development.md) | Команды, тесты, проверка документации, выпуск тега. |
| [docs/05-operations.md](docs/05-operations.md) | Подключение к сервису, версионирование, совместимость. |

## Исходный код и инструменты

| Путь | Что внутри |
|---|---|
| `audit/event.go` | `Event`, константы контракта, `SubjectFor`, `Sink`, `NoopSink`. |
| `audit/nats_sink.go` | `Publisher`, `NATSSink`, `NewNATSSink`, options, валидация. |
| `audit/redact.go` | Обнаружение PII и маскирование строк, карт, значений. |
| `audit/context.go` | `Identity`, `WithValues`, `FromContext`, `FromHTTP`, `Apply`. |
| `audit/audit_test.go` | Юнит-тесты публичного API. |
| `scripts/docs-no-real-urls.sh` | Проверка Markdown на реальные домены и IPv4. |
| `.github/workflows/test.yml` | CI: `go vet` и `go test -race` на push/PR. |
