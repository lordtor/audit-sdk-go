# audit-sdk-go

Подключаемый Go-модуль с общим контрактом `platform.audit.v4`: структура события, валидация/redaction и NATS JetStream sink. Сервисы-продюсеры оставляют в себе только свою специфику (subject, metadata keys, способ сборки события).

```bash
go get github.com/lordtor/audit-sdk-go@v0.1.0
```

## Границы ответственности

- SDK — **контракт для продюсеров**: событие, валидация до публикации, маскирование и публикация с обязательным `PubAck`.
- Dual-read версий v1–v4 и backfill исторических событий делает **audit-service** на стороне consume'ра.
- SDK **не хранит и не ретраит** события: при ошибке продюсер получает её из `Write` и сам выбирает политику повтора.

## Быстрый старт

```go
package main

import (
    "context"
    "log"

    auditsdk "github.com/lordtor/audit-sdk-go/audit"
    "github.com/nats-io/nats.go"
)

func main() {
    nc, err := nats.Connect(nats.DefaultURL)
    if err != nil {
        log.Fatal(err)
    }
    sink, err := auditsdk.NewNATSSink(nc, auditsdk.SubjectFor("my-service"))
    if err != nil {
        log.Fatal(err)
    }

    event := auditsdk.Event{
        SchemaVersion: auditsdk.SchemaVersionV4,
        CorrelationID: "cmd-1",
        Actor:         "service-account-my-service",
        ActorType:     auditsdk.ActorTypeService,
        InitiatorID:   "user-1",
        InitiatorType: auditsdk.InitiatorUser,
        Action:        "task.run",
        Decision:      "allow",
        Outcome:       "intent",
    }
    // Значения из контекста/HTTP-запроса можно добавить через хелперы:
    // auditsdk.FromContext(ctx).Apply(&event)
    // auditsdk.FromHTTP(r).Apply(&event)

    if err := sink.Write(context.Background(), event); err != nil {
        log.Printf("audit publish failed: %v", err)
    }
}
```

`Write` валидирует и redact-ит событие до публикации. Публикация считается успешной только при не-nil `PubAck`.

## Настройка

- `NewNATSSink(publisher, subject, opts...)` — `publisher` реализует экспортируемый интерфейс `auditsdk.Publisher`.
- `WithAllowedSubjects(map[string]struct{})` — точный список допустимых `event.Subject`. По умолчанию принимаются платформенные subject'ы вида `wf.evt.audit.<service>.write` (`DefaultSubject` — шаблон, `SubjectFor(service)` подставляет имя).
- `WithMetadataKeys(map[string]struct{})` — список допустимых ключей `event.Metadata`. По умолчанию — `DefaultMetadataKeys`.
- `ValidateEvent(event)` — валидация со стандартными ключами metadata; `RedactString`, `RedactMap`, `RedactValue`, `ContainsPII`, `ContainsPIIValue` доступны напрямую.
- `FromContext(ctx)` / `FromHTTP(r)` возвращают `Identity` с полями `Apply(*Event)`. Источники: `WithValues`, `ContextKey`, строковые context values и OTel `SpanFromContext`; для HTTP — `X-Forwarded-For`, `User-Agent`, `X-Request-Id`. Домены и имена сервисов в SDK не хардкодятся.

## Документация

- [AGENTS.md](AGENTS.md) — правила для агентов, стек и структура модуля.
- [INDEX.md](INDEX.md) — аннотированное оглавление.
- [PROJECT_MAP.md](PROJECT_MAP.md) — место в платформе, модули и потоки данных.
- [DESIGN.md](DESIGN.md) — форма события как дизайн-контракт.
- [docs/01-project-overview.md](docs/01-project-overview.md) — цель, границы и потребители.
- [docs/02-architecture.md](docs/02-architecture.md) — компоненты и поток публикации.
- [docs/03-api.md](docs/03-api.md) — публичный API, wire-типы и обязательные поля v4.
- [docs/04-development.md](docs/04-development.md) — команды, тесты, проверка документации и выпуск тега.
- [docs/05-operations.md](docs/05-operations.md) — подключение, версионирование, совместимость.
- [CHANGELOG.md](CHANGELOG.md) — история релизов.

Разработка: `go test ./...`, `go vet ./...`, `bash scripts/docs-no-real-urls.sh docs *.md`.
