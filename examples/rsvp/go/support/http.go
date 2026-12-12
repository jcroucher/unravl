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

// HTTPError is abort(status, message): an early return that one place turns into a response.
type HTTPError struct {
	Status  int
	Message string
	Header  http.Header
}

func (e *HTTPError) Error() string { return fmt.Sprintf("%d %s", e.Status, e.Message) }

// Abort returns an HTTPError with Laravel's message for the status unless one is given.
func Abort(status int, message ...string) error {
	m := http.StatusText(status)
	if len(message) > 0 {
		m = message[0]
	}
	return &HTTPError{Status: status, Message: m}
}

// ValidationError is a failed form: 422 JSON for JSON clients, otherwise a redirect back to
// Back with the errors and old input flashed.
type ValidationError struct {
	Errors *Errors
	Back   string
}

func (e *ValidationError) Error() string { return e.Errors.Message() }

// Errors keeps field → messages in the order fields were declared.
type Errors struct {
	fields []string
	msgs   map[string][]string
}

func NewErrors() *Errors { return &Errors{msgs: map[string][]string{}} }

func (e *Errors) Add(field, msg string) {
	if _, ok := e.msgs[field]; !ok {
		e.fields = append(e.fields, field)
	}
	e.msgs[field] = append(e.msgs[field], msg)
}

func (e *Errors) Any() bool { return len(e.fields) > 0 }

func (e *Errors) Map() map[string][]string { return e.msgs }

// Message is the first error, plus " (and N more errors)" counting every other message.
func (e *Errors) Message() string {
	if !e.Any() {
		return ""
	}
	n := -1
	for _, f := range e.fields {
		n += len(e.msgs[f])
	}
	first := e.msgs[e.fields[0]][0]
	switch {
	case n == 1:
		return first + " (and 1 more error)"
	case n > 1:
		return first + " (and " + strconv.Itoa(n) + " more errors)"
	}
	return first
}

func (e *Errors) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range e.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := marshal(f)
		v, _ := marshal(e.msgs[f])
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// marshal writes JSON with <, >, & as themselves (as Laravel Go and Rust do).
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// JSON writes v with status.
func JSON(w http.ResponseWriter, status int, v any) {
	b, err := marshal(v)
	if err != nil {
		status, b = http.StatusInternalServerError, []byte(`{"message":"Server Error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b)
}

// Redirect is Laravel's redirect(): a 302.
func Redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusFound)
}

// WantsJSON is Laravel's expectsJson(): the most preferred Accept type is JSON, or an XHR
// request that accepts anything. Paths under /api/ always get JSON.
func WantsJSON(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	best := preferredType(r.Header.Values("Accept"))
	if r.Header.Get("X-Requested-With") == "XMLHttpRequest" && (best == "" || best == "*/*") {
		return true
	}
	return strings.Contains(best, "/json") || strings.Contains(best, "+json")
}

// preferredType is the Accept type with the highest q (the first listed on a tie). A missing q
// is 1, an unreadable one 0.
func preferredType(values []string) string {
	best, bestQ := "", -1.0
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			params := strings.Split(part, ";")
			t := strings.ToLower(strings.TrimSpace(params[0]))
			if t == "" {
				continue
			}
			q := 1.0
			for _, p := range params[1:] {
				k, val, _ := strings.Cut(strings.TrimSpace(p), "=")
				if strings.TrimSpace(k) == "q" {
					f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
					if err != nil {
						f = 0
					}
					q = f
				}
			}
			if q > bestQ {
				best, bestQ = t, q
			}
		}
	}
	return best
}

// ErrorPage answers an error status in the format the request expects. The message is escaped.
func ErrorPage(w http.ResponseWriter, r *http.Request, status int, message string) {
	if WantsJSON(r) {
		JSON(w, status, map[string]string{"message": message})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	m := html.EscapeString(message)
	fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>%d %s</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem;color:#222}</style>
</head><body><h1>%d</h1><p>%s</p></body></html>
`, status, m, status, m)
}

// Handler is a controller action: it returns an error (an HTTPError, a ValidationError, or
// anything else for a 500) instead of writing one.
type Handler func(w http.ResponseWriter, r *http.Request) error

// Kernel turns a Handler's errors into responses, in one place.
type Kernel struct {
	Debug bool
	Log   *log.Logger
}

func (k *Kernel) Handle(h Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			k.Fail(w, r, err)
		}
	})
}

// Fail answers err: its own status for an HTTPError, a 422 or a redirect for a ValidationError,
// a logged 500 for anything else (details shown only in debug).
func (k *Kernel) Fail(w http.ResponseWriter, r *http.Request, err error) {
	var he *HTTPError
	var ve *ValidationError
	switch {
	case errors.As(err, &he):
		for key, vals := range he.Header {
			w.Header()[key] = vals
		}
		ErrorPage(w, r, he.Status, he.Message)
	case errors.As(err, &ve):
		if WantsJSON(r) {
			JSON(w, http.StatusUnprocessableEntity, struct {
				Message string  `json:"message"`
				Errors  *Errors `json:"errors"`
			}{ve.Errors.Message(), ve.Errors})
			return
		}
		if s := SessionFrom(r); s != nil {
			s.Flash("errors", ve.Errors.Map())
			s.Flash("old", OldInput(r))
		}
		Redirect(w, r, ve.Back)
	default:
		k.Log.Printf("ERROR %s %s: %s", r.Method, r.URL.Path, Redact(err.Error()))
		msg := "Server Error"
		if k.Debug {
			msg = Redact(err.Error())
		}
		ErrorPage(w, r, http.StatusInternalServerError, msg)
	}
}
