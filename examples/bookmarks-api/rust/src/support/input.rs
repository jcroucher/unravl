//! Reading input: JSON bodies, query strings, and Laravel's TrimStrings + ConvertEmptyStringsToNull.

use axum::http::{HeaderMap, header};
use serde_json::{Map, Value};

use crate::support::response::AppError;

pub type Input = Map<String, Value>;

/// The JSON body as input. A body that isn't JSON (by `Content-Type`), is empty or whitespace,
/// or is JSON but not an object, is empty input. Invalid JSON and NUL characters are 400s.
pub fn json_body(headers: &HeaderMap, body: &[u8]) -> Result<Input, AppError> {
    let is_json = headers
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .is_some_and(|v| v.to_ascii_lowercase().contains("json"));
    if !is_json || body.iter().all(u8::is_ascii_whitespace) {
        return Ok(Input::new());
    }
    // serde_json rejects invalid UTF-8, raw control characters and lone surrogates.
    let value: Value = serde_json::from_slice(body).map_err(|_| AppError::invalid_json())?;
    if contains_nul(&value) {
        return Err(AppError::bad_request());
    }
    match normalise(value) {
        Value::Object(map) => Ok(map),
        _ => Ok(Input::new()),
    }
}

fn contains_nul(value: &Value) -> bool {
    match value {
        Value::String(s) => s.contains('\0'),
        Value::Array(items) => items.iter().any(contains_nul),
        Value::Object(map) => map.iter().any(|(k, v)| k.contains('\0') || contains_nul(v)),
        _ => false,
    }
}

/// Trim every string, then turn empty strings into null, at any depth.
fn normalise(value: Value) -> Value {
    match value {
        Value::String(s) => match s.trim() {
            "" => Value::Null,
            t => Value::String(t.to_string()),
        },
        Value::Array(items) => Value::Array(items.into_iter().map(normalise).collect()),
        Value::Object(map) => Value::Object(map.into_iter().map(|(k, v)| (k, normalise(v))).collect()),
        other => other,
    }
}

/// Parse a query string: only `&` separates, `+` is a space, the last repeat wins, `name[]=x`
/// makes a list, values are trimmed and an empty value is absent. Malformed → `Err` (a 400).
pub fn query(raw: Option<&str>) -> Result<Input, AppError> {
    let mut input = Input::new();
    for pair in raw.unwrap_or("").split('&').filter(|p| !p.is_empty()) {
        let (key, value) = pair.split_once('=').unwrap_or((pair, ""));
        let key = decode(key, true).ok_or_else(AppError::bad_request)?;
        let value = decode(value, true).ok_or_else(AppError::bad_request)?;
        let value = normalise(Value::String(value));
        match key.strip_suffix("[]") {
            Some(name) => match input.get_mut(name) {
                Some(Value::Array(items)) => items.push(value),
                _ => {
                    input.insert(name.to_string(), Value::Array(vec![value]));
                }
            },
            None if value.is_null() => {
                input.remove(&key);
            }
            None => {
                input.insert(key, value);
            }
        }
    }
    Ok(input)
}

/// Strict percent-decoding: a bad `%` escape, invalid UTF-8 or a NUL character is `None`.
pub fn decode(text: &str, plus_is_space: bool) -> Option<String> {
    let bytes = text.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut i = 0;
    while i < bytes.len() {
        match bytes[i] {
            b'%' => {
                let hex = bytes.get(i + 1..i + 3)?;
                let hex = std::str::from_utf8(hex).ok()?;
                out.push(u8::from_str_radix(hex, 16).ok().filter(|_| hex.bytes().all(|b| b.is_ascii_hexdigit()))?);
                i += 3;
            }
            b'+' if plus_is_space => {
                out.push(b' ');
                i += 1;
            }
            b => {
                out.push(b);
                i += 1;
            }
        }
    }
    String::from_utf8(out).ok().filter(|s| !s.contains('\0'))
}
