//! Typed config, read once at startup from the environment (real variables win over `.env`).

use std::collections::HashMap;

pub const LOCAL_DATABASE_URL: &str = "postgres://postgres:secret@127.0.0.1:5432/app";

#[derive(Clone, Debug)]
pub struct Config {
    pub env: String,
    pub debug: bool,
    pub laravel_cloud: bool,
    pub host: String,
    pub port: u16,
    pub shutdown_timeout: u64,
    /// `None` only in production with no `DATABASE_URL`: bootstrap refuses to start.
    pub database_url: Option<String>,
    pub db_max_connections: usize,
    pub db_connect_timeout: u64,
    pub db_statement_timeout: u64,
}

impl Config {
    /// The process environment, then `.env` in the working directory for keys it doesn't set.
    pub fn from_env() -> Config {
        let file = crate::support::dotenv::read(".env");
        Config::from_lookup(|key| std::env::var(key).ok().or_else(|| file.get(key).cloned()))
    }

    pub fn from_map(map: &HashMap<&str, &str>) -> Config {
        Config::from_lookup(|key| map.get(key).map(|v| v.to_string()))
    }

    pub fn from_lookup(get: impl Fn(&str) -> Option<String>) -> Config {
        let get = |key: &str| get(key).filter(|v| !v.trim().is_empty());
        let env = get("APP_ENV").unwrap_or_else(|| "production".into());
        let laravel_cloud = get("LARAVEL_CLOUD").is_some_and(|v| truthy(&v));
        let port_var = get("PORT");
        let on_host = laravel_cloud || port_var.is_some();

        let mut host = if on_host { "::" } else { "127.0.0.1" }.to_string();
        let mut port = port_var.as_deref().and_then(parse_port).filter(|_| on_host).unwrap_or(8000);
        if let Some(h) = get("SERVER_HOST") {
            host = h.trim().to_string();
        }
        if let Some(p) = get("SERVER_PORT").as_deref().and_then(parse_port) {
            port = p;
        }

        let database_url = get("DATABASE_URL")
            .or_else(|| (env != "production").then(|| LOCAL_DATABASE_URL.to_string()));
        let number = |key: &str, default: u64| get(key).and_then(|v| v.trim().parse().ok()).unwrap_or(default);

        Config {
            debug: get("APP_DEBUG").is_some_and(|v| truthy(&v)),
            laravel_cloud,
            host,
            port,
            shutdown_timeout: number("SERVER_SHUTDOWN_TIMEOUT", 20),
            database_url,
            db_max_connections: number("DB_MAX_CONNECTIONS", 10).max(1) as usize,
            db_connect_timeout: number("DB_CONNECT_TIMEOUT", 5),
            db_statement_timeout: number("DB_STATEMENT_TIMEOUT", 10),
            env,
        }
    }

    pub fn is_production(&self) -> bool {
        self.env == "production"
    }
}

/// `1`, `true`, `on` or `yes`, in any case (as Laravel Go and Laravel Rust read `LARAVEL_CLOUD`).
pub fn truthy(value: &str) -> bool {
    matches!(value.trim().to_ascii_lowercase().as_str(), "1" | "true" | "on" | "yes")
}

fn parse_port(value: &str) -> Option<u16> {
    value.trim().parse::<u16>().ok().filter(|p| *p != 0)
}
