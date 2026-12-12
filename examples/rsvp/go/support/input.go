package support

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"
)

// MaxBody is the request body cap (2 MiB), as in Laravel Go and Laravel Rust.
const MaxBody = 2 << 20

// Input is the request's body input after Laravel's TrimStrings + ConvertEmptyStringsToNull.
// A value is a string, a []any (from name[]= or a JSON list), or another JSON value. Absent
// fields (missing, null, empty string, empty list) are not in the map.
type Input struct {
	Values    map[string]any
	Malformed bool // bad percent-encoding, invalid UTF-8 or NUL: a 400 after auth
	BadJSON   bool // a JSON body that isn't valid JSON: a 400 after auth
}

// notTrimmed are fields whose surrounding spaces are kept, as Laravel's TrimStrings does.
var notTrimmed = map[string]bool{"password": true, "password_confirmation": true, "current_password": true}

type inputKey struct{}

func WithInput(r context.Context, in *Input) context.Context {
	return context.WithValue(r, inputKey{}, in)
}

// InputFrom returns the parsed input (never nil).
func InputFrom(ctx context.Context) *Input {
	if in, ok := ctx.Value(inputKey{}).(*Input); ok {
		return in
	}
	return &Input{Values: map[string]any{}}
}

// String returns a field's value: present is false when absent; ok is false when it is present
// but not a string (a list, a number, an object), which validation reports as a wrong type.
func (in *Input) String(field string) (value string, present, ok bool) {
	v, present := in.Values[field]
	if !present {
		return "", false, true
	}
	s, ok := v.(string)
	return s, true, ok
}

// ParseBody reads a form or JSON body, by Content-Type.
func ParseBody(contentType string, body []byte) *Input {
	if strings.Contains(strings.ToLower(contentType), "json") {
		return parseJSON(body)
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "application/x-www-form-urlencoded") {
		return ParseQuery(string(body))
	}
	return &Input{Values: map[string]any{}}
}

// ParseQuery parses a query string or form body: only '&' separates, the last repeat wins,
// name[]= builds a list. Every field that parses is kept even when another is malformed.
func ParseQuery(raw string) *Input {
	in := &Input{Values: map[string]any{}}
	for _, pair := range strings.Split(raw, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		key, err1 := url.QueryUnescape(k)
		val, err2 := url.QueryUnescape(v)
		if err1 != nil || err2 != nil || !clean(key) || !clean(val) {
			in.Malformed = true
			continue
		}
		if name, isList := strings.CutSuffix(key, "[]"); isList {
			list, _ := in.Values[name].([]any)
			in.Values[name] = append(list, normalise(name, val))
			continue
		}
		if n := normalise(key, val); n != nil {
			in.Values[key] = n
		} else {
			delete(in.Values, key)
		}
	}
	return in
}

// Clean reports whether s is valid UTF-8 without NUL characters.
func clean(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// CleanPath reports whether a decoded path or raw query is acceptable input.
func CleanPath(s string) bool { return clean(s) }

func normalise(key string, v any) any {
	switch t := v.(type) {
	case string:
		if !notTrimmed[key] {
			t = strings.TrimSpace(t)
		}
		if t == "" {
			return nil
		}
		return t
	case []any:
		if len(t) == 0 {
			return nil
		}
		for i := range t {
			t[i] = normalise(key, t[i])
		}
		return t
	}
	return v
}

func parseJSON(body []byte) *Input {
	in := &Input{Values: map[string]any{}}
	if len(bytes.TrimSpace(body)) == 0 {
		return in
	}
	if !utf8.Valid(body) || loneSurrogate(body) {
		in.BadJSON = true
		return in
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		in.BadJSON = true
		return in
	}
	if _, err := dec.Token(); err != io.EOF {
		in.BadJSON = true // trailing data after the value
		return in
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return in // valid JSON that isn't an object is empty input
	}
	for k, val := range obj {
		if hasNUL(val) || strings.ContainsRune(k, 0) {
			in.Malformed = true
			continue
		}
		if n := normalise(k, val); n != nil {
			in.Values[k] = n
		}
	}
	return in
}

func hasNUL(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.ContainsRune(t, 0)
	case []any:
		for _, x := range t {
			if hasNUL(x) {
				return true
			}
		}
	case map[string]any:
		for k, x := range t {
			if strings.ContainsRune(k, 0) || hasNUL(x) {
				return true
			}
		}
	}
	return false
}

// loneSurrogate finds a \u escape for half a surrogate pair, which Go's decoder would silently
// turn into U+FFFD. Backslashes only occur inside strings in JSON, so no string tracking is needed.
func loneSurrogate(b []byte) bool {
	hex := func(i int) (int, bool) {
		if i+6 > len(b) || b[i] != '\\' || b[i+1] != 'u' {
			return 0, false
		}
		n := 0
		for _, c := range b[i+2 : i+6] {
			switch {
			case c >= '0' && c <= '9':
				n = n*16 + int(c-'0')
			case c >= 'a' && c <= 'f':
				n = n*16 + int(c-'a'+10)
			case c >= 'A' && c <= 'F':
				n = n*16 + int(c-'A'+10)
			default:
				return 0, false
			}
		}
		return n, true
	}
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		n, ok := hex(i)
		if !ok {
			i++ // skip the escaped character
			continue
		}
		switch {
		case n >= 0xD800 && n <= 0xDBFF:
			low, ok := hex(i + 6)
			if !ok || low < 0xDC00 || low > 0xDFFF {
				return true
			}
			i += 11
		case n >= 0xDC00 && n <= 0xDFFF:
			return true
		default:
			i += 5
		}
	}
	return false
}

// OldInput is the input to refill a failed form with: string fields, never passwords.
func OldInput(r interface{ Context() context.Context }) map[string]string {
	old := map[string]string{}
	for k, v := range InputFrom(r.Context()).Values {
		if s, ok := v.(string); ok && !notTrimmed[k] {
			old[k] = s
		}
	}
	return old
}
