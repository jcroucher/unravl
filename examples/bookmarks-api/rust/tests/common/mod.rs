//! Shared test helpers: the app built as bootstrap builds it, against a fresh test database.
#![allow(dead_code)]

use std::collections::HashMap;

use app::config::Config;
use app::support::migrator;
use app::{App, AppState};
use axum::body::{Body, to_bytes};
use axum::http::{HeaderMap, Method, Request, StatusCode};
use serde_json::Value;
use tower::ServiceExt;

pub fn database_url() -> String {
    std::env::var("DATABASE_URL").unwrap_or_else(|_| "postgres://postgres:secret@127.0.0.1:5432/app_test".into())
}

/// The config tests run with: testing, debug off, the test database. A developer's `.env` and
/// environment can't change it.
pub fn test_config(extra: &[(&str, &str)]) -> Config {
    let url = database_url();
    let mut map: HashMap<&str, &str> = HashMap::from([("APP_ENV", "testing"), ("APP_DEBUG", "false"), ("DATABASE_URL", url.as_str())]);
    map.extend(extra.iter().copied());
    Config::from_map(&map)
}

pub struct TestApp {
    pub app: App,
}

/// A fresh app on a freshly migrated test database (every table dropped first).
pub async fn app() -> TestApp {
    let app = app::create(test_config(&[])).expect("app builds");
    let db = &app.state.db;
    assert!(db.dbname.ends_with("_test"), "refusing to reset database {:?}: its name must end in _test", db.dbname);
    migrator::fresh(db).await.expect("migrate:fresh");
    TestApp { app }
}

pub struct TestResponse {
    pub status: StatusCode,
    pub headers: HeaderMap,
    pub body: Vec<u8>,
}

impl TestResponse {
    pub fn json(&self) -> Value {
        serde_json::from_slice(&self.body).unwrap_or_else(|_| panic!("not JSON: {}", self.text()))
    }
    pub fn text(&self) -> String {
        String::from_utf8_lossy(&self.body).into_owned()
    }
    pub fn header(&self, name: &str) -> Option<&str> {
        self.headers.get(name).and_then(|v| v.to_str().ok())
    }
}

impl TestApp {
    pub fn state(&self) -> &AppState {
        &self.app.state
    }

    /// Sends one request in-process. `headers` are `(name, value)` pairs.
    pub async fn send(&self, method: &str, uri: &str, headers: &[(&str, &str)], body: impl Into<Body>) -> TestResponse {
        let mut req = Request::builder().method(Method::from_bytes(method.as_bytes()).unwrap()).uri(uri);
        for (k, v) in headers {
            req = req.header(*k, *v);
        }
        let res = self.app.router.clone().oneshot(req.body(body.into()).unwrap()).await.unwrap();
        let status = res.status();
        let headers = res.headers().clone();
        let body = to_bytes(res.into_body(), usize::MAX).await.unwrap().to_vec();
        TestResponse { status, headers, body }
    }

    pub async fn get(&self, uri: &str, token: Option<&str>) -> TestResponse {
        let auth = token.map(|t| format!("Bearer {t}"));
        let headers: Vec<(&str, &str)> = auth.iter().map(|a| ("authorization", a.as_str())).collect();
        self.send("GET", uri, &headers, Body::empty()).await
    }

    pub async fn post_json(&self, uri: &str, token: Option<&str>, body: &str) -> TestResponse {
        let auth = token.map(|t| format!("Bearer {t}"));
        let mut headers = vec![("content-type", "application/json")];
        headers.extend(auth.iter().map(|a| ("authorization", a.as_str())));
        self.send("POST", uri, &headers, body.to_string()).await
    }

    pub async fn delete(&self, uri: &str, token: Option<&str>) -> TestResponse {
        let auth = token.map(|t| format!("Bearer {t}"));
        let headers: Vec<(&str, &str)> = auth.iter().map(|a| ("authorization", a.as_str())).collect();
        self.send("DELETE", uri, &headers, Body::empty()).await
    }

    /// actingAs: creates a user and returns a bearer token for them.
    pub async fn token_for(&self, email: &str) -> String {
        let (out, _, code) = self.artisan(&["user:create", email, "Test User"]).await;
        assert_eq!(code, 0, "{out}");
        let (out, err, code) = self.artisan(&["token:create", email]).await;
        assert_eq!(code, 0, "{err}");
        out.lines().find_map(|l| l.strip_prefix("Token: ")).expect("token line").to_string()
    }

    /// Runs a console command in-process: (stdout, stderr, exit code).
    pub async fn artisan(&self, args: &[&str]) -> (String, String, i32) {
        artisan(self.state(), args).await
    }

    pub async fn sql(&self, sql: &str) {
        self.state().db.client().await.unwrap().batch_execute(sql).await.unwrap();
    }
}

pub async fn artisan(state: &AppState, args: &[&str]) -> (String, String, i32) {
    let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
    let (mut out, mut err) = (Vec::new(), Vec::new());
    let code = app::console::run(state, &args, &mut out, &mut err).await;
    (String::from_utf8(out).unwrap(), String::from_utf8(err).unwrap(), code)
}
