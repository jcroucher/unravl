package support

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

const MaxBodyBytes = 2 << 20 // 2 MiB

type bodyKey struct{}

// ReadBody enforces the body cap (413) and keeps the bytes for Input. It runs after route
// matching and before auth.
func ReadBody(r *http.Request) (*http.Request, error) {
	if r.ContentLength > MaxBodyBytes {
		return r, Abort(http.StatusRequestEntityTooLarge, "The POST data is too large.")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxBodyBytes+1))
	if err != nil {
		return r, Abort(http.StatusBadRequest)
	}
	if len(body) > MaxBodyBytes {
		return r, Abort(http.StatusRequestEntityTooLarge, "The POST data is too large.")
	}
	return r.WithContext(context.WithValue(r.Context(), bodyKey{}, body)), nil
}

var errBadRequest = Abort(http.StatusBadRequest)

// Input returns the request's input after the path and query have been checked: the JSON
// object body (or empty input), trimmed, with empty strings as null.
func Input(r *http.Request) (map[string]any, error) {
	if err := checkPath(r); err != nil {
		return nil, err
	}
	in := map[string]any{}
	body, _ := r.Context().Value(bodyKey{}).([]byte)
	if !strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "json") || len(bytes.TrimSpace(body)) == 0 {
		return in, nil
	}
	if !utf8.Valid(body) || !json.Valid(body) || hasLoneSurrogate(body) {
		return nil, Abort(http.StatusBadRequest, "The request body is not valid JSON.")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, Abort(http.StatusBadRequest, "The request body is not valid JSON.")
	}
	if hasNUL(v) {
		return nil, errBadRequest
	}
	if obj, ok := v.(map[string]any); ok {
		in = normalise(obj).(map[string]any)
	}
	return in, nil
}

// Query parses the query string: only & separates, the last value wins, name[] makes a
// list, values are trimmed and empty ones are absent. Malformed encoding is a 400.
func Query(r *http.Request) (map[string]any, error) {
	if err := checkPath(r); err != nil {
		return nil, err
	}
	q := map[string]any{}
	for _, pair := range strings.Split(r.URL.RawQuery, "&") {
		if pair == "" {
			continue
		}
		rawK, rawV, _ := strings.Cut(pair, "=")
		k, err1 := url.QueryUnescape(rawK)
		v, err2 := url.QueryUnescape(rawV)
		if err1 != nil || err2 != nil || !clean(k) || !clean(v) {
			return nil, errBadRequest
		}
		if name, isList := strings.CutSuffix(k, "[]"); isList {
			list, _ := q[name].([]any)
			q[name] = append(list, v)
			continue
		}
		q[k] = v
	}
	return normalise(q).(map[string]any), nil
}

func checkPath(r *http.Request) error {
	if !clean(r.URL.Path) {
		return errBadRequest
	}
	return nil
}

func clean(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// normalise is TrimStrings + ConvertEmptyStringsToNull, recursively.
func normalise(v any) any {
	switch t := v.(type) {
	case string:
		if s := strings.TrimSpace(t); s != "" {
			return s
		}
		return nil
	case []any:
		for i := range t {
			t[i] = normalise(t[i])
		}
	case map[string]any:
		for k := range t {
			t[k] = normalise(t[k])
		}
	}
	return v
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

// hasLoneSurrogate finds a \u escape for half a surrogate pair, which encoding/json would
// silently turn into U+FFFD. The body is already known to be valid JSON.
func hasLoneSurrogate(b []byte) bool {
	inString := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if !inString {
			inString = c == '"'
			continue
		}
		switch c {
		case '"':
			inString = false
		case '\\':
			if b[i+1] != 'u' {
				i++
				continue
			}
			u := hex4(b[i+2 : i+6])
			i += 5
			switch {
			case u >= 0xDC00 && u <= 0xDFFF:
				return true
			case u >= 0xD800 && u <= 0xDBFF:
				if i+6 >= len(b) || b[i+1] != '\\' || b[i+2] != 'u' {
					return true
				}
				if lo := hex4(b[i+3 : i+7]); lo < 0xDC00 || lo > 0xDFFF {
					return true
				}
				i += 6
			}
		}
	}
	return false
}

func hex4(b []byte) int {
	n := 0
	for _, c := range b {
		n <<= 4
		switch {
		case c >= '0' && c <= '9':
			n |= int(c - '0')
		case c >= 'a' && c <= 'f':
			n |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			n |= int(c-'A') + 10
		}
	}
	return n
}
