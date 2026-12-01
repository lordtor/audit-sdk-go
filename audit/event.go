// Package audit implements the shared platform.audit.v4 producer contract:
// event shape, validation/redaction and a NATS JetStream sink.
//
// The Event type is a superset of the fields emitted by the platform audit
// producers: the command/tool fields used by agent-task-service plus the
// event_id/occurred_at/service_id envelope used by mail-service. Unknown to a
// producer fields stay empty and are omitted from the JSON payload.
package audit

import (
	"context"
	"fmt"
)

const (
	SchemaVersionV1 = "platform.audit.v1"
	SchemaVersionV2 = "platform.audit.v2"
	SchemaVersionV3 = "platform.audit.v3"
	SchemaVersionV4 = "platform.audit.v4"

	ActorTypeUser    = "user"
	ActorTypeAgent   = "agent"
	ActorTypeService = "service"

	InitiatorUser    = "user"
	InitiatorService = "service"
	InitiatorAgent   = "agent"
	InitiatorSystem  = "system"

	// InitiatorType* aliases keep producer naming differences local to the SDK.
	InitiatorTypeUser    = InitiatorUser
	InitiatorTypeService = InitiatorService
	InitiatorTypeAgent   = InitiatorAgent
	InitiatorTypeSystem  = InitiatorSystem

	AuthMethodPassword       = "password"
	AuthMethodOIDC           = "oidc"
	AuthMethodServiceAccount = "service-account"
	AuthMethodSession        = "session"
	AuthMethodAPIKey         = "api-key"
	AuthMethodUnknown        = "unknown"

	// DefaultSubject is a format template: fmt.Sprintf(DefaultSubject, service).
	DefaultSubject = "wf.evt.audit.%s.write"

	MaxShortFieldLen = 256
	MaxLongFieldLen  = 1024
)

func SubjectFor(service string) string {
	return fmt.Sprintf(DefaultSubject, service)
}

// Event is the platform.audit.v4 audit record.
type Event struct {
	// Envelope fields used by service producers.
	SchemaVersion string `json:"schema_version,omitempty"`
	EventID       string `json:"event_id,omitempty"`
	OccurredAt    string `json:"occurred_at,omitempty"`
	ServiceID     string `json:"service_id,omitempty"`

	Timestamp     string `json:"timestamp,omitempty"`
	CorrelationID string `json:"correlation_id"`
	TenantID      string `json:"tenant_id,omitempty"`
	Subject       string `json:"subject,omitempty"`

	Actor         string `json:"actor,omitempty"`
	ActorType     string `json:"actor_type,omitempty"`
	InitiatorID   string `json:"initiator_id,omitempty"`
	InitiatorType string `json:"initiator_type,omitempty"`
	OnBehalfOf    string `json:"on_behalf_of,omitempty"`
	AgentID       string `json:"agent_id,omitempty"`
	AgentVersion  string `json:"agent_version,omitempty"`

	Action      string   `json:"action,omitempty"`
	Target      string   `json:"target,omitempty"`
	ToolID      string   `json:"tool_id,omitempty"`
	ToolVersion string   `json:"version,omitempty"`
	Audience    string   `json:"audience,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`

	Decision  string `json:"decision,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`

	TraceID string `json:"trace_id,omitempty"`
	SpanID  string `json:"span_id,omitempty"`

	// platform.audit.v4 identity fields.
	ActorLogin     string `json:"actor_login,omitempty"`
	ActorIP        string `json:"actor_ip,omitempty"`
	ActorUserAgent string `json:"actor_user_agent,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	OperationID    string `json:"operation_id,omitempty"`
	AuthMethod     string `json:"auth_method,omitempty"`
	InitiatorLogin string `json:"initiator_login,omitempty"`
	InitiatorIP    string `json:"initiator_ip,omitempty"`

	// platform.audit.v4 telemetry fields.
	ServiceVersion        string `json:"service_version,omitempty"`
	DeploymentEnvironment string `json:"deployment_environment,omitempty"`
	K8sPod                string `json:"k8s_pod,omitempty"`
	HTTPMethod            string `json:"http_method,omitempty"`
	HTTPRoute             string `json:"http_route,omitempty"`
	RequestID             string `json:"request_id,omitempty"`

	// platform.audit.v4 effect and chain fields.
	Resource      string         `json:"resource,omitempty"`
	ResourceID    string         `json:"resource_id,omitempty"`
	ChangeSummary string         `json:"change_summary,omitempty"`
	ParentEventID string         `json:"parent_event_id,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

// Sink writes a validated audit event.
type Sink interface {
	Write(ctx context.Context, event Event) error
}

// NoopSink discards all events.
type NoopSink struct{}

func (NoopSink) Write(context.Context, Event) error { return nil }
