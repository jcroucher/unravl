//! The validation rules this app uses, with Laravel's messages and ordering.

use std::net::{Ipv4Addr, Ipv6Addr};

use serde::ser::{Serialize, SerializeMap, Serializer};
use serde_json::Value;

use crate::support::response::AppError;

/// Field → messages, in the order the rules are declared (a JSON object in that order).
#[derive(Debug, Default)]
pub struct Errors(Vec<(String, Vec<String>)>);

impl Errors {
    pub fn add(&mut self, field: &str, message: String) {
        match self.0.iter_mut().find(|(f, _)| f == field) {
            Some((_, messages)) => messages.push(message),
            None => self.0.push((field.to_string(), vec![message])),
        }
    }

    pub fn is_empty(&self) -> bool {
        self.0.is_empty()
    }

    /// The first message, plus " (and N more errors)" counting every other message.
    pub fn summary(&self) -> String {
        let mut all = self.0.iter().flat_map(|(_, m)| m);
        let first = all.next().cloned().unwrap_or_default();
        match all.count() {
            0 => first,
            1 => format!("{first} (and 1 more error)"),
            n => format!("{first} (and {n} more errors)"),
        }
    }

    pub fn check(self) -> Result<(), AppError> {
        if self.is_empty() { Ok(()) } else { Err(AppError::Validation(self)) }
    }
}

impl Serialize for Errors {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        let mut map = s.serialize_map(Some(self.0.len()))?;
        for (field, messages) in &self.0 {
            map.serialize_entry(field, messages)?;
        }
        map.end()
    }
}

#[derive(Clone, Copy)]
pub enum Format {
    None,
    Url,
    Email,
}

/// Missing, null, empty string (already null after input normalisation) and `[]` are "not present".
fn present(value: Option<&Value>) -> Option<&Value> {
    match value {
        None | Some(Value::Null) => None,
        Some(Value::Array(items)) if items.is_empty() => None,
        Some(Value::String(s)) if s.is_empty() => None,
        Some(v) => Some(v),
    }
}

/// `required|string|<format>|max:n`, or `nullable|...` when not required.
/// A value of another type gets only "must be a string"; its other rules are skipped.
pub fn string(errors: &mut Errors, field: &str, value: Option<&Value>, required: bool, format: Format, max: usize) -> Option<String> {
    let Some(value) = present(value) else {
        if required {
            errors.add(field, format!("The {field} field is required."));
        }
        return None;
    };
    let Value::String(s) = value else {
        errors.add(field, format!("The {field} field must be a string."));
        return None;
    };
    let format_ok = match format {
        Format::None => true,
        Format::Url => is_url(s),
        Format::Email => is_email(s),
    };
    if !format_ok {
        let rule = if matches!(format, Format::Url) { "a valid URL" } else { "a valid email address" };
        errors.add(field, format!("The {field} field must be {rule}."));
    }
    let size_ok = s.chars().count() <= max;
    if !size_ok {
        errors.add(field, format!("The {field} field must not be greater than {max} characters."));
    }
    (format_ok && size_ok).then(|| s.clone())
}

/// `nullable|array|max:items` with each item `required|string|max:item_max`.
pub fn string_list(errors: &mut Errors, field: &str, value: Option<&Value>, max_items: usize, item_max: usize) -> Vec<String> {
    let Some(value) = present(value) else { return Vec::new() };
    let Value::Array(items) = value else {
        errors.add(field, format!("The {field} field must be an array."));
        return Vec::new();
    };
    if items.len() > max_items {
        errors.add(field, format!("The {field} field must not have more than {max_items} items."));
    }
    let mut out = Vec::new();
    for (i, item) in items.iter().enumerate() {
        if let Some(s) = string(errors, &format!("{field}.{i}"), Some(item), true, Format::None, item_max) {
            out.push(s);
        }
    }
    out
}

/// Laravel's `url:http,https` as `validation.md` pins it down.
pub fn is_url(s: &str) -> bool {
    if s.chars().any(|c| c.is_whitespace() || c.is_control()) {
        return false;
    }
    let Some(i) = s.find("://") else { return false };
    if !matches!(s[..i].to_ascii_lowercase().as_str(), "http" | "https") {
        return false;
    }
    let rest = &s[i + 3..];
    let authority = &rest[..rest.find(['/', '?', '#']).unwrap_or(rest.len())];
    let hostport = match authority.rfind('@') {
        Some(at) => {
            let userinfo = &authority[..at];
            let ok = !userinfo.is_empty()
                && userinfo.chars().all(|c| c.is_ascii_alphanumeric() || "-._~!$&'()*+,;=:%".contains(c));
            if !ok {
                return false;
            }
            &authority[at + 1..]
        }
        None => authority,
    };
    let (host_ok, port) = match hostport.strip_prefix('[') {
        Some(inner) => match inner.find(']') {
            Some(end) => (inner[..end].parse::<Ipv6Addr>().is_ok(), &inner[end + 1..]),
            None => return false,
        },
        None => {
            let (host, port) = hostport.split_at(hostport.rfind(':').unwrap_or(hostport.len()));
            (is_hostname(host) || host.parse::<Ipv4Addr>().is_ok(), port)
        }
    };
    let port_ok = port.is_empty()
        || port.strip_prefix(':').is_some_and(|p| !p.is_empty() && p.bytes().all(|b| b.is_ascii_digit()));
    host_ok && port_ok
}

/// Dot-separated labels of letters (non-ASCII included), digits and hyphens.
fn is_hostname(host: &str) -> bool {
    !host.is_empty() && host.split('.').all(|l| !l.is_empty() && l.chars().all(|c| c.is_alphanumeric() || c == '-'))
}

/// A practical address check: one `@`, a local part and a domain with no spaces.
pub fn is_email(s: &str) -> bool {
    let Some((local, domain)) = s.split_once('@') else { return false };
    !local.is_empty()
        && !domain.contains('@')
        && !s.chars().any(|c| c.is_whitespace() || c.is_control())
        && is_hostname(domain)
}
