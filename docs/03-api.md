# 03 — Публичный API и контракт

Публичный API — только пакет `github.com/lordtor/audit-sdk-go/audit`. Внутренние функции `validateEvent`, `validateMetadata`, `subjectAllowed`, `validAuditID` не являются контрактом.

## Типы

| Тип | Назначение |
|---|---|
| `Event` | Единственная структура аудируемого события; супермножество полей продюсеров v1–v4. |
| `Sink` | Интерфейс `Write(ctx context.Context, event Event) error`. |
| `NoopSink` | Реализация `Sink`, отбрасывающая события. |
| `Publisher` | Интерфейс `Publish(subject string, data []byte, opts ...nats.PubOpt) (*nats.PubAck, error)`. |
| `NATSSink` | Реализация `Sink`, публикующая в NATS JetStream. |
| `Option` | `func(*NATSSink)` — опция конструктора. |
| `ContextKey` | Типизированный ключ для `context.WithValue`, например `audit.ContextKey("actor_sub")`. |
| `Identity` | Идентичность из контекста/запроса; метод `Apply(*Event)` заполняет только пустые поля. |

## Функции и методы

| Сигнатура | Что делает |
|---|---|
| `SubjectFor(service string) string` | Подставляет имя в шаблон `DefaultSubject`. |
| `ValidateEvent(event Event) (Event, error)` | Валидирует и маскирует событие с `DefaultMetadataKeys`; без проверки subject-allowlist. |
| `NewNATSSink(publisher Publisher, subject string, opts ...Option) (*NATSSink, error)` | Создаёт sink; `nil publisher` — ошибка, пустой subject → `SubjectFor("default")`. |
| `(*NATSSink).Subject() string` | Возвращает subject sink'а (для nil — пустую строку). |
| `(*NATSSink).Write(ctx context.Context, event Event) error` | Валидирует, выбирает subject, публикует и проверяет `PubAck`. |
| `WithAllowedSubjects(subjects map[string]struct{}) Option` | Точный список допустимых `event.Subject`; карта копируется. |
| `WithMetadataKeys(keys map[string]struct{}) Option` | Полная замена `DefaultMetadataKeys`; карта копируется. |
| `ContainsPII(s string) bool` | Ищет JWT-, e-mail-, телефонные, SSN-, адресные, bearer- и credential-подобные фрагменты. |
| `ContainsPIIValue(value any) bool` | То же для значения любой формы, включая вложенные и циклические структуры. |
| `RedactString(s string) string` | Маскирует чувствительные фрагменты в строке. |
| `RedactMap(in map[string]any) map[string]any` | Маскирует чувствительные имена ключей и значения карты. |
| `RedactValue(v any) any` | Маскирует значение любой формы, включая типизированные коллекции и циклы. |
| `WithValues(ctx context.Context, values map[string]any) context.Context` | Кладёт карту идентичности в контекст. |
| `FromContext(ctx context.Context) Identity` | Извлекает идентичность из `WithValues`, `ContextKey`/строковых значений и текущего OTel-спана. |
| `FromHTTP(r *http.Request) Identity` | Дополняет `FromContext` заголовками `X-Forwarded-For`, `User-Agent`, `X-Request-Id`. |
| `(Identity).Apply(event *Event)` | Заполняет пустые поля события; значения продюсера не перезаписываются. |

## Константы

| Группа | Значения |
|---|---|
| Схемы | `SchemaVersionV1` … `SchemaVersionV4` (`platform.audit.v1` … `platform.audit.v4`) |
| Тип актора | `ActorTypeUser`, `ActorTypeAgent`, `ActorTypeService` |
| Инициатор | `InitiatorUser`, `InitiatorService`, `InitiatorAgent`, `InitiatorSystem`; алиасы `InitiatorTypeUser` … `InitiatorTypeSystem` |
| Метод аутентификации | `AuthMethodPassword`, `AuthMethodOIDC`, `AuthMethodServiceAccount`, `AuthMethodSession`, `AuthMethodAPIKey`, `AuthMethodUnknown` |
| Subject | `DefaultSubject = "wf.evt.audit.%s.write"` (шаблон для `fmt.Sprintf`) |
| Длины | `MaxShortFieldLen = 256`, `MaxLongFieldLen = 1024` |

Переменная `DefaultMetadataKeys` задаёт разрешённые ключи `metadata`: `retryable`, `tokens_used`, `tool_calls`, `idempotency_key_hash`, `dedup`, `status`, `command_id`.

## Wire-типы `Event`

Все поля, кроме `correlation_id`, имеют `omitempty` и опускаются в JSON, если пусты.

| Группа | Поля и wire-имена |
|---|---|
| Envelope | `schema_version`, `event_id`, `occurred_at`, `service_id` |
| Событие | `timestamp`, `correlation_id` (без `omitempty`), `tenant_id`, `subject` |
| Актор и инициатор | `actor`, `actor_type`, `initiator_id`, `initiator_type`, `on_behalf_of`, `agent_id`, `agent_version` |
| Действие | `action`, `target`, `tool_id`, `version` (поле `ToolVersion`), `audience`, `scopes` (`[]string`) |
| Решение | `decision`, `outcome`, `error_code` |
| Трассировка | `trace_id`, `span_id` |
| v4-идентичность | `actor_login`, `actor_ip`, `actor_user_agent`, `session_id`, `auth_method`, `initiator_login`, `initiator_ip` |
| v4-телеметрия | `service_version`, `deployment_environment`, `k8s_pod`, `http_method`, `http_route`, `request_id` |
| Эффект и цепочка | `resource`, `resource_id`, `change_summary`, `parent_event_id`, `metadata` (`map[string]any`) |

`metadata` сериализуется в JSON как объект; `scopes` — как массив строк. Subject публикации берётся из `event.Subject`, если он задан и проходит allowlist, иначе из аргумента `NewNATSSink`.

## Обязательные поля и ограничения conformance v4

Правила ниже применяются `validateEvent` (`audit/nats_sink.go`) до публикации.

| Правило | Требование |
|---|---|
| `correlation_id` | Обязателен всегда; шаблон `^[A-Za-z0-9][A-Za-z0-9._:-]{0,255}$`. |
| `schema_version` | Пустое значение допустимо; иначе только v1, v2, v3 или v4. |
| `initiator_id`, `initiator_type` | Обязательны для v3 и v4; для v1/v2 опциональны. |
| `initiator_type` | Одно из `user`, `service`, `agent`, `system`. |
| `actor_type` | Одно из `user`, `agent`, `service`. |
| `decision` | Обязателен: `allow` или `deny`. |
| `outcome` | Пустое значение или `intent`, `success`, `deny`, `failure`. |
| `auth_method` | Одно из `password`, `oidc`, `service-account`, `session`, `api-key`, `unknown`. |
| `event_id`, `parent_event_id` | Если заданы — корректный UUID. |
| `occurred_at`, `timestamp` | Если заданы — RFC3339. |
| `trace_id`, `span_id` | Если заданы — 32 и 16 hex-символов в нижнем регистре соответственно. |
| `actor_ip`, `initiator_ip` | Если заданы — корректный IP-адрес. |
| `scopes` | Каждый элемент соответствует шаблону идентификатора. |
| `error_code` | Если задан — шаблон идентификатора. |
| Длинные поля | `actor_user_agent`, `http_route`, `change_summary` — не более `MaxLongFieldLen`; PII в них запрещена. |
| Короткие поля | `actor_login`, `auth_method`, `initiator_login`, `resource`, `resource_id`, `service_version`, `deployment_environment`, `k8s_pod`, `http_method`, `request_id` — не более `MaxShortFieldLen`. |
| Прочие ID-поля | `service_id`, `tenant_id`, `actor`, `agent_id`, `agent_version`, `action`, `target`, `tool_id`, `version`, `audience`, `subject`, `on_behalf_of`, `session_id` и др. при непустом значении — шаблон идентификатора. |
| `metadata` | Только ключи из allowlist; `retryable`/`dedup` — bool, `tokens_used`/`tool_calls` — неотрицательное int, `idempotency_key_hash` — 16 hex-символов, `status`/`command_id` — идентификатор; PII в значениях запрещена. |

После валидации все строковые поля верхнего уровня маскируются через `RedactString`. В `NATSSink.Write` дополнительно к `metadata` применяется `RedactMap`.

## Минимальное событие v4

```go
event := audit.Event{
    SchemaVersion: audit.SchemaVersionV4,
    CorrelationID: "cmd-42",
    Actor:         "service-account-notify",
    ActorType:     audit.ActorTypeService,
    InitiatorID:   "user-1",
    InitiatorType: audit.InitiatorUser,
    Action:        "notification.send",
    Decision:      "allow",
}
if err := sink.Write(ctx, event); err != nil {
    // обработка ошибки остаётся за сервисом
}
```
