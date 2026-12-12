//! Sanctum-shaped API tokens: shown once as `<id>|<secret>`, stored as sha256(secret).

use sha2::{Digest, Sha256};
use subtle::ConstantTimeEq;

use crate::models::User;
use crate::support::db::Db;
use crate::support::response::AppError;

pub struct PersonalAccessToken;

impl PersonalAccessToken {
    /// Issues a token for the user and returns the plain-text `<id>|<secret>`, never stored.
    pub async fn create(db: &Db, user: &User, name: &str) -> Result<String, AppError> {
        let mut bytes = [0u8; 32];
        getrandom::fill(&mut bytes).map_err(|e| AppError::Internal(format!("No secure random source: {e}")))?;
        let secret = hex(&bytes);
        let client = db.client().await?;
        let row = client
            .query_one(
                "INSERT INTO personal_access_tokens (user_id, name, token, created_at)
                 VALUES ($1, $2, $3, now() AT TIME ZONE 'UTC') RETURNING id",
                &[&user.id, &name, &sha256_hex(&secret)],
            )
            .await?;
        let id: i64 = row.get(0);
        Ok(format!("{id}|{secret}"))
    }

    /// The user a bearer token belongs to. The token's shape is checked before any query, so a
    /// malformed token is rejected even when the database is down. Updates `last_used_at`.
    pub async fn authenticate(db: &Db, token: &str) -> Result<Option<User>, AppError> {
        let Some((id, secret)) = token.split_once('|') else { return Ok(None) };
        let id_ok = !id.is_empty() && id.bytes().all(|b| b.is_ascii_digit());
        let secret_ok = secret.len() == 64 && secret.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f'));
        let Some(id) = id.parse::<i64>().ok().filter(|_| id_ok && secret_ok) else { return Ok(None) };

        let client = db.client().await?;
        let Some(row) = client.query_opt("SELECT user_id, token FROM personal_access_tokens WHERE id = $1", &[&id]).await?
        else {
            return Ok(None);
        };
        let user_id: i64 = row.get(0);
        let stored: String = row.get(1);
        if !bool::from(sha256_hex(secret).as_bytes().ct_eq(stored.as_bytes())) {
            return Ok(None);
        }
        client
            .execute("UPDATE personal_access_tokens SET last_used_at = now() AT TIME ZONE 'UTC' WHERE id = $1", &[&id])
            .await?;
        drop(client);
        User::find(db, user_id).await
    }
}

pub fn sha256_hex(text: &str) -> String {
    hex(&Sha256::digest(text.as_bytes()))
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}
