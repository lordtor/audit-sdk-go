package audit

import (
	"reflect"
	"regexp"
	"strings"
)

var (
	jwtLike           = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	emailLike         = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	phoneLike         = regexp.MustCompile(`(^|[^A-Za-z0-9])((?:\+?[0-9]{1,3}[\s.-]+)?(?:\([0-9]{3}\)|[0-9]{3})[\s.-]+[0-9]{3}[\s.-]+[0-9]{4})([^A-Za-z0-9]|$)`)
	ssnLike           = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
	addressLike       = regexp.MustCompile(`(?i)\b\d+\s+[A-Za-z][A-Za-z0-9 .'-]{3,}\s+(st|street|ave|avenue|rd|road|blvd|boulevard|dr|drive|ln|lane|ct|court|way|pl|place)\b`)
	credentialSet     = regexp.MustCompile(`(?i)\b(authorization|access[_-]?token|refresh[_-]?token|api[_-]?key|client[_-]?secret|password|secret|token|credential)\b(\s*[:=]\s*)\S[^\r\n]*`)
	bearerLike        = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._+/=-]+`)
	camelCase         = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	redactionMarkerRe = regexp.MustCompile(`\[REDACTED(?:_[A-Z]+)?\]`)

	secretKeys = map[string]struct{}{
		"authorization": {}, "access_token": {}, "refresh_token": {}, "token": {}, "jwt": {},
		"client_secret": {}, "password": {}, "secret": {}, "api_key": {}, "private_key": {},
		"raw_body": {}, "request_body": {}, "response_body": {}, "body": {}, "payload": {},
		"cookie": {}, "set-cookie": {}, "session": {}, "session_id": {},
	}
	piiKeys = map[string]struct{}{
		"email": {}, "phone": {}, "phone_number": {}, "mobile": {}, "first_name": {}, "last_name": {},
		"full_name": {}, "name": {}, "user_name": {}, "username": {}, "ssn": {}, "address": {},
	}
)

func sensitiveFullKeys() map[string]struct{} {
	out := map[string]struct{}{}
	for _, set := range []map[string]struct{}{secretKeys, piiKeys} {
		for key := range set {
			out[strings.Join(normalizeKey(key), "_")] = struct{}{}
		}
	}
	return out
}

func normalizeKey(key string) []string {
	expanded := camelCase.ReplaceAllString(key, "${1}_${2}")
	lowered := strings.ToLower(expanded)
	return strings.FieldsFunc(lowered, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

var sensitiveKeysNormalized = sensitiveFullKeys()

func isSensitiveKey(key string) bool {
	normalized := strings.Join(normalizeKey(key), "_")
	if normalized == "" {
		return false
	}
	for sensitive := range sensitiveKeysNormalized {
		if normalized == sensitive ||
			strings.HasSuffix(normalized, "_"+sensitive) ||
			strings.HasPrefix(normalized, sensitive+"_") ||
			strings.Contains(normalized, "_"+sensitive+"_") {
			return true
		}
	}
	return false
}

type visitKey struct {
	typ reflect.Type
	ptr uintptr
}

// ContainsPIIValue reports whether a value of any shape contains PII.
func ContainsPIIValue(value any) bool {
	return containsPIIValue(reflect.ValueOf(value), map[visitKey]bool{})
}

func containsPIIValue(value reflect.Value, active map[visitKey]bool) bool {
	if !value.IsValid() {
		return false
	}
	switch value.Kind() {
	case reflect.String:
		return ContainsPII(value.String())
	case reflect.Interface:
		if value.IsNil() {
			return false
		}
		return containsPIIValue(value.Elem(), active)
	case reflect.Pointer:
		if value.IsNil() {
			return false
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return true
		}
		active[key] = true
		defer delete(active, key)
		return containsPIIValue(value.Elem(), active)
	case reflect.Map:
		if value.IsNil() {
			return false
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return true
		}
		active[key] = true
		defer delete(active, key)
		iter := value.MapRange()
		for iter.Next() {
			if containsPIIValue(iter.Key(), active) || containsPIIValue(iter.Value(), active) {
				return true
			}
		}
	case reflect.Slice:
		if value.IsNil() {
			return false
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return true
		}
		active[key] = true
		defer delete(active, key)
		fallthrough
	case reflect.Array:
		for i := 0; i < value.Len(); i++ {
			if containsPIIValue(value.Index(i), active) {
				return true
			}
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).PkgPath != "" {
				continue
			}
			if containsPIIValue(value.Field(i), active) {
				return true
			}
		}
	}
	return false
}

// ContainsPII detects credentials and personal data in a string.
func ContainsPII(s string) bool {
	if s == "" {
		return false
	}
	s = redactionMarkerRe.ReplaceAllString(s, "")
	return jwtLike.MatchString(s) || emailLike.MatchString(s) || ssnLike.MatchString(s) || addressLike.MatchString(s) || phoneLike.MatchString(s) || bearerLike.MatchString(s) || credentialSet.MatchString(s)
}

// RedactString masks credentials and personal data in a string.
func RedactString(s string) string {
	if s == "" {
		return s
	}
	s = jwtLike.ReplaceAllString(s, "[REDACTED_JWT]")
	s = emailLike.ReplaceAllString(s, "[REDACTED_EMAIL]")
	s = ssnLike.ReplaceAllString(s, "[REDACTED_PII]")
	s = addressLike.ReplaceAllString(s, "[REDACTED_PII]")
	s = phoneLike.ReplaceAllString(s, "$1[REDACTED_PII]$3")
	s = bearerLike.ReplaceAllString(s, "Bearer [REDACTED]")
	s = credentialSet.ReplaceAllString(s, "$1$2[REDACTED]")
	return s
}

// RedactMap redacts sensitive keys and PII values of a metadata map.
func RedactMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveKey(k) {
			out[RedactString(k)] = "[REDACTED]"
			continue
		}
		out[RedactString(k)] = RedactValue(v)
	}
	return out
}

// RedactValue redacts values of any shape, including typed collections and
// cyclic structures.
func RedactValue(v any) any {
	return redactValue(reflect.ValueOf(v), map[visitKey]bool{})
}

func redactValue(value reflect.Value, active map[visitKey]bool) any {
	if !value.IsValid() {
		return nil
	}
	switch value.Kind() {
	case reflect.String:
		return RedactString(value.String())
	case reflect.Interface:
		if value.IsNil() {
			return nil
		}
		return redactValue(value.Elem(), active)
	case reflect.Pointer:
		if value.IsNil() {
			return value.Interface()
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return "[REDACTED_PII]"
		}
		active[key] = true
		defer delete(active, key)
		return redactValue(value.Elem(), active)
	case reflect.Map:
		if value.IsNil() {
			return value.Interface()
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return "[REDACTED_PII]"
		}
		active[key] = true
		defer delete(active, key)
		if value.Type().Key().Kind() == reflect.String {
			out := make(map[string]any, value.Len())
			iter := value.MapRange()
			for iter.Next() {
				k := iter.Key().String()
				if isSensitiveKey(k) {
					out[RedactString(k)] = "[REDACTED]"
					continue
				}
				out[RedactString(k)] = redactValue(iter.Value(), active)
			}
			return out
		}
		out := make([]any, 0, value.Len()*2)
		iter := value.MapRange()
		for iter.Next() {
			out = append(out, redactValue(iter.Key(), active))
			out = append(out, redactValue(iter.Value(), active))
		}
		return out
	case reflect.Slice:
		if value.IsNil() {
			return value.Interface()
		}
		key := visitKey{typ: value.Type(), ptr: value.Pointer()}
		if active[key] {
			return "[REDACTED_PII]"
		}
		active[key] = true
		defer delete(active, key)
		fallthrough
	case reflect.Array:
		out := make([]any, value.Len())
		for i := 0; i < value.Len(); i++ {
			out[i] = redactValue(value.Index(i), active)
		}
		return out
	case reflect.Struct:
		out := make(map[string]any, value.NumField())
		for i := 0; i < value.NumField(); i++ {
			field := value.Type().Field(i)
			if field.PkgPath != "" {
				continue
			}
			if isSensitiveKey(field.Name) {
				out[field.Name] = "[REDACTED]"
				continue
			}
			out[field.Name] = redactValue(value.Field(i), active)
		}
		return out
	}
	if value.CanInterface() {
		return value.Interface()
	}
	return nil
}
