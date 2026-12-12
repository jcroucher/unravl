// Package mail sends messages through the transport MAIL_DSN chooses: smtp://, file (.eml files
// in storage/mail, local only), log (a masked summary on stderr) or array (kept in memory, tests).
package mail

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/support"
)

// Message is what a mailable builds.
type Message struct {
	Type    string // the mailable's name, for the log summary
	To      mail.Address
	Subject string
	Text    string
}

type Mailer struct {
	transport string // smtp, file, log, array
	from      mail.Address
	smtpURL   *url.URL
	dir       string
	log       *log.Logger
	now       func() time.Time

	mu   sync.Mutex
	Sent []Message // the array transport's outbox
}

// New picks the transport: MAIL_DSN, else files locally and the log in production. Files are
// never written in production.
func New(dsn, from string, production bool, logger *log.Logger, now func() time.Time) (*Mailer, error) {
	m := &Mailer{dir: filepath.Join("storage", "mail"), log: logger, now: now}
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("MAIL_FROM is not a valid address")
	}
	m.from = *addr
	switch {
	case dsn == "":
		m.transport = map[bool]string{true: "log", false: "file"}[production]
	case dsn == "file" && production:
		m.transport = "log"
	case dsn == "file" || dsn == "log" || dsn == "array":
		m.transport = dsn
	case strings.HasPrefix(dsn, "smtp://"):
		u, err := url.Parse(dsn)
		if err != nil || u.Hostname() == "" {
			return nil, fmt.Errorf("MAIL_DSN is not a valid smtp:// URL")
		}
		m.transport, m.smtpURL = "smtp", u
	default:
		return nil, fmt.Errorf("MAIL_DSN must be smtp://..., file, log or array")
	}
	return m, nil
}

// Send delivers msg through the transport.
func (m *Mailer) Send(msg Message) error {
	switch m.transport {
	case "array":
		m.mu.Lock()
		m.Sent = append(m.Sent, msg)
		m.mu.Unlock()
		return nil
	case "log":
		m.log.Printf("mail sent: %s to %s", msg.Type, Mask(msg.To.Address))
		return nil
	}
	raw, err := m.build(msg)
	if err != nil {
		return err
	}
	if m.transport == "file" {
		if err := os.MkdirAll(m.dir, 0o755); err != nil {
			return err
		}
		name := fmt.Sprintf("%s-%s-%s.eml", m.now().UTC().Format("20060102-150405"), msg.Type, support.RandomHex(4))
		return os.WriteFile(filepath.Join(m.dir, name), raw, 0o644)
	}
	return m.sendSMTP(msg.To.Address, raw)
}

// build writes the message as RFC 5322 text. Header values go through the standard library's
// encoders, with line breaks removed first; the body is quoted-printable UTF-8.
func (m *Mailer) build(msg Message) ([]byte, error) {
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	to := mail.Address{Name: oneLine(msg.To.Name), Address: msg.To.Address}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", m.from.String())
	fmt.Fprintf(&b, "To: %s\r\n", to.String())
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", oneLine(msg.Subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", m.now().UTC().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", support.RandomHex(16), domainOf(m.from.Address))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(msg.Text, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// sendSMTP sends over SMTP with timeouts, STARTTLS when the server offers it, and AUTH PLAIN
// only over TLS (net/smtp's PlainAuth refuses otherwise, except to localhost).
func (m *Mailer) sendSMTP(to string, raw []byte) error {
	host, port := m.smtpURL.Hostname(), m.smtpURL.Port()
	if port == "" {
		port = "587"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 10*time.Second)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if u := m.smtpURL.User; u != nil && u.Username() != "" {
		pass, _ := u.Password()
		if err := c.Auth(smtp.PlainAuth("", u.Username(), pass, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func domainOf(addr string) string {
	if _, d, ok := strings.Cut(addr, "@"); ok {
		return d
	}
	return "localhost"
}

// Mask shows an address as a***@example.com, for logs.
func Mask(addr string) string {
	local, domain, ok := strings.Cut(addr, "@")
	if !ok || local == "" {
		return "***"
	}
	r := []rune(local)
	return string(r[0]) + "***@" + domain
}
