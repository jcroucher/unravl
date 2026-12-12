//! Console commands (`./app <command>`): one map from name to function.

use std::io::Write;

use serde_json::Value;

use crate::app::AppState;
use crate::models::{PersonalAccessToken, User};
use crate::support::{log, migrator};
use crate::support::validation::{Errors, Format, string};

const COMMANDS: &[(&str, &str)] = &[
    ("list", "List commands"),
    ("serve", "Serve the application (the default)"),
    ("migrate", "Run the database migrations"),
    ("migrate:fresh", "Drop all tables and re-run all migrations"),
    ("migrate:rollback", "Roll back the last batch of migrations"),
    ("user:create", "Create a user: user:create <email> <name>"),
    ("token:create", "Create an API token: token:create <email> [name]"),
];

/// Runs one command and returns its exit code. Output goes to `out`, errors to `err`.
pub async fn run(state: &AppState, args: &[String], out: &mut dyn Write, err: &mut dyn Write) -> i32 {
    let force = args.iter().any(|a| a == "--force");
    let positional: Vec<&str> = args.iter().skip(1).filter(|a| !a.starts_with("--")).map(String::as_str).collect();
    let command = args.first().map(String::as_str).unwrap_or("list");

    let result: Result<Vec<String>, String> = match command {
        "list" => Ok(COMMANDS.iter().map(|(name, about)| format!("  {name:<18} {about}")).collect()),
        "migrate" | "migrate:fresh" | "migrate:rollback" => {
            if state.config.is_production() && !force {
                let _ = writeln!(err, "Application in production. Use --force to run.");
                return 1;
            }
            match command {
                "migrate" => migrator::migrate(&state.db).await,
                "migrate:fresh" => migrator::fresh(&state.db).await,
                _ => migrator::rollback(&state.db).await,
            }
        }
        "user:create" => match positional.as_slice() {
            [email, name, ..] => create_user(state, email, name).await,
            _ => Err("Usage: ./app user:create <email> <name>".into()),
        },
        "token:create" => match positional.as_slice() {
            [email, rest @ ..] => create_token(state, email, rest.first().copied().unwrap_or("cli")).await,
            _ => Err("Usage: ./app token:create <email> [name]".into()),
        },
        other => Err(format!("Command \"{other}\" is not defined. Run ./app list.")),
    };
    match result {
        Ok(lines) => {
            for line in lines {
                let _ = writeln!(out, "{line}");
            }
            0
        }
        Err(message) => {
            let _ = writeln!(err, "{}", log::redact(&message));
            1
        }
    }
}

async fn create_user(state: &AppState, email: &str, name: &str) -> Result<Vec<String>, String> {
    let email = User::normalise_email(email);
    let mut errors = Errors::default();
    string(&mut errors, "email", Some(&Value::String(email.clone())), true, Format::Email, 255);
    string(&mut errors, "name", Some(&Value::String(name.trim().to_string())), true, Format::None, 255);
    if !errors.is_empty() {
        return Err(errors.summary());
    }
    match User::create(&state.db, &email, name.trim()).await.map_err(describe)? {
        Some(user) => Ok(vec![format!("User created: {} <{}> (id {})", user.name, user.email, user.id)]),
        None => Err("The email has already been taken.".into()),
    }
}

async fn create_token(state: &AppState, email: &str, name: &str) -> Result<Vec<String>, String> {
    let user = User::find_by_email(&state.db, email)
        .await
        .map_err(describe)?
        .ok_or_else(|| format!("No user with the email {}.", User::normalise_email(email)))?;
    let token = PersonalAccessToken::create(&state.db, &user, name).await.map_err(describe)?;
    Ok(vec![
        format!("Token created for {}.", user.email),
        format!("Token: {token}"),
        "Copy it now: it won't be shown again.".into(),
    ])
}

fn describe(e: crate::support::response::AppError) -> String {
    match e {
        crate::support::response::AppError::Internal(detail) => detail,
        other => format!("{other:?}"),
    }
}
