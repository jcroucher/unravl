use axum::extract::Request;
use axum::middleware::Next;
use axum::response::{IntoResponse, Response};

/// Rejects a malformed query string (400) on every authenticated route, after auth.
pub async fn check(req: Request, next: Next) -> Response {
    match crate::support::input::query(req.uri().query()) {
        Ok(_) => next.run(req).await,
        Err(e) => e.into_response(),
    }
}
