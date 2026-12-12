// Package support is the app's small bespoke core: HTTP helpers, input, validation,
// database, migrator and server.
package support

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// HTTPError is abort(status, message): an early return that becomes a response.
type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string { return e.Message }

func Abort(status int, message ...string) error {
	m := http.StatusText(status)
	if len(message) > 0 {
		m = message[0]
	}
	return &HTTPError{Status: status, Message: m}
}

// Handler is an action or middleware-wrapped action that may return an error.
type Handler func(w http.ResponseWriter, r *http.Request) error

// Errors turns returned errors into responses: abort → its status, validation → 422,
// anything else → a logged 500.
type Errors struct {
	Log   *log.Logger
	Debug bool
}

func (e Errors) Wrap(h Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			e.Render(w, r, err)
		}
	})
}

func (e Errors) Render(w http.ResponseWriter, r *http.Request, err error) {
	var he *HTTPError
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		JSON(w, http.StatusUnprocessableEntity, ve)
	case errors.As(err, &he):
		Error(w, r, he.Status, he.Message)
	default:
		e.Log.Printf("ERROR %s %s: %s", r.Method, r.URL.Path, Redact(err.Error()))
		msg := "Server Error"
		if e.Debug {
			msg = Redact(err.Error())
		}
		Error(w, r, http.StatusInternalServerError, msg)
	}
}

// JSON writes v as JSON, with <, >, & and non-ASCII written as themselves.
func JSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		status, buf = http.StatusInternalServerError, *bytes.NewBufferString(`{"message":"Server Error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// Error answers an error in the format the request expects.
func Error(w http.ResponseWriter, r *http.Request, status int, message string) {
	if WantsJSON(r) {
		JSON(w, status, map[string]string{"message": message})
		return
	}
	body := fmt.Sprintf("<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>%d %s</title></head>"+
		"<body><h1>%d</h1><p>%s</p></body></html>\n", status, html.EscapeString(message), status, html.EscapeString(message))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	w.Write([]byte(body))
}

// WantsJSON is Laravel's expectsJson(), plus every path under /api/.
func WantsJSON(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	best, any := preferredType(strings.Join(r.Header.Values("Accept"), ","))
	if strings.Contains(best, "/json") || strings.Contains(best, "+json") {
		return true
	}
	return r.Header.Get("X-Requested-With") == "XMLHttpRequest" && (any || best == "*/*")
}

// preferredType returns the Accept type with the highest q (first on a tie), and whether
// Accept was empty.
func preferredType(accept string) (string, bool) {
	best, bestQ, seen := "", -1.0, false
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		mt := strings.ToLower(strings.TrimSpace(fields[0]))
		if mt == "" {
			continue
		}
		seen = true
		q := 1.0
		for _, p := range fields[1:] {
			k, v, _ := strings.Cut(strings.TrimSpace(p), "=")
			if strings.EqualFold(strings.TrimSpace(k), "q") {
				f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				if err != nil {
					f = 0
				}
				q = f
			}
		}
		if q > bestQ {
			best, bestQ = mt, q
		}
	}
	return best, !seen
}
