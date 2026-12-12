//! SQLite storage: schema, users, tokens and bookmarks.

use rand::RngCore;
use rusqlite::{params, Connection, OptionalExtension};
use serde::Serialize;
use sha2::{Digest, Sha256};
use std::path::Path;

pub type Result<T> = rusqlite::Result<T>;

const SCHEMA: &str = "
CREATE TABLE IF NOT EXISTS users (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    email       TEXT NOT NULL UNIQUE COLLATE NOCASE,
    name        TEXT NOT NULL,
    created_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tokens (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    created_at  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS bookmarks (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    url         TEXT NOT NULL,
    title       TEXT,
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS bookmarks_user_created
    ON bookmarks (user_id, created_at DESC, id DESC);
CREATE TABLE IF NOT EXISTS bookmark_tags (
    bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    position    INTEGER NOT NULL,
    PRIMARY KEY (bookmark_id, tag)
);
CREATE INDEX IF NOT EXISTS bookmark_tags_tag ON bookmark_tags (tag);
";

const DROP: &str = "
DROP TABLE IF EXISTS bookmark_tags;
DROP TABLE IF EXISTS bookmarks;
DROP TABLE IF EXISTS api_tokens;
DROP TABLE IF EXISTS users;
";

#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Bookmark {
    pub id: i64,
    pub url: String,
    pub title: Option<String>,
    pub tags: Vec<String>,
    pub created_at: String,
}

#[derive(Debug, Clone)]
pub struct User {
    pub id: i64,
    pub email: String,
    pub name: String,
}

pub struct Db {
    conn: Connection,
}

/// Current UTC time with microseconds, e.g. `2026-12-09T05:01:02.123456Z`.
pub fn now() -> String {
    chrono::Utc::now()
        .format("%Y-%m-%dT%H:%M:%S%.6fZ")
        .to_string()
}

pub fn hash_token(token: &str) -> String {
    hex::encode(Sha256::digest(token.as_bytes()))
}

impl Db {
    pub fn open(path: impl AsRef<Path>) -> Result<Self> {
        Self::configure(Connection::open(path)?)
    }

    pub fn open_in_memory() -> Result<Self> {
        Self::configure(Connection::open_in_memory()?)
    }

    fn configure(conn: Connection) -> Result<Self> {
        // The CLI (another process/container) writes to the same file while the
        // server runs, so wait on locks instead of failing with SQLITE_BUSY.
        conn.busy_timeout(std::time::Duration::from_secs(5))?;
        conn.execute_batch("PRAGMA foreign_keys = ON;")?;
        Ok(Self { conn })
    }

    pub fn migrate(&self) -> Result<()> {
        self.conn.execute_batch(SCHEMA)
    }

    pub fn migrate_fresh(&self) -> Result<()> {
        self.conn.execute_batch(DROP)?;
        self.migrate()
    }

    pub fn create_user(&self, email: &str, name: &str) -> Result<User> {
        self.conn.execute(
            "INSERT INTO users (email, name, created_at) VALUES (?1, ?2, ?3)",
            params![email, name, now()],
        )?;
        Ok(User {
            id: self.conn.last_insert_rowid(),
            email: email.to_string(),
            name: name.to_string(),
        })
    }

    pub fn find_user_by_email(&self, email: &str) -> Result<Option<User>> {
        self.conn
            .query_row(
                "SELECT id, email, name FROM users WHERE email = ?1",
                [email],
                |r| {
                    Ok(User {
                        id: r.get(0)?,
                        email: r.get(1)?,
                        name: r.get(2)?,
                    })
                },
            )
            .optional()
    }

    /// Creates a new token for the user and returns the plain-text value.
    /// Only a SHA-256 hash is stored, so the token can't be recovered later.
    pub fn create_token(&self, user_id: i64) -> Result<String> {
        let mut bytes = [0u8; 32];
        rand::thread_rng().fill_bytes(&mut bytes);
        let token = hex::encode(bytes);
        self.conn.execute(
            "INSERT INTO api_tokens (user_id, token_hash, created_at) VALUES (?1, ?2, ?3)",
            params![user_id, hash_token(&token), now()],
        )?;
        Ok(token)
    }

    pub fn user_id_for_token(&self, token: &str) -> Result<Option<i64>> {
        self.conn
            .query_row(
                "SELECT user_id FROM api_tokens WHERE token_hash = ?1",
                [hash_token(token)],
                |r| r.get(0),
            )
            .optional()
    }

    pub fn list_bookmarks(&self, user_id: i64, tag: Option<&str>) -> Result<Vec<Bookmark>> {
        let mut stmt = self.conn.prepare_cached(
            "SELECT b.id, b.url, b.title, b.created_at,
                    (SELECT json_group_array(tag) FROM
                        (SELECT tag FROM bookmark_tags WHERE bookmark_id = b.id ORDER BY position))
             FROM bookmarks b
             WHERE b.user_id = ?1
               AND (?2 IS NULL OR EXISTS
                    (SELECT 1 FROM bookmark_tags t WHERE t.bookmark_id = b.id AND t.tag = ?2))
             ORDER BY b.created_at DESC, b.id DESC",
        )?;
        let rows = stmt.query_map(params![user_id, tag], |r| {
            let tags_json: String = r.get(4)?;
            Ok(Bookmark {
                id: r.get(0)?,
                url: r.get(1)?,
                title: r.get(2)?,
                created_at: r.get(3)?,
                tags: serde_json::from_str(&tags_json).unwrap_or_default(),
            })
        })?;
        rows.collect()
    }

    pub fn create_bookmark(
        &mut self,
        user_id: i64,
        url: &str,
        title: Option<&str>,
        tags: &[String],
    ) -> Result<Bookmark> {
        let created_at = now();
        let tx = self.conn.transaction()?;
        tx.execute(
            "INSERT INTO bookmarks (user_id, url, title, created_at) VALUES (?1, ?2, ?3, ?4)",
            params![user_id, url, title, created_at],
        )?;
        let id = tx.last_insert_rowid();
        {
            let mut stmt = tx.prepare_cached(
                "INSERT INTO bookmark_tags (bookmark_id, tag, position) VALUES (?1, ?2, ?3)",
            )?;
            for (i, tag) in tags.iter().enumerate() {
                stmt.execute(params![id, tag, i as i64])?;
            }
        }
        tx.commit()?;
        Ok(Bookmark {
            id,
            url: url.to_string(),
            title: title.map(str::to_string),
            tags: tags.to_vec(),
            created_at,
        })
    }

    /// Deletes a bookmark only if it belongs to the user. Returns whether a row was deleted.
    pub fn delete_bookmark(&self, user_id: i64, id: i64) -> Result<bool> {
        let n = self.conn.execute(
            "DELETE FROM bookmarks WHERE id = ?1 AND user_id = ?2",
            params![id, user_id],
        )?;
        Ok(n > 0)
    }
}
