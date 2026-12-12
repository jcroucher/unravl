//! End-to-end tests of the HTTP API against an in-memory database.

use axum::{
    body::Body,
    http::{header, Method, Request, StatusCode},
    Router,
};
use bookmarks::{
    api::{router, AppState},
    db::Db,
};
use http_body_util::BodyExt;
use serde_json::{json, Value};
use tower::ServiceExt;

struct TestApp {
    app: Router,
    alice: String,
    bob: String,
}

fn setup() -> TestApp {
    let db = Db::open_in_memory().unwrap();
    db.migrate().unwrap();
    let a = db.create_user("alice@example.com", "Alice").unwrap();
    let b = db.create_user("bob@example.com", "Bob").unwrap();
    let alice = db.create_token(a.id).unwrap();
    let bob = db.create_token(b.id).unwrap();
    TestApp {
        app: router(AppState::new(db)),
        alice,
        bob,
    }
}

impl TestApp {
    async fn send(&self, method: Method, uri: &str, token: Option<&str>, body: Option<&str>) -> (StatusCode, Value) {
        let mut req = Request::builder()
            .method(method)
            .uri(uri)
            .header(header::ACCEPT, "application/json");
        if let Some(t) = token {
            req = req.header(header::AUTHORIZATION, format!("Bearer {t}"));
        }
        let req = match body {
            Some(b) => req
                .header(header::CONTENT_TYPE, "application/json")
                .body(Body::from(b.to_string())),
            None => req.body(Body::empty()),
        }
        .unwrap();
        let res = self.app.clone().oneshot(req).await.unwrap();
        let status = res.status();
        let bytes = res.into_body().collect().await.unwrap().to_bytes();
        let value = if bytes.is_empty() {
            Value::Null
        } else {
            serde_json::from_slice(&bytes).expect("response is JSON")
        };
        (status, value)
    }

    async fn post(&self, token: &str, body: Value) -> (StatusCode, Value) {
        self.send(Method::POST, "/api/bookmarks", Some(token), Some(&body.to_string()))
            .await
    }

    async fn list(&self, token: &str, query: &str) -> Vec<Value> {
        let (status, body) = self
            .send(Method::GET, &format!("/api/bookmarks{query}"), Some(token), None)
            .await;
        assert_eq!(status, StatusCode::OK, "{body}");
        body["data"].as_array().unwrap().clone()
    }
}

// --- authentication -------------------------------------------------------

#[tokio::test]
async fn requests_without_a_token_are_rejected() {
    let t = setup();
    for (method, uri) in [
        (Method::GET, "/api/bookmarks"),
        (Method::POST, "/api/bookmarks"),
        (Method::DELETE, "/api/bookmarks/1"),
    ] {
        let (status, body) = t.send(method, uri, None, Some("{}")).await;
        assert_eq!(status, StatusCode::UNAUTHORIZED);
        assert_eq!(body["message"], "Unauthenticated.");
    }
}

#[tokio::test]
async fn invalid_or_malformed_tokens_are_rejected() {
    let t = setup();
    let (status, _) = t.send(Method::GET, "/api/bookmarks", Some("nope"), None).await;
    assert_eq!(status, StatusCode::UNAUTHORIZED);

    let req = Request::builder()
        .uri("/api/bookmarks")
        .header(header::AUTHORIZATION, format!("Basic {}", t.alice))
        .body(Body::empty())
        .unwrap();
    let res = t.app.clone().oneshot(req).await.unwrap();
    assert_eq!(res.status(), StatusCode::UNAUTHORIZED);
}

// --- create ---------------------------------------------------------------

#[tokio::test]
async fn creates_a_bookmark_with_all_fields() {
    let t = setup();
    let (status, body) = t
        .post(&t.alice, json!({"url": "https://example.com", "title": "Example", "tags": ["rust", "web"]}))
        .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let b = &body["data"];
    assert!(b["id"].as_i64().unwrap() > 0);
    assert_eq!(b["url"], "https://example.com");
    assert_eq!(b["title"], "Example");
    assert_eq!(b["tags"], json!(["rust", "web"]));
    assert!(b["created_at"].as_str().unwrap().ends_with('Z'));
}

#[tokio::test]
async fn title_defaults_to_null_and_tags_to_empty_list() {
    let t = setup();
    let (status, body) = t.post(&t.alice, json!({"url": "https://example.com"})).await;
    assert_eq!(status, StatusCode::CREATED);
    assert_eq!(body["data"]["title"], Value::Null);
    assert_eq!(body["data"]["tags"], json!([]));

    let listed = t.list(&t.alice, "").await;
    assert_eq!(listed[0]["title"], Value::Null);
    assert_eq!(listed[0]["tags"], json!([]));
}

#[tokio::test]
async fn url_is_required() {
    let t = setup();
    for body in [json!({}), json!({"url": ""}), json!({"url": null}), json!({"title": "x"})] {
        let (status, res) = t.post(&t.alice, body).await;
        assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
        assert!(res["errors"]["url"].is_array(), "{res}");
    }
}

#[tokio::test]
async fn empty_body_is_a_validation_error() {
    let t = setup();
    let (status, res) = t.send(Method::POST, "/api/bookmarks", Some(&t.alice), None).await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
    assert!(res["errors"]["url"].is_array());
}

#[tokio::test]
async fn rejects_invalid_urls() {
    let t = setup();
    for url in [json!("not a url"), json!("ftp://example.com"), json!("javascript:alert(1)"), json!(42)] {
        let (status, res) = t.post(&t.alice, json!({"url": url})).await;
        assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY, "{url}");
        assert!(res["errors"]["url"].is_array());
    }
    let long = format!("https://example.com/{}", "a".repeat(2100));
    let (status, _) = t.post(&t.alice, json!({"url": long})).await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
}

#[tokio::test]
async fn rejects_invalid_titles() {
    let t = setup();
    let (status, res) = t.post(&t.alice, json!({"url": "https://a.com", "title": 5})).await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
    assert!(res["errors"]["title"].is_array());

    let (status, _) = t
        .post(&t.alice, json!({"url": "https://a.com", "title": "x".repeat(256)}))
        .await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY);
}

#[tokio::test]
async fn rejects_invalid_tags() {
    let t = setup();
    let cases = [
        (json!("rust"), "tags"),
        (json!([1, 2]), "tags.0"),
        (json!(["ok", ""]), "tags.1"),
        (json!(["x".repeat(51)]), "tags.0"),
        (json!((0..21).map(|i| format!("t{i}")).collect::<Vec<_>>()), "tags"),
    ];
    for (tags, key) in cases {
        let (status, res) = t.post(&t.alice, json!({"url": "https://a.com", "tags": tags})).await;
        assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY, "{tags}");
        assert!(res["errors"][key].is_array(), "{res}");
    }
    assert!(t.list(&t.alice, "").await.is_empty());
}

#[tokio::test]
async fn tags_are_trimmed_and_deduplicated() {
    let t = setup();
    let (_, res) = t
        .post(&t.alice, json!({"url": "https://a.com", "tags": [" rust ", "rust", "web"]}))
        .await;
    assert_eq!(res["data"]["tags"], json!(["rust", "web"]));
}

#[tokio::test]
async fn malformed_json_is_a_bad_request() {
    let t = setup();
    let (status, res) = t
        .send(Method::POST, "/api/bookmarks", Some(&t.alice), Some("{not json"))
        .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(res["message"].is_string());
}

// --- list -----------------------------------------------------------------

#[tokio::test]
async fn lists_newest_first() {
    let t = setup();
    for i in 1..=3 {
        t.post(&t.alice, json!({"url": format!("https://example.com/{i}")})).await;
    }
    let urls: Vec<_> = t.list(&t.alice, "").await.iter().map(|b| b["url"].clone()).collect();
    assert_eq!(
        urls,
        vec![json!("https://example.com/3"), json!("https://example.com/2"), json!("https://example.com/1")]
    );
}

#[tokio::test]
async fn filters_by_tag() {
    let t = setup();
    t.post(&t.alice, json!({"url": "https://a.com", "tags": ["rust"]})).await;
    t.post(&t.alice, json!({"url": "https://b.com", "tags": ["go", "web"]})).await;
    t.post(&t.alice, json!({"url": "https://c.com", "tags": ["rust", "web"]})).await;

    let rust = t.list(&t.alice, "?tag=rust").await;
    assert_eq!(rust.len(), 2);
    assert_eq!(rust[0]["url"], "https://c.com");
    assert_eq!(rust[1]["url"], "https://a.com");
    // Tags of a filtered bookmark are returned in full, not just the matched one.
    assert_eq!(rust[0]["tags"], json!(["rust", "web"]));

    assert_eq!(t.list(&t.alice, "?tag=web").await.len(), 2);
    assert!(t.list(&t.alice, "?tag=missing").await.is_empty());
    assert_eq!(t.list(&t.alice, "?tag=").await.len(), 3);
}

#[tokio::test]
async fn tag_filter_handles_url_encoding() {
    let t = setup();
    t.post(&t.alice, json!({"url": "https://a.com", "tags": ["c++ & more"]})).await;
    let found = t.list(&t.alice, "?tag=c%2B%2B%20%26%20more").await;
    assert_eq!(found.len(), 1);
}

// --- delete ---------------------------------------------------------------

#[tokio::test]
async fn deletes_own_bookmark() {
    let t = setup();
    let (_, res) = t.post(&t.alice, json!({"url": "https://a.com", "tags": ["x"]})).await;
    let id = res["data"]["id"].as_i64().unwrap();

    let (status, _) = t
        .send(Method::DELETE, &format!("/api/bookmarks/{id}"), Some(&t.alice), None)
        .await;
    assert_eq!(status, StatusCode::NO_CONTENT);
    assert!(t.list(&t.alice, "").await.is_empty());

    let (status, _) = t
        .send(Method::DELETE, &format!("/api/bookmarks/{id}"), Some(&t.alice), None)
        .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
}

#[tokio::test]
async fn deleting_unknown_or_non_numeric_id_is_not_found() {
    let t = setup();
    for uri in ["/api/bookmarks/999", "/api/bookmarks/abc"] {
        let (status, res) = t.send(Method::DELETE, uri, Some(&t.alice), None).await;
        assert_eq!(status, StatusCode::NOT_FOUND);
        assert!(res["message"].is_string());
    }
}

// --- isolation between users ----------------------------------------------

#[tokio::test]
async fn users_only_see_their_own_bookmarks() {
    let t = setup();
    t.post(&t.alice, json!({"url": "https://alice.com", "tags": ["shared"]})).await;
    t.post(&t.bob, json!({"url": "https://bob.com", "tags": ["shared"]})).await;

    let alice = t.list(&t.alice, "").await;
    assert_eq!(alice.len(), 1);
    assert_eq!(alice[0]["url"], "https://alice.com");

    let bob = t.list(&t.bob, "?tag=shared").await;
    assert_eq!(bob.len(), 1);
    assert_eq!(bob[0]["url"], "https://bob.com");
}

#[tokio::test]
async fn users_cannot_delete_each_others_bookmarks() {
    let t = setup();
    let (_, res) = t.post(&t.alice, json!({"url": "https://alice.com"})).await;
    let id = res["data"]["id"].as_i64().unwrap();

    let (status, _) = t
        .send(Method::DELETE, &format!("/api/bookmarks/{id}"), Some(&t.bob), None)
        .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    assert_eq!(t.list(&t.alice, "").await.len(), 1);
}

// --- misc -----------------------------------------------------------------

#[tokio::test]
async fn unknown_routes_return_json_404() {
    let t = setup();
    let (status, res) = t.send(Method::GET, "/nope", Some(&t.alice), None).await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    assert!(res["message"].is_string());
}
