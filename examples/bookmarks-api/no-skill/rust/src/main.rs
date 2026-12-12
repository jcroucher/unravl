//! Entry point. `serve` runs the HTTP API; everything else is an admin command
//! (invoked through `./run artisan ...`).

use bookmarks::{api, db::Db};
use std::process::ExitCode;

const USAGE: &str = "Usage:
  bookmarks serve                       Run the HTTP API on $PORT (default 8000)
  bookmarks migrate                     Create the schema if missing
  bookmarks migrate:fresh [--force]     Drop all tables and recreate the schema
  bookmarks user:create <email> <name>  Create a user
  bookmarks token:create <email>        Create an API token for a user";

fn db_path() -> String {
    std::env::var("DB_PATH").unwrap_or_else(|_| "storage/database.sqlite".into())
}

fn open_db() -> Result<Db, String> {
    let path = db_path();
    if let Some(dir) = std::path::Path::new(&path).parent() {
        if !dir.as_os_str().is_empty() {
            std::fs::create_dir_all(dir).map_err(|e| format!("cannot create {dir:?}: {e}"))?;
        }
    }
    Db::open(&path).map_err(|e| format!("cannot open database {path}: {e}"))
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let args: Vec<&str> = args.iter().map(String::as_str).collect();
    match run(&args) {
        Ok(()) => ExitCode::SUCCESS,
        Err(msg) => {
            eprintln!("Error: {msg}");
            ExitCode::FAILURE
        }
    }
}

fn run(args: &[&str]) -> Result<(), String> {
    let db_err = |e: rusqlite::Error| e.to_string();
    match args {
        ["serve"] => serve(),
        ["migrate", ..] => {
            open_db()?.migrate().map_err(db_err)?;
            println!("Migrated.");
            Ok(())
        }
        ["migrate:fresh", ..] => {
            open_db()?.migrate_fresh().map_err(db_err)?;
            println!("Dropped all tables and migrated.");
            Ok(())
        }
        ["user:create", email, name @ ..] if !name.is_empty() => {
            let email = email.trim();
            let name = name.join(" ");
            let name = name.trim();
            if !looks_like_email(email) {
                return Err(format!("'{email}' is not a valid email address."));
            }
            if name.is_empty() {
                return Err("Name must not be empty.".into());
            }
            let db = open_db()?;
            db.migrate().map_err(db_err)?;
            if db.find_user_by_email(email).map_err(db_err)?.is_some() {
                return Err(format!("A user with email {email} already exists."));
            }
            let user = db.create_user(email, name).map_err(db_err)?;
            println!("User created: #{} {} <{}>", user.id, user.name, user.email);
            Ok(())
        }
        ["token:create", email] => {
            let db = open_db()?;
            db.migrate().map_err(db_err)?;
            let user = db
                .find_user_by_email(email.trim())
                .map_err(db_err)?
                .ok_or_else(|| format!("No user with email {email}."))?;
            let token = db.create_token(user.id).map_err(db_err)?;
            println!("Token: {token}");
            Ok(())
        }
        _ => Err(format!("unknown or incomplete command.\n\n{USAGE}")),
    }
}

fn looks_like_email(s: &str) -> bool {
    match s.split_once('@') {
        Some((local, domain)) => {
            !local.is_empty()
                && !domain.is_empty()
                && !domain.contains('@')
                && !s.chars().any(char::is_whitespace)
        }
        None => false,
    }
}

fn serve() -> Result<(), String> {
    let port: u16 = std::env::var("PORT")
        .ok()
        .filter(|p| !p.is_empty())
        .unwrap_or_else(|| "8000".into())
        .parse()
        .map_err(|_| "PORT must be a number".to_string())?;
    let db = open_db()?;
    db.migrate().map_err(|e| e.to_string())?;
    let app = api::router(api::AppState::new(db));

    let rt = tokio::runtime::Runtime::new().map_err(|e| e.to_string())?;
    rt.block_on(async move {
        let listener = tokio::net::TcpListener::bind(("0.0.0.0", port))
            .await
            .map_err(|e| format!("cannot bind port {port}: {e}"))?;
        println!("Listening on http://0.0.0.0:{port}");
        axum::serve(listener, app)
            .with_graceful_shutdown(shutdown_signal())
            .await
            .map_err(|e| e.to_string())
    })
}

async fn shutdown_signal() {
    let ctrl_c = async {
        let _ = tokio::signal::ctrl_c().await;
    };
    #[cfg(unix)]
    let term = async {
        if let Ok(mut s) =
            tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate())
        {
            s.recv().await;
        }
    };
    #[cfg(not(unix))]
    let term = std::future::pending::<()>();
    tokio::select! { _ = ctrl_c => {}, _ = term => {} }
}
