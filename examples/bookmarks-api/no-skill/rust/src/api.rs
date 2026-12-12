//! HTTP layer: routing, bearer-token auth, validation and JSON responses.

use crate::db::{Bookmark, Db};
use axum::{
    body::Bytes,
    extract::{FromRequestParts, Path, Query, State},
    http::{header, request::Parts, StatusCode},
    response::{IntoResponse, Response},
    routing::{delete, get},
    Json, Router,
};
use serde::Deserialize;
use serde_json::{json, Map, Value};
use std::collections::BTreeMap;
use std::sync::{Arc, Mutex};

pub const MAX_URL_LEN: usize = 2048;
pub const MAX_TITLE_LEN: usize = 255;
pub const MAX_TAG_LEN: usize = 50;
pub const MAX_TAGS: usize = 20;

#[derive(Clone)]
pub struct AppState {
    db: Arc<Mutex<Db>>,
}

impl AppState {
    pub fn new(db: Db) -> Self {
        Self {
            db: Arc::new(Mutex::new(db)),
        }
    }

    fn db(&self) -> std::sync::MutexGuard<'_, Db> {
        // A panic while holding the lock can't leave SQLite inconsistent, so recover.
        self.db.lock().unwrap_or_else(|e| e.into_inner())
    }
}

pub fn router(state: AppState) -> Router {
    Router::new()
        .route("/api/bookmarks", get(list).post(create))
        .route("/api/bookmarks/:id", delete(destroy))
        .fallback(|| async { ApiError::NotFound("Not found.") })
        .with_state(state)
}

// ---------------------------------------------------------------------------
// Errors

#[derive(Debug)]
pub enum ApiError {
    Unauthenticated,
    NotFound(&'static str),
    BadRequest(&'static str),
    Validation(BTreeMap<String, Vec<String>>),
    Internal,
}

impl From<rusqlite::Error> for ApiError {
    fn from(e: rusqlite::Error) -> Self {
        eprintln!("database error: {e}");
        ApiError::Internal
    }
}

impl IntoResponse for ApiError {
    fn into_response(self) -> Response {
        let (status, body) = match self {
            ApiError::Unauthenticated => {
                (StatusCode::UNAUTHORIZED, json!({"message": "Unauthenticated."}))
            }
            ApiError::NotFound(msg) => (StatusCode::NOT_FOUND, json!({"message": msg})),
            ApiError::BadRequest(msg) => (StatusCode::BAD_REQUEST, json!({"message": msg})),
            ApiError::Internal => (
                StatusCode::INTERNAL_SERVER_ERROR,
                json!({"message": "Server error."}),
            ),
            ApiError::Validation(errors) => {
                let total: usize = errors.values().map(Vec::len).sum();
                let first = errors
                    .values()
                    .flatten()
                    .next()
                    .cloned()
                    .unwrap_or_else(|| "The given data was invalid.".into());
                let message = match total {
                    0 | 1 => first,
                    2 => format!("{first} (and 1 more error)"),
                    n => format!("{first} (and {} more errors)", n - 1),
                };
                (
                    StatusCode::UNPROCESSABLE_ENTITY,
                    json!({"message": message, "errors": errors}),
                )
            }
        };
        let mut res = (status, Json(body)).into_response();
        if status == StatusCode::UNAUTHORIZED {
            res.headers_mut()
                .insert(header::WWW_AUTHENTICATE, "Bearer".parse().unwrap());
        }
        res
    }
}

// ---------------------------------------------------------------------------
// Auth

/// The authenticated user's id, resolved from `Authorization: Bearer <token>`.
pub struct AuthUser(pub i64);

#[axum::async_trait]
impl FromRequestParts<AppState> for AuthUser {
    type Rejection = ApiError;

    async fn from_request_parts(parts: &mut Parts, state: &AppState) -> Result<Self, ApiError> {
        let header = parts
            .headers
            .get(header::AUTHORIZATION)
            .and_then(|v| v.to_str().ok())
            .ok_or(ApiError::Unauthenticated)?;
        let (scheme, token) = header.trim().split_once(' ').ok_or(ApiError::Unauthenticated)?;
        let token = token.trim();
        if !scheme.eq_ignore_ascii_case("bearer") || token.is_empty() {
            return Err(ApiError::Unauthenticated);
        }
        state
            .db()
            .user_id_for_token(token)?
            .map(AuthUser)
            .ok_or(ApiError::Unauthenticated)
    }
}

// ---------------------------------------------------------------------------
// Handlers

#[derive(Deserialize)]
struct ListQuery {
    tag: Option<String>,
}

async fn list(
    State(state): State<AppState>,
    AuthUser(user_id): AuthUser,
    Query(q): Query<ListQuery>,
) -> Result<Json<Value>, ApiError> {
    let tag = q.tag.as_deref().map(str::trim).filter(|t| !t.is_empty());
    let bookmarks = state.db().list_bookmarks(user_id, tag)?;
    Ok(Json(json!({ "data": bookmarks })))
}

async fn create(
    State(state): State<AppState>,
    AuthUser(user_id): AuthUser,
    body: Bytes,
) -> Result<(StatusCode, Json<Value>), ApiError> {
    let input = parse_body(&body)?;
    let new = validate(&input)?;
    let bookmark: Bookmark =
        state
            .db()
            .create_bookmark(user_id, &new.url, new.title.as_deref(), &new.tags)?;
    Ok((StatusCode::CREATED, Json(json!({ "data": bookmark }))))
}

async fn destroy(
    State(state): State<AppState>,
    AuthUser(user_id): AuthUser,
    Path(id): Path<String>,
) -> Result<StatusCode, ApiError> {
    // Someone else's bookmark gets the same 404 as a missing one, so ids
    // belonging to other users can't be probed.
    let not_found = || ApiError::NotFound("Bookmark not found.");
    let id: i64 = id.parse().map_err(|_| not_found())?;
    if state.db().delete_bookmark(user_id, id)? {
        Ok(StatusCode::NO_CONTENT)
    } else {
        Err(not_found())
    }
}

// ---------------------------------------------------------------------------
// Validation

fn parse_body(body: &[u8]) -> Result<Map<String, Value>, ApiError> {
    if body.iter().all(u8::is_ascii_whitespace) {
        return Ok(Map::new());
    }
    match serde_json::from_slice::<Value>(body) {
        Ok(Value::Object(map)) => Ok(map),
        Ok(_) => Err(ApiError::BadRequest("The request body must be a JSON object.")),
        Err(_) => Err(ApiError::BadRequest("The request body is not valid JSON.")),
    }
}

#[derive(Debug, PartialEq)]
pub struct NewBookmark {
    pub url: String,
    pub title: Option<String>,
    pub tags: Vec<String>,
}

pub fn validate(input: &Map<String, Value>) -> Result<NewBookmark, ApiError> {
    let mut errors: BTreeMap<String, Vec<String>> = BTreeMap::new();

    let url = match input.get("url") {
        None | Some(Value::Null) => {
            errors.entry("url".into()).or_default().push("The url field is required.".into());
            None
        }
        Some(Value::String(s)) if s.trim().is_empty() => {
            errors.entry("url".into()).or_default().push("The url field is required.".into());
            None
        }
        Some(Value::String(s)) => {
            let s = s.trim();
            if s.len() > MAX_URL_LEN {
                errors.entry("url".into()).or_default().push(format!(
                    "The url field must not be greater than {MAX_URL_LEN} characters."
                ));
                None
            } else if !is_valid_url(s) {
                errors
                    .entry("url".into())
                    .or_default()
                    .push("The url field must be a valid http or https URL.".into());
                None
            } else {
                Some(s.to_string())
            }
        }
        Some(_) => {
            errors.entry("url".into()).or_default().push("The url field must be a string.".into());
            None
        }
    };

    let title = match input.get("title") {
        None | Some(Value::Null) => None,
        Some(Value::String(s)) => {
            let s = s.trim();
            if s.chars().count() > MAX_TITLE_LEN {
                errors.entry("title".into()).or_default().push(format!(
                    "The title field must not be greater than {MAX_TITLE_LEN} characters."
                ));
                None
            } else if s.is_empty() {
                None
            } else {
                Some(s.to_string())
            }
        }
        Some(_) => {
            errors.entry("title".into()).or_default().push("The title field must be a string.".into());
            None
        }
    };

    let mut tags: Vec<String> = Vec::new();
    match input.get("tags") {
        None | Some(Value::Null) => {}
        Some(Value::Array(items)) => {
            if items.len() > MAX_TAGS {
                errors.entry("tags".into()).or_default().push(format!(
                    "The tags field must not have more than {MAX_TAGS} items."
                ));
            }
            for (i, item) in items.iter().enumerate() {
                let key = format!("tags.{i}");
                match item {
                    Value::String(s) => {
                        let s = s.trim();
                        if s.is_empty() {
                            errors.entry(key.clone()).or_default().push(format!(
                                "The {key} field must not be empty."
                            ));
                        } else if s.chars().count() > MAX_TAG_LEN {
                            errors.entry(key.clone()).or_default().push(format!(
                                "The {key} field must not be greater than {MAX_TAG_LEN} characters."
                            ));
                        } else if !tags.iter().any(|t| t == s) {
                            tags.push(s.to_string());
                        }
                    }
                    _ => errors
                        .entry(key.clone())
                        .or_default()
                        .push(format!("The {key} field must be a string.")),
                }
            }
        }
        Some(_) => errors
            .entry("tags".into())
            .or_default()
            .push("The tags field must be a list of strings.".into()),
    }

    match (url, errors.is_empty()) {
        (Some(url), true) => Ok(NewBookmark { url, title, tags }),
        _ => Err(ApiError::Validation(errors)),
    }
}

fn is_valid_url(s: &str) -> bool {
    match url::Url::parse(s) {
        Ok(u) => matches!(u.scheme(), "http" | "https") && u.host_str().is_some_and(|h| !h.is_empty()),
        Err(_) => false,
    }
}
