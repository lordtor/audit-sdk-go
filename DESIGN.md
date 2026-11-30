# DESIGN — дизайн-контракт audit-sdk-go

У библиотеки нет пользовательского интерфейса, экранов и дизайн-токенов: разделы `Colors`, `Typography`, `Layout` и `Elevation & Depth` применимы только к UI-репозиториям. Здесь «дизайн-контрактом» служит форма события `audit.Event` — единственная структура, которую видят все продюсеры (`audit/event.go`).

## Overview

`Event` — супермножество полей платформенных продюсеров: поля команд/инструментов и envelopes `event_id`/`occurred_at`/`service_id`. Неизвестные продюсеру поля остаются пустыми и опускаются в JSON благодаря `omitempty` (`docs/03-api.md`).

## Форма и ограничения

| Аспект | Значение по коду |
|---|---|
| Версии схемы | `platform.audit.v1` … `platform.audit.v4` |
| Subject по умолчанию | шаблон `wf.evt.audit.%s.write`, подстановка через `SubjectFor(service)` |
| Короткие поля | не более `MaxShortFieldLen = 256` символов |
| Длинные поля | не более `MaxLongFieldLen = 1024` символов |
| Идентификаторы | `^[A-Za-z0-9][A-Za-z0-9._:-]{0,255}$`; `event_id`/`parent_event_id` — UUID |
| Время | RFC3339 (`occurred_at`, `timestamp`) |
| Трассировка | `trace_id` — 32 hex-символа, `span_id` — 16 hex-символов |
| Перечисления | `decision`: allow/deny; `outcome`: intent/success/deny/failure |
| Маскирование | `[REDACTED_JWT]`, `[REDACTED_EMAIL]`, `[REDACTED_PII]`, `Bearer [REDACTED]`, `[REDACTED]` |

## Do's and Don'ts

- **Do:** добавлять новое поле в `Event` и описывать его wire-тег; передавать адреса и ключи опциями `NewNATSSink`.
- **Do:** обогащать событие через `Identity.Apply`, не перезаписывая значения продюсера.
- **Don't:** создавать вторую структуру события или хардкодить реальные адреса, домены, IP и секреты.
- **Don't:** маскировать верхнеуровневые поля через `RedactMap` — он key-name based и применим только к `metadata`.
