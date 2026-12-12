//! Bearer-token guard: resolves the user or answers 401 `Unauthenticated.`.

use axum::extract::{Request, State};
use axum::http::header;
use axum::middleware::Next;
use axum::response::{IntoResponse, Response};

use crate::app::AppState;
use crate::models::PersonalAccessToken;
use crate::support::response::AppError;

pub async fn authenticate(State(state): State<AppState>, mut req: Request, next: Next) -> Response {
    let Some(token) = bearer_token(&req) else {
        return AppError::unauthenticated().into_response();
    };
    match PersonalAccessToken::authenticate(&state.db, &token).await {
        Ok(Some(user)) => {
            req.extensions_mut().insert(user);
            next.run(req).await
        }
        Ok(None) => AppError::unauthenticated().into_response(),
        Err(e) => e.into_response(),
    }
}

/// `Authorization: Bearer <token>`: the scheme in any case, one or more spaces, then a token
/// with no space or comma in it.
fn bearer_token(req: &Request) -> Option<String> {
    let value = req.headers().get(header::AUTHORIZATION)?.to_str().ok()?.trim();
    let (scheme, token) = value.split_once(' ')?;
    let token = token.trim();
    let ok = scheme.eq_ignore_ascii_case("bearer")
        && !token.is_empty()
        && !token.contains(|c: char| c.is_whitespace() || c == ',');
    ok.then(|| token.to_string())
}
