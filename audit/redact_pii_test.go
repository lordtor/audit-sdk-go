package audit

import "testing"

func TestContainsPIIIgnoresRedactionMarkers(t *testing.T) {
	for _, s := range []string{
		"token:[REDACTED]", "Bearer [REDACTED]", "password=[REDACTED]", "[REDACTED_JWT]", "[REDACTED_EMAIL]", "[REDACTED_PII]", "[REDACTED_SECRET]",
	} {
		if ContainsPII(s) {
			t.Fatalf("redaction marker flagged: %q", s)
		}
	}
	for _, s := range []string{"token=abc123", "user@example.com", "password=hunter2"} {
		if !ContainsPII(s) {
			t.Fatalf("real secret not flagged: %q", s)
		}
	}
}
