package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
)

// Publisher is the subset of a NATS connection the sink needs. Keeping it
// exported lets producers test sinks with a lightweight fake.
type Publisher interface {
	Publish(subject string, data []byte, opts ...nats.PubOpt) (*nats.PubAck, error)
}

// DefaultMetadataKeys are the platform metadata keys accepted by validation.
// A producer can replace this set with WithMetadataKeys.
var DefaultMetadataKeys = map[string]struct{}{
	"retryable": {}, "tokens_used": {}, "tool_calls": {}, "idempotency_key_hash": {},
	"dedup": {}, "status": {}, "command_id": {},
}

var (
	auditIDPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,255}$`)
	platformSubject     = regexp.MustCompile(`^wf\.evt\.audit\.[A-Za-z0-9][A-Za-z0-9._:-]{0,255}\.write$`)
	keyHashPattern      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	traceIDPattern      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	spanIDPattern       = regexp.MustCompile(`^[0-9a-f]{16}$`)
	auditDecisions      = map[string]struct{}{"allow": {}, "deny": {}}
	auditOutcomes       = map[string]struct{}{"intent": {}, "success": {}, "deny": {}, "failure": {}}
	auditSchemaVersions = map[string]struct{}{SchemaVersionV1: {}, SchemaVersionV2: {}, SchemaVersionV3: {}, SchemaVersionV4: {}}
	auditActorTypes     = map[string]struct{}{ActorTypeUser: {}, ActorTypeAgent: {}, ActorTypeService: {}}
	auditInitiatorTypes = map[string]struct{}{InitiatorUser: {}, InitiatorService: {}, InitiatorAgent: {}, InitiatorSystem: {}}
	auditAuthMethods    = map[string]struct{}{
		AuthMethodPassword: {}, AuthMethodOIDC: {}, AuthMethodServiceAccount: {},
		AuthMethodSession: {}, AuthMethodAPIKey: {}, AuthMethodUnknown: {},
	}
)

// Option customises a NATSSink.
type Option func(*NATSSink)

// WithAllowedSubjects restricts event.Subject to exactly the given subjects.
// Without it, platform subjects matching wf.evt.audit.<service>.write are
// accepted.
func WithAllowedSubjects(subjects map[string]struct{}) Option {
	return func(s *NATSSink) {
		s.allowedSubjects = cloneKeys(subjects)
		s.useDefaultSubjects = false
	}
}

// WithMetadataKeys restricts event.Metadata to the given keys. Without it,
// DefaultMetadataKeys is used.
func WithMetadataKeys(keys map[string]struct{}) Option {
	return func(s *NATSSink) { s.metadataKeys = cloneKeys(keys) }
}

func cloneKeys(in map[string]struct{}) map[string]struct{} {
	out := make(map[string]struct{}, len(in))
	for k := range in {
		out[k] = struct{}{}
	}
	return out
}

// NATSSink writes validated audit events to NATS JetStream. A nil PubAck is
// treated as a publish failure because the event may otherwise be lost.
type NATSSink struct {
	publisher          Publisher
	subject            string
	allowedSubjects    map[string]struct{}
	useDefaultSubjects bool
	metadataKeys       map[string]struct{}
}

// NewNATSSink creates a sink publishing to subject. An empty subject falls
// back to SubjectFor("default").
func NewNATSSink(publisher Publisher, subject string, opts ...Option) (*NATSSink, error) {
	if publisher == nil {
		return nil, fmt.Errorf("nats publisher is required")
	}
	if strings.TrimSpace(subject) == "" {
		subject = SubjectFor("default")
	}
	s := &NATSSink{
		publisher:          publisher,
		subject:            subject,
		allowedSubjects:    map[string]struct{}{},
		useDefaultSubjects: true,
		metadataKeys:       cloneKeys(DefaultMetadataKeys),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// Subject returns the sink's default subject.
func (s *NATSSink) Subject() string {
	if s == nil {
		return ""
	}
	return s.subject
}

func (s *NATSSink) Write(ctx context.Context, event Event) error {
	if s == nil || s.publisher == nil {
		return fmt.Errorf("nats sink is not configured")
	}
	event, err := validateEvent(event, s.metadataKeys)
	if err != nil {
		return err
	}
	subject := s.subject
	if event.Subject != "" {
		if !s.subjectAllowed(event.Subject) {
			return fmt.Errorf("invalid audit subject %q", event.Subject)
		}
		subject = event.Subject
	}
	b, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("decode audit event: %w", err)
	}
	// Every top-level string was redacted by validateEvent. RedactMap is
	// key-name based and would drop v4 session_id, so apply it to metadata only.
	if md, ok := m["metadata"].(map[string]any); ok {
		m["metadata"] = RedactMap(md)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	ack, err := s.publisher.Publish(subject, data, nats.Context(ctx))
	if err != nil {
		return fmt.Errorf("publish audit event: %w", err)
	}
	if ack == nil {
		return fmt.Errorf("publish audit event: nil PubAck")
	}
	return nil
}

func (s *NATSSink) subjectAllowed(subject string) bool {
	if s.useDefaultSubjects {
		return platformSubject.MatchString(subject)
	}
	_, ok := s.allowedSubjects[subject]
	return ok
}

// ValidateEvent validates and redacts an event using DefaultMetadataKeys.
// Subject allowlists are enforced by NATSSink, which knows the configured
// subjects of the producer.
func ValidateEvent(event Event) (Event, error) {
	return validateEvent(event, DefaultMetadataKeys)
}

func validateEvent(event Event, metadataKeys map[string]struct{}) (Event, error) {
	if !validAuditID(event.CorrelationID) {
		return Event{}, fmt.Errorf("invalid audit correlation_id")
	}
	if event.SchemaVersion != "" {
		if _, ok := auditSchemaVersions[event.SchemaVersion]; !ok {
			return Event{}, fmt.Errorf("invalid audit schema_version")
		}
	}
	if event.ActorType != "" {
		if _, ok := auditActorTypes[event.ActorType]; !ok {
			return Event{}, fmt.Errorf("invalid audit actor_type")
		}
	}
	// v3/v4 make the initiator first-class and mandatory; v1/v2 events may
	// omit it because ingestion derives it from legacy fields.
	if event.SchemaVersion == SchemaVersionV3 || event.SchemaVersion == SchemaVersionV4 {
		if event.InitiatorID == "" {
			return Event{}, fmt.Errorf("invalid audit initiator_id")
		}
		if event.InitiatorType == "" {
			return Event{}, fmt.Errorf("invalid audit initiator_type")
		}
	}
	if event.InitiatorType != "" {
		if _, ok := auditInitiatorTypes[event.InitiatorType]; !ok {
			return Event{}, fmt.Errorf("invalid audit initiator_type")
		}
	}
	for name, value := range map[string]string{
		"event_id": event.EventID, "service_id": event.ServiceID,
		"tenant_id": event.TenantID, "actor": event.Actor, "agent_id": event.AgentID,
		"agent_version": event.AgentVersion, "action": event.Action, "target": event.Target,
		"tool_id": event.ToolID, "version": event.ToolVersion,
		"audience": event.Audience, "subject": event.Subject, "on_behalf_of": event.OnBehalfOf,
		"initiator_id": event.InitiatorID, "initiator_type": event.InitiatorType,
		"actor_login": event.ActorLogin, "session_id": event.SessionID, "operation_id": event.OperationID, "auth_method": event.AuthMethod,
		"initiator_login": event.InitiatorLogin, "service_version": event.ServiceVersion,
		"deployment_environment": event.DeploymentEnvironment, "k8s_pod": event.K8sPod,
		"http_method": event.HTTPMethod, "request_id": event.RequestID,
		"resource": event.Resource, "resource_id": event.ResourceID, "parent_event_id": event.ParentEventID,
	} {
		if value != "" && !validAuditID(value) {
			return Event{}, fmt.Errorf("invalid audit %s", name)
		}
	}
	if event.EventID != "" {
		if _, err := uuid.Parse(event.EventID); err != nil {
			return Event{}, fmt.Errorf("invalid audit event_id")
		}
	}
	if event.OccurredAt != "" {
		if _, err := time.Parse(time.RFC3339, event.OccurredAt); err != nil {
			return Event{}, fmt.Errorf("invalid audit occurred_at")
		}
	}
	if event.Timestamp != "" {
		if _, err := time.Parse(time.RFC3339, event.Timestamp); err != nil {
			return Event{}, fmt.Errorf("invalid audit timestamp")
		}
	}
	if event.TraceID != "" && !traceIDPattern.MatchString(event.TraceID) {
		return Event{}, fmt.Errorf("invalid audit trace_id")
	}
	if event.SpanID != "" && !spanIDPattern.MatchString(event.SpanID) {
		return Event{}, fmt.Errorf("invalid audit span_id")
	}
	if event.AuthMethod != "" {
		if _, ok := auditAuthMethods[event.AuthMethod]; !ok {
			return Event{}, fmt.Errorf("invalid audit auth_method")
		}
	}
	if event.ActorIP != "" && net.ParseIP(event.ActorIP) == nil {
		return Event{}, fmt.Errorf("invalid audit actor_ip")
	}
	if event.InitiatorIP != "" && net.ParseIP(event.InitiatorIP) == nil {
		return Event{}, fmt.Errorf("invalid audit initiator_ip")
	}
	if event.ParentEventID != "" {
		if _, err := uuid.Parse(event.ParentEventID); err != nil {
			return Event{}, fmt.Errorf("invalid audit parent_event_id")
		}
	}
	for name, value := range map[string]string{
		"actor_user_agent": event.ActorUserAgent, "http_route": event.HTTPRoute,
		"change_summary": event.ChangeSummary,
	} {
		if ContainsPII(value) {
			return Event{}, fmt.Errorf("audit %s contains PII", name)
		}
		if len(value) > MaxLongFieldLen {
			return Event{}, fmt.Errorf("audit %s exceeds max length", name)
		}
	}
	for name, value := range map[string]string{
		"actor_login": event.ActorLogin, "auth_method": event.AuthMethod,
		"initiator_login": event.InitiatorLogin, "resource": event.Resource,
		"resource_id": event.ResourceID, "service_version": event.ServiceVersion,
		"deployment_environment": event.DeploymentEnvironment, "k8s_pod": event.K8sPod,
		"http_method": event.HTTPMethod, "request_id": event.RequestID,
	} {
		if len(value) > MaxShortFieldLen {
			return Event{}, fmt.Errorf("audit %s exceeds max length", name)
		}
	}
	if _, ok := auditDecisions[event.Decision]; !ok {
		return Event{}, fmt.Errorf("invalid audit decision")
	}
	if event.Outcome != "" {
		if _, ok := auditOutcomes[event.Outcome]; !ok {
			return Event{}, fmt.Errorf("invalid audit outcome")
		}
	}
	if event.ErrorCode != "" && !validAuditID(event.ErrorCode) {
		return Event{}, fmt.Errorf("invalid audit error_code")
	}
	for _, scope := range event.Scopes {
		if !validAuditID(scope) {
			return Event{}, fmt.Errorf("invalid audit scope")
		}
	}
	if err := validateMetadata(event.Metadata, metadataKeys); err != nil {
		return Event{}, err
	}
	for _, field := range []*string{
		&event.SchemaVersion, &event.EventID, &event.Timestamp, &event.ServiceID,
		&event.CorrelationID, &event.TenantID, &event.Subject, &event.Actor,
		&event.ActorType, &event.InitiatorID, &event.InitiatorType, &event.OnBehalfOf,
		&event.AgentID, &event.AgentVersion, &event.Action, &event.Target,
		&event.ToolID, &event.ToolVersion, &event.Audience, &event.Decision,
		&event.Outcome, &event.ErrorCode,
	} {
		*field = RedactString(*field)
	}
	for i, scope := range event.Scopes {
		event.Scopes[i] = RedactString(scope)
	}
	for _, field := range []*string{
		&event.OccurredAt, &event.ActorLogin, &event.ActorIP, &event.ActorUserAgent,
		&event.SessionID, &event.OperationID, &event.AuthMethod, &event.InitiatorLogin, &event.InitiatorIP,
		&event.ServiceVersion, &event.DeploymentEnvironment, &event.K8sPod,
		&event.HTTPMethod, &event.HTTPRoute, &event.RequestID,
		&event.Resource, &event.ResourceID, &event.ChangeSummary, &event.ParentEventID,
		&event.TraceID, &event.SpanID,
	} {
		*field = RedactString(*field)
	}
	return event, nil
}

func validAuditID(value string) bool {
	return auditIDPattern.MatchString(value)
}

func validateMetadata(metadata map[string]any, allowed map[string]struct{}) error {
	for key, value := range metadata {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("audit metadata key %q is not allowlisted", key)
		}
		if ContainsPIIValue(value) {
			return fmt.Errorf("audit metadata %s contains PII", key)
		}
		switch key {
		case "retryable", "dedup":
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("audit metadata %s must be bool", key)
			}
		case "tokens_used", "tool_calls":
			n, ok := value.(int)
			if !ok || n < 0 {
				return fmt.Errorf("audit metadata %s must be a non-negative integer", key)
			}
		case "idempotency_key_hash":
			s, ok := value.(string)
			if !ok || (s != "" && !keyHashPattern.MatchString(s)) {
				return fmt.Errorf("audit metadata %s must be a key hash", key)
			}
		case "status", "command_id":
			s, ok := value.(string)
			if !ok || (s != "" && !validAuditID(s)) {
				return fmt.Errorf("audit metadata %s must be an ID", key)
			}
		}
	}
	return nil
}
