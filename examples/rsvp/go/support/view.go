package support

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Views holds the parsed templates, addressed with dots ("events.index"). Each page defines
// "title" and "content" and is rendered inside layout.html. html/template escapes every value.
type Views struct{ pages map[string]*template.Template }

// Shared is what every page can read, under .S, so page data (.P) can't overwrite it.
type Shared struct {
	User   *SharedUser
	CSRF   string
	Errors map[string][]string
	Old    map[string]string
	Status string
}

type SharedUser struct{ Name, Email string }

// Error is the first message for a field, or "".
func (s Shared) Error(field string) string {
	if m := s.Errors[field]; len(m) > 0 {
		return m[0]
	}
	return ""
}

// OldValue is the input a failed form sent for field, to refill it.
func (s Shared) OldValue(field string) string { return s.Old[field] }

func LoadViews(files fs.FS) (*Views, error) {
	v := &Views{pages: map[string]*template.Template{}}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "layout.html" || !strings.HasSuffix(p, ".html") {
			return err
		}
		t, err := template.New("layout.html").ParseFS(files, "layout.html", p)
		if err != nil {
			return err
		}
		v.pages[strings.ReplaceAll(strings.TrimSuffix(p, path.Ext(p)), "/", ".")] = t
		return nil
	})
	return v, err
}

// Render writes the page with status. It renders into a buffer first, so a template error is
// a clean 500 rather than half a page.
func (v *Views) Render(w http.ResponseWriter, status int, name string, shared Shared, page any) error {
	t, ok := v.pages[name]
	if !ok {
		return fmt.Errorf("view %s not found", name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, struct {
		S Shared
		P any
	}{shared, page}); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, err := buf.WriteTo(w)
	return err
}
