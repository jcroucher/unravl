//! Logging to stderr (Docker and Laravel Cloud collect it), with credentials removed.

/// Log an error line. Anything shaped like `scheme://user:password@` is redacted first.
pub fn error(env: &str, message: &str) {
    eprintln!("{env}.ERROR: {}", redact(message));
}

pub fn info(message: &str) {
    eprintln!("{}", redact(message));
}

/// Replace the user-info part of every URL (`postgres://user:pass@host`) with `[redacted]`.
/// Errs towards redacting too much: everything up to the last `@` of the word goes.
pub fn redact(text: &str) -> String {
    let mut out = String::with_capacity(text.len());
    let mut rest = text;
    while let Some(i) = rest.find("://") {
        let (head, tail) = rest.split_at(i + 3);
        out.push_str(head);
        let end = tail
            .find(|c: char| c.is_whitespace() || matches!(c, '"' | '\'' | '`'))
            .unwrap_or(tail.len());
        match tail[..end].rfind('@') {
            Some(at) => {
                out.push_str("[redacted]");
                rest = &tail[at..];
            }
            None => rest = tail,
        }
    }
    out.push_str(rest);
    out
}

/// An error with its sources, one line ("db error: ERROR: ..."), not yet redacted.
pub fn describe(error: &dyn std::error::Error) -> String {
    let mut text = error.to_string();
    let mut source = error.source();
    while let Some(e) = source {
        let s = e.to_string();
        if !text.contains(&s) {
            text.push_str(": ");
            text.push_str(&s);
        }
        source = e.source();
    }
    text
}
