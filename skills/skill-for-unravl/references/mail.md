# Mail

**Laravel's decision:** a mailer configured from the environment (an SMTP DSN in production),
one small class per kind of message ("mailables"), a local mailer that doesn't send (Laravel's
`log`), and a fake in tests that records what was sent. Writing each message to an `.eml` file
locally is this skill's own choice: the files open in any mail client.

## Behaviour
- `MAIL_DSN` (`smtp://user:pass@host:587`, `log`, `file` or `array`) and `MAIL_FROM` from
  config. `file` (the local default) → write each message as an `.eml` file to `storage/mail/`.
  Unset or `log` in production → log a summary to stderr: "sent", the masked recipient
  (`a***@example.com`) and the message type, never the body or names. (Laravel's `log` mailer
  writes the whole message; this skill logs less, because logs are often shared.) Never
  write files in production.
- Each message type builds a subject, text body and (optionally) HTML body. User data in HTML is
  escaped; user data in headers (subject, names) is encoded and stripped of line breaks.
- Links in mail use `APP_URL`.
- Mail triggered by a public route (no login or token) goes only to addresses the app already
  holds, and the route is throttled (`cache.md`, "Public forms").
- When mail is a side effect (a notification), a failed send is logged and the user's request
  still succeeds. When mail is the point (a password reset), the failure is shown.
- Tests select the in-memory transport through config (`MAIL_DSN=array`, like Laravel's
  `MAIL_MAILER=array`) and assert recipient, subject and body.

## Tier
Do not hand-roll SMTP conversations, MIME encoding, or header folding/encoding. Use one focused
mail library (`symfony/mailer`, `lettre`, `nodemailer`...). If the standard library has SMTP and
MIME support (Go's `net/smtp` plus `mime`, Python's `smtplib` + `email`), using it is acceptable
but still a decision to record: note how headers are encoded. Encode headers with the library's
own encoder (Go: `mime.QEncoding.Encode`, `net/mail.Address.String()`), never with your own. If
it can't fold long headers, shorten the value (a subject) to fit the line limit instead.

The file transport and the test transport are small and bespoke.

Send inline unless `queues.md` was chosen.

## Tests
- One test per message type with the in-memory transport.
- A failing transport doesn't break the request when mail is a side effect.
