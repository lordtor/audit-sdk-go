# audit-sdk-go

Подключаемый Go-модуль с общим контрактом `platform.audit.v4`: структура события, валидация/redaction и NATS JetStream sink. Сервисы-продюсеры оставляют в себе только свою специфику (subject, metadata keys, способ сборки события).

```bash
go get github.com/lordtor/audit-sdk-go@v0.1.0
```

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

Разработка: `go test ./...`, `go vet ./...`.
