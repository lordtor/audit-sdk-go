# 05 — Эксплуатация

## Подключение к сервису

1. Добавить зависимость: `go get github.com/lordtor/audit-sdk-go@v0.1.0`.
2. Импортировать пакет `github.com/lordtor/audit-sdk-go/audit`.
3. Создать sink, передав объект с методом `Publish` (например, NATS-соединение) и subject сервиса. Адрес подключения берётся из конфигурации сервиса; в примерах допустим `nats.DefaultURL`.
4. Построить `Event`, при необходимости обогатить его через `FromContext(ctx).Apply(&event)` или `FromHTTP(r).Apply(&event)`.
5. Вызвать `sink.Write(ctx, event)` и обработать ошибку по политике сервиса.

```go
nc, err := nats.Connect(nats.DefaultURL)
if err != nil {
    return err
}
sink, err := audit.NewNATSSink(nc, audit.SubjectFor("my-service"))
if err != nil {
    return err
}
if err := sink.Write(ctx, event); err != nil {
    // сервис сам решает: залогировать, вернуть ошибку или повторить
}
```

Валидация происходит внутри `Write` до публикации. SDK не хранит и не ретраит события: при ошибке `Publish` или nil `PubAck` сервис получает ошибку и самостоятельно выбирает политику повтора.

## Конфигурация на стороне сервиса

| Параметр | Где задаётся | Назначение |
|---|---|---|
| Subject | аргумент `NewNATSSink` или `event.Subject` | По умолчанию `SubjectFor(service)`; значение из события проходит allowlist. |
| Разрешённые subject'ы | `WithAllowedSubjects` | Точный набор; по умолчанию шаблон `wf.evt.audit.<service>.write`. |
| Ключи metadata | `WithMetadataKeys` | По умолчанию `DefaultMetadataKeys`. |
| Соединение NATS | объект `Publisher` | Создаётся и закрывается сервисом, не SDK. |

Секреты, токены и адреса в SDK и его документации не хранятся; они приходят из конфигурации сервиса.

## Версионирование и совместимость

- Версии модуля — semver-теги (`v0.1.0` и далее); политика выпуска описана в `docs/04-development.md`.
- Контракт события — `platform.audit.v4`. Валидатор допускает также v1–v3, чтобы легаси-продюсеры могли перейти без остановки потока.
- Для v3/v4 обязательны `initiator_id` и `initiator_type`; для v1/v2 инициатор выводится consume'ром из легаси-полей.
- Новые поля добавляются как необязательные и не требуют major-версии; изменение обязательных полей, wire-имён или перечислений — major.
- **Dual-read версий v1–v4 и backfill исторических событий выполняет audit-service.** SDK отвечает только за корректную публикацию одного события.

## Наблюдаемость

`FromContext` берёт `trace_id` и `span_id` из текущего OTel-спана, если они не заданы в контексте явно. `Identity.Apply` переносит их в событие, не перезаписывая значения продюсера. Благодаря `RedactString`/`RedactMap` чувствительные данные не попадают в событие.

## Диагностика по симптомам

| Симптом | Причина | Что делать |
|---|---|---|
| `invalid audit correlation_id` | Пустой или невалидный `correlation_id` | Задать идентификатор по шаблону из `docs/03-api.md`. |
| `invalid audit initiator_id` / `invalid audit initiator_type` | Не заполнены обязательные поля v3/v4 | Заполнить оба поля или обогатить событие через `Identity.Apply`. |
| `invalid audit decision` | Пустое значение или не `allow`/`deny` | Указать одно из допустимых значений. |
| `audit <field> contains PII` | В поле найдены персональные данные | Убрать PII; маскирование вручную не заменяет валидацию. |
| `invalid audit subject` | `event.Subject` вне allowlist | Исправить subject или задать `WithAllowedSubjects`. |
| `publish audit event: nil PubAck` | Publisher вернул nil подтверждение | Проверить соединение и конфигурацию NATS; повторить на стороне сервиса. |
| `audit metadata key ... is not allowlisted` | Ключ отсутствует в `DefaultMetadataKeys` | Добавить ключ через `WithMetadataKeys`. |
