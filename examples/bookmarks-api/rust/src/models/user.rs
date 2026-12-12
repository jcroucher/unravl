use crate::support::db::Db;
use crate::support::response::AppError;

#[derive(Clone, Debug)]
pub struct User {
    pub id: i64,
    pub name: String,
    pub email: String,
}

impl User {
    /// Emails are stored trimmed and lowercased, and looked up the same way.
    pub fn normalise_email(email: &str) -> String {
        email.trim().to_lowercase()
    }

    /// `None` when the email is already taken.
    pub async fn create(db: &Db, email: &str, name: &str) -> Result<Option<User>, AppError> {
        let client = db.client().await?;
        let row = client
            .query_opt(
                "INSERT INTO users (name, email, created_at, updated_at)
                 VALUES ($1, $2, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC')
                 ON CONFLICT (email) DO NOTHING
                 RETURNING id, name, email",
                &[&name, &Self::normalise_email(email)],
            )
            .await?;
        Ok(row.map(|r| User { id: r.get(0), name: r.get(1), email: r.get(2) }))
    }

    pub async fn find_by_email(db: &Db, email: &str) -> Result<Option<User>, AppError> {
        let client = db.client().await?;
        let row = client
            .query_opt("SELECT id, name, email FROM users WHERE email = $1", &[&Self::normalise_email(email)])
            .await?;
        Ok(row.map(|r| User { id: r.get(0), name: r.get(1), email: r.get(2) }))
    }

    pub async fn find(db: &Db, id: i64) -> Result<Option<User>, AppError> {
        let client = db.client().await?;
        let row = client.query_opt("SELECT id, name, email FROM users WHERE id = $1", &[&id]).await?;
        Ok(row.map(|r| User { id: r.get(0), name: r.get(1), email: r.get(2) }))
    }
}
