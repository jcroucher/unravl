//! Responses: `json()`, `abort()`-style errors, and the one place errors become JSON or HTML.

use axum::body::Body;
use axum::http::{HeaderMap, HeaderValue, StatusCode, header};
use axum::response::{IntoResponse, Response};
use serde::Serialize;

use crate::support::validation::Errors;

pub fn json(status: StatusCode, value: &impl Serialize) -> Response {
    match serde_json::to_vec(value) {
        Ok(body) => (status, [(header::CONTENT_TYPE, "application/json")], body).into_response(),
        Err(e) => AppError::Internal(format!("Could not encode JSON: {e}")).into_response(),
    }
}

/// `{"data": ...}`, as an API Resource wraps one record or a list.
#[derive(Serialize)]
pub struct Data<T> {
    pub data: T,
}

/// The early returns a handler or middleware can make (Laravel's `abort()` and exceptions).
#[derive(Debug)]
pub enum AppError {
    /// A known HTTP error with its message, e.g. 404 "Not Found".
    Http(StatusCode, &'static str),
    Validation(Errors),
    /// Anything unexpected: logged with this detail, answered as 500 "Server Error".
    Internal(String),
}

impl AppError {
    pub fn not_found() -> Self {
        AppError::Http(StatusCode::NOT_FOUND, "Not Found")
    }
    pub fn bad_request() -> Self {
        AppError::Http(StatusCode::BAD_REQUEST, "Bad Request")
    }
    pub fn invalid_json() -> Self {
        AppError::Http(StatusCode::BAD_REQUEST, "The request body is not valid JSON.")
    }
    pub fn unauthenticated() -> Self {
        AppError::Http(StatusCode::UNAUTHORIZED, "Unauthenticated.")
    }
    pub fn too_large() -> Self {
        AppError::Http(StatusCode::PAYLOAD_TOO_LARGE, "The POST data is too large.")
    }
}

impl From<String> for AppError {
    fn from(detail: String) -> Self {
        AppError::Internal(detail)
    }
}

impl From<tokio_postgres::Error> for AppError {
    fn from(e: tokio_postgres::Error) -> Self {
        AppError::Internal(crate::support::log::describe(&e))
    }
}

/// Marks an error response so the kernel can re-render it as HTML for a client that wants HTML.
#[derive(Clone)]
pub struct ErrorMessage(pub String);

/// The detail of a 500, for the kernel to log (and show when `APP_DEBUG` is on).
#[derive(Clone)]
pub struct InternalDetail(pub String);

#[derive(Serialize)]
struct Message<'a> {
    message: &'a str,
}

#[derive(Serialize)]
struct ValidationBody<'a> {
    message: String,
    errors: &'a Errors,
}

impl IntoResponse for AppError {
    fn into_response(self) -> Response {
        match self {
            AppError::Http(status, message) => error_response(status, message),
            AppError::Validation(errors) => {
                let body = ValidationBody { message: errors.summary(), errors: &errors };
                json(StatusCode::UNPROCESSABLE_ENTITY, &body)
            }
            AppError::Internal(detail) => {
                let mut response = error_response(StatusCode::INTERNAL_SERVER_ERROR, "Server Error");
                response.extensions_mut().insert(InternalDetail(detail));
                response
            }
        }
    }
}

/// `{"message": "..."}` with the status, marked for the kernel's content negotiation.
pub fn error_response(status: StatusCode, message: &str) -> Response {
    let mut response = json(status, &Message { message });
    response.extensions_mut().insert(ErrorMessage(message.to_string()));
    response
}

pub fn html_error(status: StatusCode, message: &str) -> Response {
    let code = status.as_u16();
    let message = escape(message);
    let body = format!(
        "<!DOCTYPE html>\n<html lang=\"en\">\n<head><meta charset=\"utf-8\"><title>{code} {message}</title></head>\n\
         <body><h1>{code}</h1><p>{message}</p></body>\n</html>\n"
    );
    (status, [(header::CONTENT_TYPE, "text/html; charset=utf-8")], Body::from(body)).into_response()
}

pub fn escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
        .replace('\'', "&#039;")
}

/// Laravel's `expectsJson()`, plus "a path under /api/ always gets JSON".
pub fn expects_json(path: &str, headers: &HeaderMap) -> bool {
    if path == "/api" || path.starts_with("/api/") {
        return true;
    }
    let accept = headers.get(header::ACCEPT).and_then(|v| v.to_str().ok()).unwrap_or("");
    let preferred = preferred_type(accept);
    if preferred.contains("/json") || preferred.contains("+json") {
        return true;
    }
    let xhr = headers
        .get("x-requested-with")
        .and_then(|v| v.to_str().ok())
        .is_some_and(|v| v == "XMLHttpRequest");
    xhr && (preferred.is_empty() || preferred == "*/*" || preferred == "*")
}

/// The media type with the highest `q` (the first one on a tie); a missing `q` is 1 and an
/// unreadable one 0. Empty when the header is missing or empty.
fn preferred_type(accept: &str) -> String {
    let mut best: Option<(f64, String)> = None;
    for item in accept.split(',') {
        let mut parts = item.split(';');
        let media = parts.next().unwrap_or("").trim().to_ascii_lowercase();
        if media.is_empty() {
            continue;
        }
        let mut q = 1.0;
        for param in parts {
            if let Some((k, v)) = param.split_once('=') {
                if k.trim().eq_ignore_ascii_case("q") {
                    q = v.trim().parse::<f64>().ok().filter(|q| q.is_finite()).unwrap_or(0.0);
                }
            }
        }
        if best.as_ref().is_none_or(|(b, _)| q > *b) {
            best = Some((q, media));
        }
    }
    best.map(|(_, media)| media).unwrap_or_default()
}

pub fn set_security_headers(headers: &mut HeaderMap) {
    headers.insert("x-content-type-options", HeaderValue::from_static("nosniff"));
    headers.insert("x-frame-options", HeaderValue::from_static("SAMEORIGIN"));
}
