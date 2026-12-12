//! Migrations: embedded `.sql` files (`-- up` / `-- down`), run once each in batches, under a
//! Postgres advisory lock held on one dedicated connection.

use deadpool_postgres::Object;

use crate::support::db::Db;

/// In filename order. The deployed binary carries its own schema.
pub const MIGRATIONS: &[(&str, &str)] = &[
    (
        "2026_12_10_000001_create_users_table",
        include_str!("../../database/migrations/2026_12_10_000001_create_users_table.sql"),
    ),
    (
        "2026_12_10_000002_create_personal_access_tokens_table",
        include_str!("../../database/migrations/2026_12_10_000002_create_personal_access_tokens_table.sql"),
    ),
    (
        "2026_12_10_000003_create_bookmarks_table",
        include_str!("../../database/migrations/2026_12_10_000003_create_bookmarks_table.sql"),
    ),
];

const LOCK_KEY: i64 = 0x756e_7261_766c; // "unravl"

fn section<'a>(sql: &'a str, name: &str) -> &'a str {
    let up = sql.find("-- up").map_or(0, |i| i + 5);
    let down = sql.find("-- down").unwrap_or(sql.len());
    if name == "up" { &sql[up..down] } else { sql.get(down + 7..).unwrap_or("") }
}

/// Runs every pending migration as one new batch. Returns the lines to print.
pub async fn migrate(db: &Db) -> Result<Vec<String>, String> {
    locked(db, |client| Box::pin(run_pending(client))).await
}

pub async fn rollback(db: &Db) -> Result<Vec<String>, String> {
    locked(db, |client| Box::pin(roll_back_last_batch(client))).await
}

/// Drops every table in the current schema (not the schema itself), then migrates.
pub async fn fresh(db: &Db) -> Result<Vec<String>, String> {
    locked(db, |client| Box::pin(drop_all_and_migrate(client))).await
}

type Step<'c> = std::pin::Pin<Box<dyn Future<Output = Result<Vec<String>, String>> + Send + 'c>>;

/// Holds the advisory lock on one connection for the whole run. Waiting for the lock is exempt
/// from the statement timeout; the connection's previous timeout is restored afterwards.
async fn locked(db: &Db, step: for<'c> fn(&'c mut Object) -> Step<'c>) -> Result<Vec<String>, String> {
    let mut client = db.client().await?;
    let previous: String = client.query_one("SHOW statement_timeout", &[]).await.map_err(err)?.get(0);
    client.batch_execute("SET statement_timeout = 0").await.map_err(err)?;
    client.execute("SELECT pg_advisory_lock($1)", &[&LOCK_KEY]).await.map_err(err)?;
    client
        .execute("SELECT set_config('statement_timeout', $1, false)", &[&previous])
        .await
        .map_err(err)?;
    let result = step(&mut client).await;
    let unlocked = client.execute("SELECT pg_advisory_unlock($1)", &[&LOCK_KEY]).await.map_err(err);
    let lines = result?;
    unlocked?;
    Ok(lines)
}

async fn drop_all_and_migrate(client: &mut Object) -> Result<Vec<String>, String> {
    let rows = client
        .query("SELECT tablename FROM pg_tables WHERE schemaname = current_schema()", &[])
        .await
        .map_err(err)?;
    for row in rows {
        let table: String = row.get(0);
        let quoted = format!("\"{}\"", table.replace('"', "\"\""));
        client.batch_execute(&format!("DROP TABLE IF EXISTS {quoted} CASCADE")).await.map_err(err)?;
    }
    let mut lines = vec!["Dropped all tables successfully.".to_string()];
    lines.extend(run_pending(client).await?);
    Ok(lines)
}

async fn ensure_table(client: &Object) -> Result<(), String> {
    client
        .batch_execute(
            "CREATE TABLE IF NOT EXISTS migrations (id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)",
        )
        .await
        .map_err(err)
}

async fn run_pending(client: &mut Object) -> Result<Vec<String>, String> {
    ensure_table(client).await?;
    let done: Vec<String> =
        client.query("SELECT migration FROM migrations", &[]).await.map_err(err)?.iter().map(|r| r.get(0)).collect();
    let batch: i32 =
        client.query_one("SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations", &[]).await.map_err(err)?.get(0);
    let mut lines = Vec::new();
    for (name, sql) in MIGRATIONS.iter().filter(|(name, _)| !done.iter().any(|d| d == name)) {
        let tx = client.transaction().await.map_err(err)?;
        tx.batch_execute(section(sql, "up")).await.map_err(|e| format!("{name}: {}", err(e)))?;
        tx.execute("INSERT INTO migrations (migration, batch) VALUES ($1, $2)", &[name, &batch])
            .await
            .map_err(err)?;
        tx.commit().await.map_err(err)?;
        lines.push(format!("Migrated: {name}"));
    }
    if lines.is_empty() {
        lines.push("Nothing to migrate.".into());
    }
    Ok(lines)
}

async fn roll_back_last_batch(client: &mut Object) -> Result<Vec<String>, String> {
    ensure_table(client).await?;
    let last: Vec<String> = client
        .query(
            "SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY migration DESC",
            &[],
        )
        .await
        .map_err(err)?
        .iter()
        .map(|r| r.get(0))
        .collect();
    let mut lines = Vec::new();
    for name in last {
        let sql = MIGRATIONS
            .iter()
            .find(|(n, _)| *n == name)
            .map(|(_, sql)| *sql)
            .ok_or_else(|| format!("Migration not found: {name}"))?;
        let tx = client.transaction().await.map_err(err)?;
        tx.batch_execute(section(sql, "down")).await.map_err(|e| format!("{name}: {}", err(e)))?;
        tx.execute("DELETE FROM migrations WHERE migration = $1", &[&name]).await.map_err(err)?;
        tx.commit().await.map_err(err)?;
        lines.push(format!("Rolled back: {name}"));
    }
    if lines.is_empty() {
        lines.push("Nothing to rollback.".into());
    }
    Ok(lines)
}

fn err(e: tokio_postgres::Error) -> String {
    crate::support::log::describe(&e)
}
