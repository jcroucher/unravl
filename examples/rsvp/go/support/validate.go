package support

import (
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Validator checks string fields with Laravel's rules and messages. Each field reports every
// rule it fails, in the order the rules are called; an absent field skips all but Required, and
// a value that isn't a string gets "must be a string" and skips the rest.
type Validator struct {
	in     *Input
	Errors *Errors
}

func Validate(in *Input) *Validator { return &Validator{in: in, Errors: NewErrors()} }

// Fails reports whether any rule failed.
func (v *Validator) Fails() bool { return v.Errors.Any() }

type Field struct {
	v       *Validator
	name    string
	val     string
	present bool
	skip    bool
}

// Field starts the rules for a string field.
func (v *Validator) Field(name string) *Field {
	val, present, ok := v.in.String(name)
	f := &Field{v: v, name: name, val: val, present: present, skip: !present}
	if present && !ok {
		f.fail("The %s field must be a string.")
		f.skip = true
	}
	return f
}

func (f *Field) label() string { return strings.ReplaceAll(f.name, "_", " ") }

func (f *Field) fail(format string, args ...any) {
	f.v.Errors.Add(f.name, fmt.Sprintf(format, append([]any{f.label()}, args...)...))
}

func (f *Field) Required() *Field {
	if !f.present {
		f.fail("The %s field is required.")
	}
	return f
}

func (f *Field) Max(n int) *Field {
	if !f.skip && utf8.RuneCountInString(f.val) > n {
		f.fail("The %s field must not be greater than %d characters.", n)
	}
	return f
}

func (f *Field) Min(n int) *Field {
	if !f.skip && utf8.RuneCountInString(f.val) < n {
		f.fail("The %s field must be at least %d characters.", n)
	}
	return f
}

// MaxBytes guards bcrypt, which only uses the first 72 bytes. Laravel has no such rule; the
// wording follows its "max" message.
func (f *Field) MaxBytes(n int) *Field {
	if !f.skip && len(f.val) > n {
		f.fail("The %s field must not be greater than %d bytes.", n)
	}
	return f
}

// Email accepts a bare address (no display name) that net/mail can parse.
func (f *Field) Email() *Field {
	if f.skip {
		return f
	}
	a, err := mail.ParseAddress(f.val)
	if err != nil || a.Name != "" || a.Address != f.val || !strings.Contains(f.val, "@") {
		f.fail("The %s field must be a valid email address.")
	}
	return f
}

// Date accepts YYYY-MM-DD (what an HTML date input sends), years 1 to 9999.
func (f *Field) Date() *Field {
	if f.skip {
		return f
	}
	if t, err := time.Parse(time.DateOnly, f.val); err != nil || t.Year() < 1 {
		f.fail("The %s field must be a valid date.")
	}
	return f
}

func (f *Field) In(allowed ...string) *Field {
	if !f.skip && !slices.Contains(allowed, f.val) {
		f.v.Errors.Add(f.name, fmt.Sprintf("The selected %s is invalid.", f.label()))
	}
	return f
}

// Confirmed requires <field>_confirmation to match.
func (f *Field) Confirmed() *Field {
	if f.skip {
		return f
	}
	if c, _, ok := f.v.in.String(f.name + "_confirmation"); !ok || c != f.val {
		f.fail("The %s field confirmation does not match.")
	}
	return f
}

// Value is the field's string ("" when absent or invalid).
func (f *Field) Value() string {
	if f.skip {
		return ""
	}
	return f.val
}
