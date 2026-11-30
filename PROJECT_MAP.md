# PROJECT_MAP — audit-sdk-go

## Место в платформе

Библиотека поставляет продюсерам общий контракт аудита и не является отдельным сервисом.Consumer и владелец истории — audit-service: он читает v1–v4 и делает backfill.

```mermaid
flowchart LR
    P1["Продюсер команд"] --> SDK["audit-sdk-go"]
    P2["Почтовый сервис"] --> SDK
    SDK -->|"Publish: wf.evt.audit.service.write"| JS["NATS JetStream"]
    JS --> AS["audit-service: dual-read v1-v4, backfill"]
    AS --> ST["Хранилище аудита"]
```

## Модули и ответственность

| Модуль | Ответственность | Ключевые файлы |
|---|---|---|
| Контракт | Единственная структура события, константы, subject, интерфейс sink | `audit/event.go` |
| Публикация | Валидация, выбор subject, JSON, PubAck, options | `audit/nats_sink.go` |
| Безопасность | Обнаружение PII и маскирование | `audit/redact.go` |
| Контекст | Извлечение идентичности из context/HTTP и OTel | `audit/context.go` |
| Тесты | Покрытие публичного API | `audit/audit_test.go` |

## Точки входа

- Импорт: `github.com/lordtor/audit-sdk-go/audit`.
- Создание sink'а: `audit.NewNATSSink(publisher, subject, opts...)`.
- Отправка: `sink.Write(ctx, event)`.
- Проверка без отправки: `audit.ValidateEvent(event)`.

## Поток данных

```mermaid
sequenceDiagram
    participant Prod as Продюсер
    participant SDK as NATSSink.Write
    participant Val as validateEvent
    participant NATS as Publisher
    Prod->>SDK: Event + context
    SDK->>Val: validate + redact
    Val-->>SDK: Event или ошибка
    SDK->>SDK: выбрать subject, marshal, redact metadata
    SDK->>NATS: Publish(subject, data, nats.Context(ctx))
    NATS-->>SDK: PubAck или ошибка
    SDK-->>Prod: nil или ошибка
```

SDK не хранит события и не выполняет повторы: при ошибке `Write` продюсер сам решает, что делать.
