package support

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidationError is the 422 body: message plus errors, fields in the order they were checked.
type ValidationError struct {
	fields []string
	errors map[string][]string
}

func (v *ValidationError) Error() string { return v.Message() }

func (v *ValidationError) Add(field, message string) {
	if v.errors == nil {
		v.errors = map[string][]string{}
	}
	if _, ok := v.errors[field]; !ok {
		v.fields = append(v.fields, field)
	}
	v.errors[field] = append(v.errors[field], message)
}

// All returns every message, in order.
func (v *ValidationError) All() []string {
	var out []string
	for _, f := range v.fields {
		out = append(out, v.errors[f]...)
	}
	return out
}

func (v *ValidationError) Failed() bool { return len(v.fields) > 0 }

func (v *ValidationError) Message() string {
	if !v.Failed() {
		return ""
	}
	n := -1
	for _, f := range v.fields {
		n += len(v.errors[f])
	}
	first := v.errors[v.fields[0]][0]
	switch n {
	case 0:
		return first
	case 1:
		return first + " (and 1 more error)"
	}
	return fmt.Sprintf("%s (and %d more errors)", first, n)
}

func (v *ValidationError) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(`{"message":`)
	writeJSON(&b, v.Message())
	b.WriteString(`,"errors":{`)
	for i, f := range v.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSON(&b, f)
		b.WriteByte(':')
		writeJSON(&b, v.errors[f])
	}
	b.WriteString("}}")
	return b.Bytes(), nil
}

func writeJSON(b *bytes.Buffer, v any) {
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	b.Truncate(b.Len() - 1) // Encode's newline
}

// Present: not missing, null, empty string or empty list (input is already normalised).
func Present(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case []any:
		return len(t) > 0
	}
	return true
}

// String checks a string field: required, string, an optional format, max characters.
// It returns nil when the field is absent or invalid.
func (v *ValidationError) String(field string, val any, required bool, format func(string) bool, formatMsg string, max int) *string {
	if !Present(val) {
		if required {
			v.Add(field, fmt.Sprintf("The %s field is required.", field))
		}
		return nil
	}
	s, ok := val.(string)
	if !ok {
		v.Add(field, fmt.Sprintf("The %s field must be a string.", field))
		return nil
	}
	valid := true
	if format != nil && !format(s) {
		v.Add(field, fmt.Sprintf(formatMsg, field))
		valid = false
	}
	if utf8.RuneCountInString(s) > max {
		v.Add(field, fmt.Sprintf("The %s field must not be greater than %d characters.", field, max))
		valid = false
	}
	if !valid {
		return nil
	}
	return &s
}

// StringList checks an optional list of required strings: array, max items, then each item.
func (v *ValidationError) StringList(field string, val any, maxItems, maxLen int) []string {
	out := []string{}
	if !Present(val) {
		return out
	}
	list, ok := val.([]any)
	if !ok {
		v.Add(field, fmt.Sprintf("The %s field must be an array.", field))
		return out
	}
	if len(list) > maxItems {
		v.Add(field, fmt.Sprintf("The %s field must not have more than %d items.", field, maxItems))
	}
	for i, item := range list {
		if s := v.String(fmt.Sprintf("%s.%d", field, i), item, true, nil, "", maxLen); s != nil {
			out = append(out, *s)
		}
	}
	return out
}

const URLMessage = "The %s field must be a valid URL."

var urlPattern = regexp.MustCompile(`^(?i:https?)://(?:[^/?#@]*@)?` +
	`([\p{L}\p{M}\p{N}-]+(?:\.[\p{L}\p{M}\p{N}-]+)*|\[([0-9A-Fa-f:.]+)\])` +
	`(?::[0-9]+)?(?:[/?#].*)?$`)

// IsURL is Laravel's url:http,https as the skill defines it.
func IsURL(s string) bool {
	if strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	m := urlPattern.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	if m[2] != "" {
		ip := net.ParseIP(m[2])
		return ip != nil && strings.Contains(m[2], ":")
	}
	return true
}
