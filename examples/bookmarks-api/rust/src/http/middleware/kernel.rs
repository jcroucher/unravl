//! Global middleware, run before routing: malformed paths, trailing slashes, the `{id}` digits
//! rule, panics and the request deadline, security headers, and JSON-or-HTML error rendering.

use std::time::Duration;

use axum::extract::{Request, State};
use axum::http::{Uri, header};
use axum::middleware::Next;
use axum::response::{IntoResponse, Response};

use crate::app::AppState;
use crate::routes::api::ID_ROUTES;
use crate::support::input::decode;
use crate::support::log;
use crate::support::response::{
    AppError, ErrorMessage, InternalDetail, error_response, expects_json, html_error, set_security_headers,
};

/// A request never takes longer than this, even when the database stops answering.
const DEADLINE: Duration = Duration::from_secs(25);

pub async fn handle(State(state): State<AppState>, mut req: Request, next: Next) -> Response {
    let wants_json = expects_json(req.uri().path(), req.headers());
    let mut response = match prepare(&mut req) {
        Err(e) => e.into_response(),
        Ok(()) => match tokio::time::timeout(DEADLINE, tokio::spawn(next.run(req))).await {
            Ok(Ok(response)) => response,
            Ok(Err(panic)) => AppError::Internal(format!("Handler panicked: {panic}")).into_response(),
            Err(_) => AppError::Internal(format!("Request took longer than {}s", DEADLINE.as_secs())).into_response(),
        },
    };

    if let Some(InternalDetail(detail)) = response.extensions_mut().remove::<InternalDetail>() {
        log::error(&state.config.env, &detail);
        if state.config.debug {
            response = error_response(response.status(), &log::redact(&detail));
        }
    }
    if !wants_json {
        if let Some(ErrorMessage(message)) = response.extensions().get::<ErrorMessage>().cloned() {
            let mut html = html_error(response.status(), &message);
            for (name, value) in response.headers() {
                if name != header::CONTENT_TYPE && name != header::CONTENT_LENGTH {
                    html.headers_mut().insert(name, value.clone());
                }
            }
            response = html;
        }
    }
    set_security_headers(response.headers_mut());
    response
}

/// Rejects malformed paths (400) and ids that aren't `[0-9]+` within i64 (404), and strips
/// trailing slashes so `/api/bookmarks//` routes as `/api/bookmarks`.
fn prepare(req: &mut Request) -> Result<(), AppError> {
    let path = req.uri().path();
    if decode(path, false).is_none() {
        return Err(AppError::bad_request());
    }
    let trimmed = match path.trim_end_matches('/') {
        "" => "/",
        p => p,
    };
    if ID_ROUTES.iter().any(|route| breaks_id_rule(route, trimmed)) {
        return Err(AppError::not_found());
    }
    if trimmed != path {
        let path_and_query = match req.uri().query() {
            Some(q) => format!("{trimmed}?{q}"),
            None => trimmed.to_string(),
        };
        *req.uri_mut() = Uri::builder().path_and_query(path_and_query).build().map_err(|_| AppError::bad_request())?;
    }
    Ok(())
}

/// True when `path` has the shape of `route` but its `{id}` segment isn't a valid id.
fn breaks_id_rule(route: &str, path: &str) -> bool {
    let route: Vec<&str> = route.split('/').collect();
    let path: Vec<&str> = path.split('/').collect();
    route.len() == path.len()
        && route.iter().zip(&path).all(|(r, p)| r.starts_with('{') || r == p)
        && route.iter().zip(&path).any(|(r, p)| *r == "{id}" && parse_id(p).is_none())
}

/// ASCII digits only (leading zeros allowed) that fit a signed 64-bit integer.
pub fn parse_id(segment: &str) -> Option<i64> {
    if segment.is_empty() || !segment.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    segment.parse().ok()
}
