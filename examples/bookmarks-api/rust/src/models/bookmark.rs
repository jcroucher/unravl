use serde::Serialize;

use crate::support::db::Db;
use crate::support::response::AppError;

/// A bookmark as the API shows it (the resource): fields in this order.
#[derive(Debug, Serialize)]
pub struct Bookmark {
    pub id: i64,
    pub url: String,
    pub title: Option<String>,
    pub tags: Vec<String>,
    pub created_at: String,
}

const COLUMNS: &str =
    r#"id, url, title, tags::text, to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SS".000000Z"')"#;

impl Bookmark {
    fn from_row(row: &tokio_postgres::Row) -> Result<Bookmark, AppError> {
        let id: i64 = row.get(0);
        let tags: String = row.get(3);
        // The schema guarantees an array; items of another type can only come from outside.
        let tags = serde_json::from_str(&tags)
            .map_err(|e| AppError::Internal(format!("bookmarks.tags of bookmark {id} is not a list of strings: {e}")))?;
        Ok(Bookmark { id, url: row.get(1), title: row.get(2), tags, created_at: row.get(4) })
    }

    /// The user's bookmarks, newest first, optionally only those with `tag`.
    pub async fn for_user(db: &Db, user_id: i64, tag: Option<&str>) -> Result<Vec<Bookmark>, AppError> {
        let client = db.client().await?;
        let sql = format!(
            "SELECT {COLUMNS} FROM bookmarks
             WHERE user_id = $1 AND ($2::text IS NULL OR tags @> jsonb_build_array($2::text))
             ORDER BY created_at DESC, id DESC"
        );
        let rows = client.query(&sql, &[&user_id, &tag]).await?;
        rows.iter().map(Bookmark::from_row).collect()
    }

    pub async fn create(db: &Db, user_id: i64, url: &str, title: Option<&str>, tags: &[String]) -> Result<Bookmark, AppError> {
        let tags = serde_json::to_string(tags).map_err(|e| AppError::Internal(e.to_string()))?;
        let client = db.client().await?;
        let sql = format!(
            "INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at)
             VALUES ($1, $2, $3, $4::text::jsonb, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
             RETURNING {COLUMNS}"
        );
        let row = client.query_one(&sql, &[&user_id, &url, &title, &tags]).await?;
        Bookmark::from_row(&row)
    }

    /// Deletes the bookmark only if it belongs to the user. `false`: missing or someone else's.
    pub async fn delete_for_user(db: &Db, id: i64, user_id: i64) -> Result<bool, AppError> {
        let client = db.client().await?;
        let n = client.execute("DELETE FROM bookmarks WHERE id = $1 AND user_id = $2", &[&id, &user_id]).await?;
        Ok(n > 0)
    }
}
