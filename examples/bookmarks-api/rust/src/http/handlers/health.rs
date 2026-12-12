use axum::http::{StatusCode, header};
use axum::response::{IntoResponse, Response};

/// `GET /up`: the process is up. No auth, no database.
pub async fn up() -> Response {
    (StatusCode::OK, [(header::CONTENT_TYPE, "application/json")], r#"{"status":"up"}"#).into_response()
}
