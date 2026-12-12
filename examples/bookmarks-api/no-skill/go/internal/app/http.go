package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxBodyBytes = 64 << 10
	maxURLLen    = 2048
	maxTitleLen  = 255
	maxTags      = 20
	maxTagLen    = 50
)

type ctxKey int

const userIDKey ctxKey = 0

type Server struct {
	Store *Store
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/bookmarks", s.auth(s.listBookmarks))
	mux.Handle("POST /api/bookmarks", s.auth(s.createBookmark))
	mux.Handle("DELETE /api/bookmarks/{id}", s.auth(s.deleteBookmark))
	mux.HandleFunc("/api/bookmarks", methodNotAllowed("GET, POST"))
	mux.HandleFunc("/api/bookmarks/{id}", methodNotAllowed("DELETE"))
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "Not found.")
	})
	return logRequests(recoverPanics(mux))
}

// ---- middleware ----

func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		scheme, token, ok := strings.Cut(h, " ")
		token = strings.TrimSpace(token)
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
			unauthenticated(w)
			return
		}
		uid, err := s.Store.UserIDForToken(r.Context(), token)
		if errors.Is(err, ErrNotFound) {
			unauthenticated(w)
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userIDKey, uid)))
	})
}

func unauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "Unauthenticated.")
}

func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}

func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				writeError(w, http.StatusInternalServerError, "Server error.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Microsecond))
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"message": msg})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	writeError(w, http.StatusInternalServerError, "Server error.")
}

type fieldErrors map[string][]string

func (f fieldErrors) add(field, msg string) { f[field] = append(f[field], msg) }

func writeValidation(w http.ResponseWriter, errs fieldErrors) {
	// Message is the first error, like Laravel does.
	msg := "The given data was invalid."
	for _, k := range []string{"url", "title", "tags"} {
		if len(errs[k]) > 0 {
			msg = errs[k][0]
			break
		}
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": msg, "errors": errs})
}

// ---- handlers ----

func (s *Server) listBookmarks(w http.ResponseWriter, r *http.Request) {
	uid := r.Context().Value(userIDKey).(int64)
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	list, err := s.Store.ListBookmarks(r.Context(), uid, tag)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (s *Server) createBookmark(w http.ResponseWriter, r *http.Request) {
	uid := r.Context().Value(userIDKey).(int64)

	body, err := readBody(w, r)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body too large.")
			return
		}
		writeError(w, http.StatusBadRequest, "Request body must be a JSON object.")
		return
	}

	in, errs := validateBookmark(body)
	if len(errs) > 0 {
		writeValidation(w, errs)
		return
	}
	b, err := s.Store.CreateBookmark(r.Context(), uid, in.url, in.title, in.tags)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"data": b})
}

func (s *Server) deleteBookmark(w http.ResponseWriter, r *http.Request) {
	uid := r.Context().Value(userIDKey).(int64)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "Bookmark not found.")
		return
	}
	err = s.Store.DeleteBookmark(r.Context(), uid, id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "Bookmark not found.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readBody decodes a JSON object body into raw fields. An empty body is
// treated as an empty object so validation can report the missing url.
func readBody(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var raw bytes.Buffer
	if _, err := raw.ReadFrom(r.Body); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw.Bytes())) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw.Bytes(), &body); err != nil {
		return nil, err
	}
	if body == nil { // literal "null"
		body = map[string]json.RawMessage{}
	}
	return body, nil
}

type bookmarkInput struct {
	url   string
	title *string
	tags  []string
}

func isNull(raw json.RawMessage) bool {
	return raw == nil || string(bytes.TrimSpace(raw)) == "null"
}

func validateBookmark(body map[string]json.RawMessage) (bookmarkInput, fieldErrors) {
	var in bookmarkInput
	errs := fieldErrors{}

	// url: required, absolute http(s) URL.
	if raw, ok := body["url"]; !ok || isNull(raw) {
		errs.add("url", "The url field is required.")
	} else {
		var u string
		if err := json.Unmarshal(raw, &u); err != nil {
			errs.add("url", "The url field must be a string.")
		} else if u = strings.TrimSpace(u); u == "" {
			errs.add("url", "The url field is required.")
		} else if len(u) > maxURLLen {
			errs.add("url", "The url field must not be greater than 2048 characters.")
		} else if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			errs.add("url", "The url field must be a valid http or https URL.")
		} else {
			in.url = u
		}
	}

	// title: optional string; blank becomes null.
	if raw, ok := body["title"]; ok && !isNull(raw) {
		var t string
		if err := json.Unmarshal(raw, &t); err != nil {
			errs.add("title", "The title field must be a string.")
		} else if t = strings.TrimSpace(t); utf8.RuneCountInString(t) > maxTitleLen {
			errs.add("title", "The title field must not be greater than 255 characters.")
		} else if t != "" {
			in.title = &t
		}
	}

	// tags: optional list of short strings; trimmed, blanks rejected,
	// duplicates collapsed keeping first-seen order.
	in.tags = []string{}
	if raw, ok := body["tags"]; ok && !isNull(raw) {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			errs.add("tags", "The tags field must be a list of strings.")
		} else if len(items) > maxTags {
			errs.add("tags", "The tags field must not have more than 20 items.")
		} else {
			seen := map[string]bool{}
			for i, item := range items {
				key := "tags." + strconv.Itoa(i)
				var t string
				if err := json.Unmarshal(item, &t); err != nil {
					errs.add(key, "Each tag must be a string.")
					continue
				}
				t = strings.TrimSpace(t)
				switch {
				case t == "":
					errs.add(key, "Tags must not be empty.")
				case utf8.RuneCountInString(t) > maxTagLen:
					errs.add(key, "Tags must not be greater than 50 characters.")
				case !seen[t]:
					seen[t] = true
					in.tags = append(in.tags, t)
				}
			}
		}
	}
	return in, errs
}
