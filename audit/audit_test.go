package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel/trace"
)

type fakePublisher struct {
	subject string
	data    []byte
	ack     *nats.PubAck
	err     error
}

func (f *fakePublisher) Publish(subject string, data []byte, _ ...nats.PubOpt) (*nats.PubAck, error) {
	f.subject = subject
	f.data = append([]byte(nil), data...)
	return f.ack, f.err
}

func validV4() Event {
	return Event{
		SchemaVersion: SchemaVersionV4,
		EventID:       "2b6f1e3e-6b9e-4d3a-9c9e-1d2f3a4b5c6d",
		OccurredAt:    "2026-11-30T10:00:00Z",
		ServiceID:     "mail-service",
		CorrelationID: "inst-42",
		Actor:         "service-account-mail",
		ActorType:     ActorTypeService,
		InitiatorID:   "user-1",
		InitiatorType: InitiatorUser,
		Action:        "mail.send",
		Decision:      "allow",
		Outcome:       "success",
		ChangeSummary: "notification sent",
	}
}

func TestValidateEvent(t *testing.T) {
	if _, err := ValidateEvent(validV4()); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	tests := map[string]func(*Event){
		"correlation":  func(e *Event) { e.CorrelationID = "user@example.com" },
		"schema":       func(e *Event) { e.SchemaVersion = "platform.audit.v999" },
		"actor type":   func(e *Event) { e.ActorType = "robot" },
		"initiator":    func(e *Event) { e.InitiatorID = "" },
		"auth method":  func(e *Event) { e.AuthMethod = "magic" },
		"actor ip":     func(e *Event) { e.ActorIP = "999.1.1.1" },
		"operation id": func(e *Event) { e.OperationID = "bad operation" },
		"parent id":    func(e *Event) { e.ParentEventID = "not-a-uuid" },
		"event id":     func(e *Event) { e.EventID = "not-a-uuid" },
		"occurred at":  func(e *Event) { e.OccurredAt = "yesterday" },
		"trace id":     func(e *Event) { e.TraceID = "xyz" },
		"summary pii":  func(e *Event) { e.ChangeSummary = "sent to user@example.com" },
		"long summary": func(e *Event) { e.ChangeSummary = strings.Repeat("x", MaxLongFieldLen+1) },
		"decision":     func(e *Event) { e.Decision = "maybe" },
		"outcome":      func(e *Event) { e.Outcome = "mystery" },
		"metadata key": func(e *Event) { e.Metadata = map[string]any{"x_email": "user@example.com"} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			ev := validV4()
			mutate(&ev)
			if _, err := ValidateEvent(ev); err == nil {
				t.Fatal("invalid event accepted")
			}
		})
	}
}

func TestValidateEventPreservesSafeStrings(t *testing.T) {
	ev := validV4()
	ev.ActorLogin = "alice"
	got, err := ValidateEvent(ev)
	if err != nil {
		t.Fatal(err)
	}
	if got.ActorLogin != "alice" || got.Actor != ev.Actor {
		t.Fatalf("event changed unexpectedly: %+v", got)
	}
}

func TestNATSSinkPublish(t *testing.T) {
	pub := &fakePublisher{ack: &nats.PubAck{}}
	sink, err := NewNATSSink(pub, "wf.evt.audit.test.write")
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Write(context.Background(), validV4()); err != nil {
		t.Fatal(err)
	}
	if pub.subject != "wf.evt.audit.test.write" {
		t.Fatalf("subject=%s", pub.subject)
	}
	var decoded Event
	if err := json.Unmarshal(pub.data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ServiceID != "mail-service" || decoded.CorrelationID != "inst-42" {
		t.Fatalf("payload=%s", pub.data)
	}
}

func TestNATSSinkRequiresPublisherAndPubAck(t *testing.T) {
	if _, err := NewNATSSink(nil, ""); err == nil {
		t.Fatal("nil publisher accepted")
	}
	pub := &fakePublisher{}
	sink, err := NewNATSSink(pub, "wf.evt.audit.test.write")
	if err != nil {
		t.Fatal(err)
	}
	if err := sink.Write(t.Context(), validV4()); err == nil || !strings.Contains(err.Error(), "PubAck") {
		t.Fatalf("nil PubAck error=%v", err)
	}
	pub.ack = &nats.PubAck{}
	pub.err = errors.New("publish failed")
	if err := sink.Write(t.Context(), validV4()); err == nil {
		t.Fatal("publish error ignored")
	}
}

func TestNATSSinkSubjectAllowlist(t *testing.T) {
	pub := &fakePublisher{ack: &nats.PubAck{}}
	sink, err := NewNATSSink(pub, "wf.evt.audit.test.write", WithAllowedSubjects(map[string]struct{}{
		"agent.tool.called": {},
	}))
	if err != nil {
		t.Fatal(err)
	}
	ev := validV4()
	ev.Subject = "arbitrary.subject"
	if err := sink.Write(t.Context(), ev); err == nil || !strings.Contains(err.Error(), "subject") {
		t.Fatalf("subject error=%v", err)
	}
	if pub.subject != "" {
		t.Fatalf("unexpected publish to %s", pub.subject)
	}
	ev.Subject = "agent.tool.called"
	if err := sink.Write(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
	if pub.subject != "agent.tool.called" {
		t.Fatalf("subject=%s", pub.subject)
	}
}

func TestNATSSinkDefaultPlatformSubject(t *testing.T) {
	pub := &fakePublisher{ack: &nats.PubAck{}}
	sink, err := NewNATSSink(pub, "wf.evt.audit.test.write")
	if err != nil {
		t.Fatal(err)
	}
	ev := validV4()
	ev.Subject = SubjectFor("other")
	if err := sink.Write(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
	if pub.subject != SubjectFor("other") {
		t.Fatalf("subject=%s", pub.subject)
	}
}

func TestNATSSinkCustomMetadataKeys(t *testing.T) {
	pub := &fakePublisher{ack: &nats.PubAck{}}
	sink, err := NewNATSSink(pub, "wf.evt.audit.test.write", WithMetadataKeys(map[string]struct{}{"custom": {}}))
	if err != nil {
		t.Fatal(err)
	}
	ev := validV4()
	ev.Metadata = map[string]any{"retryable": true}
	if err := sink.Write(t.Context(), ev); err == nil {
		t.Fatal("default metadata key accepted under custom allowlist")
	}
	ev.Metadata = map[string]any{"custom": "ok"}
	if err := sink.Write(t.Context(), ev); err != nil {
		t.Fatal(err)
	}
}

func TestRedaction(t *testing.T) {
	if !ContainsPII("user@example.com") || !ContainsPII("Bearer abc.def") {
		t.Fatal("PII not detected")
	}
	if got := RedactString("contact user@example.com"); strings.Contains(got, "user@example.com") {
		t.Fatalf("email not redacted: %s", got)
	}
	out := RedactMap(map[string]any{"access_token": "secret", "nested": map[string]any{"note": "123-45-6789"}})
	encoded, _ := json.Marshal(out)
	for _, leak := range []string{"secret", "123-45-6789"} {
		if strings.Contains(string(encoded), leak) {
			t.Fatalf("PII leak: %s", encoded)
		}
	}
	cyclic := map[string]any{}
	cyclic["self"] = cyclic
	if !ContainsPIIValue(cyclic) {
		t.Fatal("cycle not detected")
	}
}

func TestFromContextAndHTTP(t *testing.T) {
	ctx := WithValues(context.Background(), map[string]any{
		"actor_sub":    "user-1",
		"login":        "alice",
		"actor_ip":     "192.0.2.10",
		"user_agent":   "test-agent",
		"session_id":   "sess-1",
		"operation_id": "op-1",
		"auth_method":  AuthMethodOIDC,
		"actor_type":   ActorTypeUser,
	})
	traceID, err := trace.TraceIDFromHex("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	spanID, err := trace.SpanIDFromHex("0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID})
	ctx = trace.ContextWithSpanContext(ctx, sc)
	id := FromContext(ctx)
	if id.Actor != "user-1" || id.ActorLogin != "alice" || id.ActorIP != "192.0.2.10" ||
		id.ActorType != ActorTypeUser || id.SessionID != "sess-1" || id.OperationID != "op-1" || id.AuthMethod != AuthMethodOIDC ||
		id.TraceID != traceID.String() || id.SpanID != spanID.String() {
		t.Fatalf("identity=%+v", id)
	}
	ev := validV4()
	ev.Actor = ""
	id.Apply(&ev)
	if ev.Actor != "user-1" || ev.ActorLogin != "alice" || ev.OperationID != "op-1" {
		t.Fatalf("event not enriched: %+v", ev)
	}

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 203.0.113.1")
	req.Header.Set("User-Agent", "http-agent")
	req.Header.Set("X-Request-Id", "req-1")
	req.Header.Set("X-Operation-Id", "op-http")
	fromHTTP := FromHTTP(req)
	if fromHTTP.ActorIP != "198.51.100.7" || fromHTTP.ActorUserAgent != "http-agent" || fromHTTP.RequestID != "req-1" || fromHTTP.OperationID != "op-http" {
		t.Fatalf("http identity=%+v", fromHTTP)
	}
}
