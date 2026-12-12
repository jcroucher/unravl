//! Every route, in one list. Middleware per route, outermost last: body size (413) → auth (401)
//! → query check (400) → the action. Unknown paths 404; wrong verbs 405 with `Allow`.
//!
//!   GET     /up                    health::up
//!   GET     /api/bookmarks         BookmarkController.index    [auth]
//!   POST    /api/bookmarks         BookmarkController.store    [auth]
//!   DELETE  /api/bookmarks/{id}    BookmarkController.destroy  [auth]

use axum::Router;
use axum::http::{StatusCode, header};
use axum::middleware::{from_fn, from_fn_with_state};
use axum::response::{IntoResponse, Response};
use axum::routing::{MethodRouter, delete, get};

use crate::app::AppState;
use crate::http::handlers::{bookmarks, health};
use crate::http::middleware::{auth, body_limit, query};
use crate::support::response::AppError;

/// Routes whose `{id}` must be ASCII digits (checked before routing, so a bad id is a 404).
pub const ID_ROUTES: &[&str] = &["/api/bookmarks/{id}"];

pub fn routes(state: AppState) -> Router {
    let authed = |methods: MethodRouter<AppState>| {
        methods
            .route_layer(from_fn(query::check))
            .route_layer(from_fn_with_state(state.clone(), auth::authenticate))
            .route_layer(from_fn(body_limit::handle))
    };
    Router::new()
        .route("/up", allow("GET, HEAD", get(health::up)))
        .route("/api/bookmarks", allow("GET, HEAD, POST", authed(get(bookmarks::index).post(bookmarks::store))))
        .route("/api/bookmarks/{id}", allow("DELETE", authed(delete(bookmarks::destroy))))
        .fallback(|| async { AppError::not_found() })
        .with_state(state)
}

/// OPTIONS answers 200 with `Allow` (no auth); any other unrouted verb is a 405 with `Allow`.
fn allow(methods: &'static str, router: MethodRouter<AppState>) -> MethodRouter<AppState> {
    router
        .options(move || async move { (StatusCode::OK, [(header::ALLOW, methods)]).into_response() })
        .fallback(move || async move { method_not_allowed(methods) })
}

fn method_not_allowed(methods: &'static str) -> Response {
    let mut response = AppError::Http(StatusCode::METHOD_NOT_ALLOWED, "Method Not Allowed").into_response();
    response.headers_mut().insert(header::ALLOW, header::HeaderValue::from_static(methods));
    response
}
