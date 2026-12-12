mod common;

use axum::body::Body;
use serde_json::json;

const NOT_FOUND: &str = r#"{"message":"Not Found"}"#;

#[tokio::test]
async fn up_is_200_without_auth_or_database() {
    // A database that doesn't exist: /up must not touch it.
    let config = common::test_config(&[("DATABASE_URL", "postgres://nobody:pw@127.0.0.1:1/none_test")]);
    let t = common::TestApp { app: app::create(config).unwrap() };
    for uri in ["/up", "/up?x=%ZZ", "/up/"] {
        let res = t.get(uri, None).await;
        assert_eq!(res.status, 200, "{uri}");
        assert_eq!(res.header("x-content-type-options"), Some("nosniff"));
        assert_eq!(res.header("x-frame-options"), Some("SAMEORIGIN"));
    }
    let res = t.send("HEAD", "/up", &[], Body::empty()).await;
    assert_eq!(res.status, 200);
    assert!(res.body.is_empty());
}

#[tokio::test]
async fn unknown_paths_are_404_in_the_right_format() {
    let t = common::app().await;
    let res = t.get("/api/nope", None).await;
    assert_eq!((res.status.as_u16(), res.text().as_str()), (404, NOT_FOUND));
    assert_eq!(res.header("x-content-type-options"), Some("nosniff"));

    // Outside /api/, a browser gets HTML; a JSON client gets JSON.
    let res = t.send("GET", "/nope", &[("accept", "text/html")], Body::empty()).await;
    assert_eq!(res.status, 404);
    assert!(res.header("content-type").unwrap().starts_with("text/html"));
    assert!(res.text().contains("Not Found"));
    let res = t.send("GET", "/nope", &[], Body::empty()).await;
    assert!(res.header("content-type").unwrap().starts_with("text/html"));
    for accept in ["application/json", "application/vnd.api+json", "text/html;q=0.5, application/json", "*/*;q=0.1, application/json;q=0.9"] {
        let res = t.send("GET", "/nope", &[("accept", accept)], Body::empty()).await;
        assert_eq!(res.text(), NOT_FOUND, "{accept}");
    }
    let res = t.send("GET", "/nope", &[("accept", "text/html, application/json")], Body::empty()).await;
    assert!(res.header("content-type").unwrap().starts_with("text/html"));
    let res = t.send("GET", "/nope", &[("x-requested-with", "XMLHttpRequest")], Body::empty()).await;
    assert_eq!(res.text(), NOT_FOUND);
    let res = t.send("GET", "/nope", &[("x-requested-with", "XMLHttpRequest"), ("accept", "text/html")], Body::empty()).await;
    assert!(res.header("content-type").unwrap().starts_with("text/html"));
    // An API path is JSON whatever the client asks for.
    let res = t.send("GET", "/api/nope", &[("accept", "text/html")], Body::empty()).await;
    assert_eq!(res.text(), NOT_FOUND);
}

#[tokio::test]
async fn paths_are_matched_as_sent() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    assert_eq!(t.get("/api/bookmarks/", Some(&token)).await.status, 200);
    assert_eq!(t.get("/api/bookmarks///", Some(&token)).await.status, 200);
    assert_eq!(t.get("/api/bookmarks//?tag=x", Some(&token)).await.status, 200);
    assert_eq!(t.get("//api/bookmarks", Some(&token)).await.status, 404);
    assert_eq!(t.get("/API/bookmarks", Some(&token)).await.status, 404);
    assert_eq!(t.get("/api/Bookmarks", Some(&token)).await.status, 404);
    assert_eq!(t.get("/api/bookm%61rks", Some(&token)).await.status, 404);
}

#[tokio::test]
async fn wrong_verb_is_405_with_allow() {
    let t = common::app().await;
    for (method, uri, allow) in [
        ("PUT", "/api/bookmarks", "GET, HEAD, POST"),
        ("DELETE", "/api/bookmarks", "GET, HEAD, POST"),
        ("GET", "/api/bookmarks/1", "DELETE"),
        ("POST", "/api/bookmarks/1/", "DELETE"),
        ("POST", "/up", "GET, HEAD"),
    ] {
        let res = t.send(method, uri, &[], Body::empty()).await;
        assert_eq!(res.status, 405, "{method} {uri}");
        assert_eq!(res.header("allow"), Some(allow), "{method} {uri}");
    }
    let res = t.send("PATCH", "/api/bookmarks", &[], Body::empty()).await;
    assert_eq!(res.json(), json!({"message": "Method Not Allowed"}));
}

#[tokio::test]
async fn options_is_200_with_allow_and_no_auth() {
    let t = common::app().await;
    for (uri, allow) in [("/api/bookmarks", "GET, HEAD, POST"), ("/api/bookmarks/7", "DELETE"), ("/up", "GET, HEAD")] {
        let res = t.send("OPTIONS", uri, &[], Body::empty()).await;
        assert_eq!(res.status, 200, "{uri}");
        assert_eq!(res.header("allow"), Some(allow));
        assert!(res.body.is_empty());
    }
    assert_eq!(t.send("OPTIONS", "/api/nope", &[], Body::empty()).await.status, 404);
    assert_eq!(t.send("OPTIONS", "/api/bookmarks/abc", &[], Body::empty()).await.status, 404);
}

#[tokio::test]
async fn head_answers_like_get_without_a_body() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let auth = format!("Bearer {token}");
    let res = t.send("HEAD", "/api/bookmarks", &[("authorization", &auth)], Body::empty()).await;
    assert_eq!(res.status, 200);
    assert_eq!(res.header("content-type"), Some("application/json"));
    assert!(res.body.is_empty());
    let res = t.send("HEAD", "/api/bookmarks", &[], Body::empty()).await;
    assert_eq!(res.status, 401);
    assert!(res.body.is_empty());
}

#[tokio::test]
async fn oversized_body_is_413_before_auth() {
    let t = common::app().await;
    let big = format!(r#"{{"url": "https://a.io", "title": "{}"}}"#, "x".repeat(2 * 1024 * 1024));
    let res = t.send("POST", "/api/bookmarks", &[("content-type", "application/json")], big).await;
    assert_eq!(res.status, 413);
    assert_eq!(res.json(), json!({"message": "The POST data is too large."}));
    // A streamed body with no Content-Length is checked over real HTTP (smoke test).
    // Route matching comes first.
    let res = t.send("POST", "/api/nope", &[], "x".repeat(3 * 1024 * 1024)).await;
    assert_eq!(res.status, 404);
}

#[tokio::test]
async fn invalid_json_is_400() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let auth = format!("Bearer {token}");
    let bodies: Vec<Vec<u8>> = vec![
        b"{".to_vec(),
        b"{\"url\": \"https://a.io\",}".to_vec(),
        b"{\"url\": \"a\xff\"}".to_vec(),
        b"{\"url\": \"a\x01b\"}".to_vec(),
        br#"{"url": "\ud800"}"#.to_vec(),
        br#"{"url": "\udc00x"}"#.to_vec(),
    ];
    for body in bodies {
        let res = t.send("POST", "/api/bookmarks", &[("content-type", "application/json"), ("authorization", &auth)], body.clone()).await;
        assert_eq!(res.status, 400, "{:?}", String::from_utf8_lossy(&body));
        assert_eq!(res.json(), json!({"message": "The request body is not valid JSON."}));
    }
    // Without a token, auth comes first.
    let res = t.send("POST", "/api/bookmarks", &[("content-type", "application/json")], "{").await;
    assert_eq!(res.status, 401);
}

#[tokio::test]
async fn non_object_empty_or_non_json_bodies_are_empty_input() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let auth = format!("Bearer {token}");
    for (content_type, body) in [
        ("application/json", "[1, 2]"),
        ("application/json", "\"https://a.io\""),
        ("application/json", "null"),
        ("application/json", ""),
        ("application/json", "  \n "),
        ("application/x-www-form-urlencoded", "url=https://a.io"),
        ("text/plain", "{\"url\": \"https://a.io\"}"),
    ] {
        let res = t.send("POST", "/api/bookmarks", &[("content-type", content_type), ("authorization", &auth)], body).await;
        assert_eq!(res.status, 422, "{content_type} {body}");
        assert_eq!(res.json()["message"], "The url field is required.");
    }
    // Any Content-Type containing "json" is JSON.
    let res = t
        .send("POST", "/api/bookmarks", &[("content-type", "application/vnd.api+json; charset=utf-8"), ("authorization", &auth)], r#"{"url":"https://a.io"}"#)
        .await;
    assert_eq!(res.status, 201);
}

#[tokio::test]
async fn malformed_input_is_400() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let auth = format!("Bearer {token}");
    for uri in ["/api/bookmarks?tag=%ZZ", "/api/bookmarks?tag=%FF", "/api/bookmarks?tag=a%00b", "/api/bookmarks?x=%", "/api/bookmarks?%ZZ=1"] {
        let res = t.send("GET", uri, &[("authorization", &auth)], Body::empty()).await;
        assert_eq!(res.status, 400, "{uri}");
        assert_eq!(res.json(), json!({"message": "Bad Request"}));
        // After auth: without a token it's a 401.
        assert_eq!(t.get(uri, None).await.status, 401, "{uri}");
    }
    // The query is checked on every authenticated route, even ones that don't use it.
    let res = t.send("POST", "/api/bookmarks?x=%ZZ", &[("authorization", &auth), ("content-type", "application/json")], r#"{"url":"https://a.io"}"#).await;
    assert_eq!(res.status, 400);
    // NUL inside valid JSON.
    for body in [r#"{"url": "https://a.io/\u0000"}"#, r#"{"url": "https://a.io", "tags": ["a\u0000"]}"#, r#"{"u\u0000": 1}"#] {
        let res = t.send("POST", "/api/bookmarks", &[("content-type", "application/json"), ("authorization", &auth)], body).await;
        assert_eq!(res.status, 400, "{body}");
        assert_eq!(res.json(), json!({"message": "Bad Request"}));
    }
    // A malformed path is a 400 whoever asks.
    for uri in ["/api/bookmarks/%ZZ", "/api/%FF", "/api/bookmarks%00"] {
        let res = t.get(uri, None).await;
        assert_eq!(res.status, 400, "{uri}");
        assert_eq!(res.json(), json!({"message": "Bad Request"}));
    }
    assert_eq!(t.send("GET", "/x%ZZ", &[("accept", "text/html")], Body::empty()).await.header("content-type"), Some("text/html; charset=utf-8"));
}
