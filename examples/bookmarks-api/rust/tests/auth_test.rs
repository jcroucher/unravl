mod common;

use axum::body::Body;
use serde_json::json;

#[tokio::test]
async fn bad_credentials_are_401() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let (id, secret) = token.split_once('|').unwrap();
    let wrong_secret = format!("{id}|{}", "0".repeat(64));
    let unknown_id = format!("999|{secret}");
    let short = format!("{id}|{}", &secret[..63]);
    let upper = format!("{id}|{}", secret.to_uppercase());
    let cases = [
        None,
        Some(format!("Basic {token}")),
        Some(format!("Token {token}")),
        Some("Bearer".to_string()),
        Some("Bearer ".to_string()),
        Some(format!("Bearer {secret}")),
        Some(format!("Bearer abc|{secret}")),
        Some(format!("Bearer {unknown_id}")),
        Some(format!("Bearer {wrong_secret}")),
        Some(format!("Bearer {short}")),
        Some(format!("Bearer {upper}")),
        Some(format!("Bearer {token} extra")),
        Some(format!("Bearer {token},x")),
        Some(format!("Basic x, Bearer {token}")),
        Some(format!("Bearer 99999999999999999999|{secret}")),
    ];
    for header in cases {
        let headers: Vec<(&str, &str)> = header.iter().map(|h| ("authorization", h.as_str())).collect();
        let res = t.send("GET", "/api/bookmarks", &headers, Body::empty()).await;
        assert_eq!(res.status, 401, "{header:?}");
        assert_eq!(res.json(), json!({"message": "Unauthenticated."}));
    }
    for (method, uri) in [("POST", "/api/bookmarks"), ("DELETE", "/api/bookmarks/1")] {
        assert_eq!(t.send(method, uri, &[], Body::empty()).await.status, 401);
    }
}

#[tokio::test]
async fn bearer_in_any_case_and_extra_spaces() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    for header in [format!("Bearer {token}"), format!("bearer {token}"), format!("BEARER {token}"), format!("Bearer  {token}"), format!("  Bearer {token}  ")] {
        let res = t.send("GET", "/api/bookmarks", &[("authorization", &header)], Body::empty()).await;
        assert_eq!(res.status, 200, "{header}");
    }
}

#[tokio::test]
async fn malformed_tokens_are_rejected_without_the_database() {
    // An unreachable database: a token of the wrong shape must still be a plain 401.
    let config = common::test_config(&[("DATABASE_URL", "postgres://nobody:pw@127.0.0.1:1/none_test")]);
    let t = common::TestApp { app: app::create(config).unwrap() };
    let res = t.get("/api/bookmarks", Some("1|nothex")).await;
    assert_eq!(res.status, 401);
    // A well-shaped token needs the database: unreachable is a 500, not a 401.
    let res = t.get(&"/api/bookmarks".to_string(), Some(&format!("1|{}", "a".repeat(64)))).await;
    assert_eq!(res.status, 500);
    assert_eq!(res.json(), json!({"message": "Server Error"}));
}

#[tokio::test]
async fn tokens_are_stored_hashed_and_last_used_is_recorded() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let (id, secret) = token.split_once('|').unwrap();
    assert_eq!(secret.len(), 64);
    let client = t.state().db.client().await.unwrap();
    let row = client.query_one("SELECT token, name, last_used_at IS NULL FROM personal_access_tokens WHERE id = $1", &[&id.parse::<i64>().unwrap()]).await.unwrap();
    let stored: String = row.get(0);
    assert_ne!(stored, secret);
    assert_eq!(stored, app::models::personal_access_token::sha256_hex(secret));
    assert_eq!(row.get::<_, String>(1), "cli");
    assert!(row.get::<_, bool>(2));

    assert_eq!(t.get("/api/bookmarks", Some(&token)).await.status, 200);
    let used: bool = client.query_one("SELECT last_used_at IS NOT NULL FROM personal_access_tokens", &[]).await.unwrap().get(0);
    assert!(used);
}
