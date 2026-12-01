package audit

import (
	"context"
	"net"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// ContextKey is the typed key producers can use for context values named
// after audit fields, e.g. context.WithValue(ctx, audit.ContextKey("actor_sub"), id).
type ContextKey string

type valuesKey struct{}

// WithValues attaches a map of audit identity values to ctx. Values can also
// be supplied by context.WithValue with a string or ContextKey key.
func WithValues(ctx context.Context, values map[string]any) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, valuesKey{}, values)
}

// Identity is the audit-relevant part of a request or command context.
type Identity struct {
	Actor          string
	ActorType      string
	ActorLogin     string
	ActorIP        string
	ActorUserAgent string
	SessionID      string
	OperationID    string
	AuthMethod     string
	RequestID      string

	InitiatorID    string
	InitiatorType  string
	InitiatorLogin string
	InitiatorIP    string

	TraceID string
	SpanID  string
}

// Apply fills empty Event fields from the identity; producer-supplied values
// always win.
func (i Identity) Apply(event *Event) {
	if event == nil {
		return
	}
	for _, pair := range []struct {
		dst *string
		src string
	}{
		{&event.Actor, i.Actor}, {&event.ActorType, i.ActorType},
		{&event.ActorLogin, i.ActorLogin}, {&event.ActorIP, i.ActorIP},
		{&event.ActorUserAgent, i.ActorUserAgent}, {&event.SessionID, i.SessionID},
		{&event.OperationID, i.OperationID}, {&event.AuthMethod, i.AuthMethod}, {&event.RequestID, i.RequestID},
		{&event.InitiatorID, i.InitiatorID}, {&event.InitiatorType, i.InitiatorType},
		{&event.InitiatorLogin, i.InitiatorLogin}, {&event.InitiatorIP, i.InitiatorIP},
		{&event.TraceID, i.TraceID}, {&event.SpanID, i.SpanID},
	} {
		if *pair.dst == "" {
			*pair.dst = pair.src
		}
	}
}

// FromContext extracts identity values from ctx. Supported source order:
// WithValues map, ContextKey/string context values, then the current OTel
// span for trace_id and span_id. No service or domain names are assumed.
func FromContext(ctx context.Context) Identity {
	if ctx == nil {
		return Identity{}
	}
	id := Identity{
		Actor:          firstString(ctx, "actor_sub", "sub", "user_id", "actor"),
		ActorLogin:     firstString(ctx, "login", "preferred_username", "username", "actor_login"),
		ActorIP:        validIP(firstString(ctx, "actor_ip", "ip", "client_ip", "remote_addr")),
		ActorUserAgent: firstString(ctx, "user_agent", "http_user_agent", "actor_user_agent"),
		SessionID:      firstString(ctx, "session_id"),
		OperationID:    firstString(ctx, "operation_id"),
		AuthMethod:     validEnum(firstString(ctx, "auth_method"), auditAuthMethods),
		RequestID:      firstString(ctx, "request_id"),
		InitiatorID:    firstString(ctx, "initiator_id", "initiator_sub", "actor_sub", "sub", "user_id", "actor"),
		InitiatorLogin: firstString(ctx, "initiator_login", "initiator_id", "login", "preferred_username", "username"),
		InitiatorIP:    validIP(firstString(ctx, "initiator_ip", "initiator_client_ip")),
		ActorType:      validEnum(firstString(ctx, "actor_type"), auditActorTypes),
		InitiatorType:  validEnum(firstString(ctx, "initiator_type"), auditInitiatorTypes),
	}
	id.TraceID = firstString(ctx, "trace_id")
	id.SpanID = firstString(ctx, "span_id")
	if !traceIDPattern.MatchString(id.TraceID) || !spanIDPattern.MatchString(id.SpanID) {
		sc := trace.SpanFromContext(ctx).SpanContext()
		if sc.IsValid() {
			if !traceIDPattern.MatchString(id.TraceID) {
				id.TraceID = sc.TraceID().String()
			}
			if !spanIDPattern.MatchString(id.SpanID) {
				id.SpanID = sc.SpanID().String()
			}
		}
	}
	return id
}

// FromHTTP extracts identity values from HTTP headers and the request context.
// X-Forwarded-For, User-Agent, X-Request-Id and X-Session-Id are platform headers;
// context values and OTel span take precedence for explicit identity fields.
func FromHTTP(r *http.Request) Identity {
	if r == nil {
		return Identity{}
	}
	id := FromContext(r.Context())
	if id.ActorUserAgent == "" {
		id.ActorUserAgent = strings.TrimSpace(r.Header.Get("User-Agent"))
	}
	if id.RequestID == "" {
		id.RequestID = strings.TrimSpace(r.Header.Get("X-Request-Id"))
	}
	if id.SessionID == "" {
		id.SessionID = strings.TrimSpace(r.Header.Get("X-Session-Id"))
	}
	if id.OperationID == "" {
		id.OperationID = strings.TrimSpace(r.Header.Get("X-Operation-Id"))
	}
	if id.ActorIP == "" {
		id.ActorIP = firstForwardedFor(r.Header.Get("X-Forwarded-For"))
	}
	if id.InitiatorIP == "" {
		id.InitiatorIP = id.ActorIP
	}
	return id
}

func firstForwardedFor(value string) string {
	if part, _, ok := strings.Cut(value, ","); ok {
		return strings.TrimSpace(part)
	}
	return strings.TrimSpace(value)
}

func firstString(ctx context.Context, keys ...string) string {
	var values map[string]any
	if v := ctx.Value(valuesKey{}); v != nil {
		values, _ = v.(map[string]any)
	}
	for _, key := range keys {
		if values != nil {
			if s, ok := values[key].(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
		for _, candidate := range []any{ctx.Value(ContextKey(key)), ctx.Value(key)} {
			if s, ok := candidate.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func validIP(value string) string {
	if value == "" || net.ParseIP(value) == nil {
		return ""
	}
	return value
}

func validEnum(value string, allowed map[string]struct{}) string {
	if _, ok := allowed[value]; ok {
		return value
	}
	return ""
}
