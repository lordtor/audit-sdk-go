# 02 — Архитектура

## Контекст

Библиотека работает внутри процесса продюсера и общается с внешним миром только через интерфейс `Publisher`, который реализует NATS-соединение.

```mermaid
flowchart LR
    SVC["Сервис-продюсер"] -->|"Event"| SDK["audit-sdk-go"]
    SDK -->|"Publisher.Publish"| NATS["NATS JetStream"]
    NATS --> AS["audit-service: dual-read v1-v4, backfill"]
```

## Компоненты

| Файл | Компонент | Роль |
|---|---|---|
| `audit/event.go` | `Event`, константы, `Sink`, `NoopSink` | Единственный контракт события; шаблон subject `wf.evt.audit.%s.write`. |
| `audit/nats_sink.go` | `NATSSink`, `Publisher`, `Option`, `ValidateEvent` | Валидация, выбор subject, сериализация, публикация и проверка `PubAck`. |
| `audit/redact.go` | `ContainsPII*`, `Redact*` | Обнаружение и маскирование чувствительных данных. |
| `audit/context.go` | `Identity`, `WithValues`, `FromContext`, `FromHTTP` | Обогащение события из контекста и HTTP-запроса. |

## Поток публикации

`NATSSink.Write` выполняет шаги строго в этом порядке:

```mermaid
sequenceDiagram
    participant Prod as Продюсер
    participant Sink as NATSSink.Write
    participant Val as validateEvent
    participant NATS as Publisher
    Prod->>Sink: ctx + Event
    Sink->>Val: проверить и redact верхнеуровневые поля
    Val-->>Sink: Event или ошибка
    Sink->>Sink: subject из Event или sink, marshal, RedactMap(metadata)
    Sink->>NATS: Publish(subject, data, nats.Context(ctx))
    NATS-->>Sink: PubAck или ошибка
    Sink-->>Prod: nil или ошибка
```

1. `validateEvent(event, metadataKeys)` проверяет обязательные поля, перечисления, форматы, длины и PII; на выходе все строковые поля верхнего уровня проходят `RedactString`.
2. Если `event.Subject` непуст, он проверяется allowlist и переопределяет subject sink'а. По умолчанию принимается шаблон `wf.evt.audit.<service>.write`; `WithAllowedSubjects` задаёт точный набор.
3. Событие сериализуется в JSON; `RedactMap` применяется только к `metadata` (ключ `session_id` — корректное v4-поле верхнего уровня).
4. `Publish` вызывается с `nats.Context(ctx)`. Успех — только не-nil `*nats.PubAck`.

## Свойства

- **Никакого состояния:** sink хранит только publisher, subject и два набора ключей; нет очередей, кэша и горутин.
- **Отказ по валидации:** невалидное событие не попадает в `Publish`.
- **Отказ по подтверждению:** nil `PubAck` и ошибка `Publish` дают ошибку `Write` (`AGENTS.md`, правило 3).
- **Совместимость:** валидатор допускает v1–v4; обязательность `initiator_id`/`initiator_type` включена только для v3/v4, остальные версии читаются с выводом инициатора на стороне consume'ра.
