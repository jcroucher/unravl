//! 413 for bodies over 2 MiB, after routing and before auth. The body is read here (up to the
//! cap) and handed on, so a chunked upload is limited too.

use axum::body::{Body, to_bytes};
use axum::extract::Request;
use axum::http::header;
use axum::middleware::Next;
use axum::response::{IntoResponse, Response};

use crate::support::response::AppError;

pub const MAX_BODY: usize = 2 * 1024 * 1024;

pub async fn handle(req: Request, next: Next) -> Response {
    let declared = req
        .headers()
        .get(header::CONTENT_LENGTH)
        .and_then(|v| v.to_str().ok())
        .and_then(|v| v.trim().parse::<u64>().ok());
    if declared.is_some_and(|n| n > MAX_BODY as u64) {
        return AppError::too_large().into_response();
    }
    let (parts, body) = req.into_parts();
    match to_bytes(body, MAX_BODY).await {
        Ok(bytes) => next.run(Request::from_parts(parts, Body::from(bytes))).await,
        Err(_) => AppError::too_large().into_response(),
    }
}
