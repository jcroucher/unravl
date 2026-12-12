use axum::body::Bytes;
use axum::extract::{Path, State};
use axum::http::{HeaderMap, StatusCode, Uri};
use axum::response::{IntoResponse, Response};
use axum::Extension;

use crate::app::AppState;
use crate::http::middleware::kernel::parse_id;
use crate::models::{Bookmark, User};
use crate::support::input;
use crate::support::response::{AppError, Data, json};
use crate::support::validation::{Errors, Format, string, string_list};

/// GET /api/bookmarks[?tag=]: the user's bookmarks, newest first.
pub async fn index(State(state): State<AppState>, Extension(user): Extension<User>, uri: Uri) -> Result<Response, AppError> {
    let query = input::query(uri.query())?;
    let mut errors = Errors::default();
    let tag = string(&mut errors, "tag", query.get("tag"), false, Format::None, 50);
    errors.check()?;
    let bookmarks = Bookmark::for_user(&state.db, user.id, tag.as_deref()).await?;
    Ok(json(StatusCode::OK, &Data { data: bookmarks }))
}

/// POST /api/bookmarks: url required, title optional, tags a list of short strings.
pub async fn store(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
    headers: HeaderMap,
    body: Bytes,
) -> Result<Response, AppError> {
    let input = input::json_body(&headers, &body)?;
    let mut errors = Errors::default();
    let url = string(&mut errors, "url", input.get("url"), true, Format::Url, 2048);
    let title = string(&mut errors, "title", input.get("title"), false, Format::None, 255);
    let tags = string_list(&mut errors, "tags", input.get("tags"), 20, 50);
    errors.check()?;
    let url = url.ok_or_else(|| AppError::Internal("validated url missing".into()))?;
    let bookmark = Bookmark::create(&state.db, user.id, &url, title.as_deref(), &tags).await?;
    Ok(json(StatusCode::CREATED, &Data { data: bookmark }))
}

/// DELETE /api/bookmarks/{id}: 204, or 404 when missing or someone else's.
pub async fn destroy(
    State(state): State<AppState>,
    Extension(user): Extension<User>,
    Path(id): Path<String>,
) -> Result<Response, AppError> {
    let id = parse_id(&id).ok_or_else(AppError::not_found)?;
    if !Bookmark::delete_for_user(&state.db, id, user.id).await? {
        return Err(AppError::not_found());
    }
    Ok(StatusCode::NO_CONTENT.into_response())
}
