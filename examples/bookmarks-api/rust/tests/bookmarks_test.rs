mod common;

use serde_json::{Value, json};

#[tokio::test]
async fn store_creates_a_bookmark_with_defaults() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;

    let res = t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://example.com"}"#).await;
    assert_eq!(res.status, 201);
    assert_eq!(res.header("content-type"), Some("application/json"));
    let data = &res.json()["data"];
    assert_eq!(data["url"], "https://example.com");
    assert_eq!(data["title"], Value::Null);
    assert_eq!(data["tags"], json!([]));
    assert!(data["id"].is_i64());
    let created = data["created_at"].as_str().unwrap();
    assert_eq!(created.len(), 27, "{created}");
    assert!(created.ends_with(".000000Z"), "{created}");

    // Keys in the resource's order: id first, timestamps last.
    let text = res.text();
    let pos = |k: &str| text.find(&format!("\"{k}\"")).unwrap();
    assert!(pos("id") < pos("url") && pos("url") < pos("title") && pos("title") < pos("tags") && pos("tags") < pos("created_at"));
}

#[tokio::test]
async fn store_trims_input_and_keeps_title_and_tags() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let res = t
        .post_json(
            "/api/bookmarks",
            Some(&token),
            r#"{"url": "  https://例え.jp/a?b=1#c  ", "title": "  Ünïcode </script> & / ", "tags": [" rust ", "web"]}"#,
        )
        .await;
    assert_eq!(res.status, 201, "{}", res.text());
    let data = &res.json()["data"];
    assert_eq!(data["url"], "https://例え.jp/a?b=1#c");
    assert_eq!(data["title"], "Ünïcode </script> & /");
    assert_eq!(data["tags"], json!(["rust", "web"]));
    // Written as themselves, not as \u escapes or \/.
    assert!(res.text().contains("Ünïcode </script> & /"));
}

#[tokio::test]
async fn empty_title_and_empty_tags_are_absent() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let res = t.post_json("/api/bookmarks", Some(&token), r#"{"url": "http://a.io", "title": "  ", "tags": []}"#).await;
    assert_eq!(res.status, 201);
    assert_eq!(res.json()["data"]["title"], Value::Null);
    assert_eq!(res.json()["data"]["tags"], json!([]));
    let res = t.post_json("/api/bookmarks", Some(&token), r#"{"url": "http://a.io", "title": [], "tags": null}"#).await;
    assert_eq!(res.status, 201);
    assert_eq!(res.json()["data"]["title"], Value::Null);
}

#[tokio::test]
async fn index_lists_own_bookmarks_newest_first() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    for n in 1..=3 {
        let body = format!(r#"{{"url": "https://example.com/{n}"}}"#);
        assert_eq!(t.post_json("/api/bookmarks", Some(&token), &body).await.status, 201);
    }
    let res = t.get("/api/bookmarks", Some(&token)).await;
    assert_eq!(res.status, 200);
    let urls: Vec<String> = res.json()["data"].as_array().unwrap().iter().map(|b| b["url"].as_str().unwrap().into()).collect();
    assert_eq!(urls, ["https://example.com/3", "https://example.com/2", "https://example.com/1"]);

    // An older created_at sorts last, whatever its id.
    t.sql("UPDATE bookmarks SET created_at = created_at - interval '1 day' WHERE url = 'https://example.com/3'").await;
    let res = t.get("/api/bookmarks", Some(&token)).await;
    assert_eq!(res.json()["data"][2]["url"], "https://example.com/3");
}

#[tokio::test]
async fn index_filters_by_tag() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://a.io", "tags": ["rust", "web"]}"#).await;
    t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://b.io", "tags": ["go"]}"#).await;
    t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://c.io", "tags": ["rust lang"]}"#).await;

    let urls = |res: &common::TestResponse| -> Vec<String> {
        res.json()["data"].as_array().unwrap().iter().map(|b| b["url"].as_str().unwrap().into()).collect()
    };
    assert_eq!(urls(&t.get("/api/bookmarks?tag=rust", Some(&token)).await), ["https://a.io"]);
    assert_eq!(urls(&t.get("/api/bookmarks?tag=rust+lang", Some(&token)).await), ["https://c.io"]);
    assert_eq!(urls(&t.get("/api/bookmarks?tag=%20go%20", Some(&token)).await), ["https://b.io"]);
    assert_eq!(urls(&t.get("/api/bookmarks?tag=Rust", Some(&token)).await), Vec::<String>::new());
    // Last value wins; an empty value is absent; `;` is part of the value.
    assert_eq!(urls(&t.get("/api/bookmarks?tag=go&tag=rust", Some(&token)).await), ["https://a.io"]);
    assert_eq!(urls(&t.get("/api/bookmarks?tag=", Some(&token)).await).len(), 3);
    assert_eq!(urls(&t.get("/api/bookmarks?tag=go;x", Some(&token)).await), Vec::<String>::new());
}

#[tokio::test]
async fn index_validates_the_tag_query() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let res = t.get("/api/bookmarks?tag[]=a", Some(&token)).await;
    assert_eq!(res.status, 422);
    assert_eq!(res.json(), json!({"message": "The tag field must be a string.", "errors": {"tag": ["The tag field must be a string."]}}));
    let long = "x".repeat(51);
    let res = t.get(&format!("/api/bookmarks?tag={long}"), Some(&token)).await;
    assert_eq!(res.status, 422);
    assert_eq!(res.json()["errors"]["tag"][0], "The tag field must not be greater than 50 characters.");
}

#[tokio::test]
async fn store_validation_errors() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;

    let res = t.post_json("/api/bookmarks", Some(&token), "{}").await;
    assert_eq!(res.status, 422);
    assert_eq!(res.json(), json!({"message": "The url field is required.", "errors": {"url": ["The url field is required."]}}));

    let long_title = "t".repeat(256);
    let body = json!({"url": "not a url", "title": long_title, "tags": "rust"}).to_string();
    let res = t.post_json("/api/bookmarks", Some(&token), &body).await;
    assert_eq!(res.status, 422);
    assert_eq!(
        res.json(),
        json!({
            "message": "The url field must be a valid URL. (and 2 more errors)",
            "errors": {
                "url": ["The url field must be a valid URL."],
                "title": ["The title field must not be greater than 255 characters."],
                "tags": ["The tags field must be an array."],
            }
        })
    );
    // errors keys in rule order, not alphabetical.
    let text = res.text();
    assert!(text.find("\"url\"").unwrap() < text.find("\"title\"").unwrap());
    assert!(text.find("\"title\"").unwrap() < text.find("\"tags\"").unwrap());
}

#[tokio::test]
async fn url_format_and_size_both_reported() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let body = json!({"url": format!("ftp://{}", "a".repeat(2050))}).to_string();
    let res = t.post_json("/api/bookmarks", Some(&token), &body).await;
    assert_eq!(
        res.json()["errors"]["url"],
        json!(["The url field must be a valid URL.", "The url field must not be greater than 2048 characters."])
    );
    assert_eq!(res.json()["message"], "The url field must be a valid URL. (and 1 more error)");
}

#[tokio::test]
async fn wrong_types_are_not_converted() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    for (body, field, message) in [
        (r#"{"url": 123}"#, "url", "The url field must be a string."),
        (r#"{"url": true}"#, "url", "The url field must be a string."),
        (r#"{"url": ["https://a.io"]}"#, "url", "The url field must be a string."),
        (r#"{"url": {}}"#, "url", "The url field must be a string."),
        (r#"{"url": "https://a.io", "title": 5}"#, "title", "The title field must be a string."),
        (r#"{"url": "https://a.io", "tags": {}}"#, "tags", "The tags field must be an array."),
        (r#"{"url": "https://a.io", "tags": {"0": "a"}}"#, "tags", "The tags field must be an array."),
        (r#"{"url": "https://a.io", "tags": "a,b"}"#, "tags", "The tags field must be an array."),
    ] {
        let res = t.post_json("/api/bookmarks", Some(&token), body).await;
        assert_eq!(res.status, 422, "{body}");
        assert_eq!(res.json()["errors"][field], json!([message]), "{body}");
    }
}

#[tokio::test]
async fn tag_items_are_validated_each() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let mut tags: Vec<Value> = (0..20).map(|i| json!(format!("t{i}"))).collect();
    tags[1] = json!("");
    tags[2] = json!(7);
    tags[3] = json!("x".repeat(51));
    tags.push(json!(null));
    let body = json!({"url": "https://a.io", "tags": tags}).to_string();
    let res = t.post_json("/api/bookmarks", Some(&token), &body).await;
    assert_eq!(res.status, 422);
    let errors = res.json()["errors"].clone();
    assert_eq!(
        errors,
        json!({
            "tags": ["The tags field must not have more than 20 items."],
            "tags.1": ["The tags.1 field is required."],
            "tags.2": ["The tags.2 field must be a string."],
            "tags.3": ["The tags.3 field must not be greater than 50 characters."],
            "tags.20": ["The tags.20 field is required."],
        })
    );
    let text = res.text();
    let keys: Vec<usize> = ["\"tags\"", "\"tags.1\"", "\"tags.2\"", "\"tags.3\"", "\"tags.20\""].iter().map(|k| text.find(k).unwrap()).collect();
    assert!(keys.windows(2).all(|w| w[0] < w[1]), "{text}");
    assert_eq!(res.json()["message"], "The tags field must not have more than 20 items. (and 4 more errors)");
}

#[tokio::test]
async fn url_rule() {
    use app::support::validation::is_url;
    for ok in [
        "https://example.com",
        "HTTP://EXAMPLE.COM/a",
        "https://例え.jp",
        "https://example.com:99999",
        "http://user:pass@example.com/x?y#z",
        "http://127.0.0.1:8000",
        "http://[::1]:80/",
        "http://localhost",
    ] {
        assert!(is_url(ok), "{ok}");
    }
    for bad in [
        "https://",
        "http:///x",
        "https://example.com/a b",
        "ftp://example.com",
        "example.com",
        "https://exa mple.com",
        "https://example.com:",
        "https://under_score.com",
        "https://[nope]/",
        "https://a..b",
        "javascript://alert(1)",
    ] {
        assert!(!is_url(bad), "{bad}");
    }
}

#[tokio::test]
async fn users_never_see_or_delete_each_others_bookmarks() {
    let t = common::app().await;
    let ann = t.token_for("ann@example.com").await;
    let bob = t.token_for("bob@example.com").await;
    let res = t.post_json("/api/bookmarks", Some(&ann), r#"{"url": "https://ann.io", "tags": ["x"]}"#).await;
    let id = res.json()["data"]["id"].as_i64().unwrap();

    assert_eq!(t.get("/api/bookmarks", Some(&bob)).await.json()["data"], json!([]));
    assert_eq!(t.get("/api/bookmarks?tag=x", Some(&bob)).await.json()["data"], json!([]));
    let res = t.delete(&format!("/api/bookmarks/{id}"), Some(&bob)).await;
    assert_eq!(res.status, 404);
    assert_eq!(res.json(), json!({"message": "Not Found"}));
    assert_eq!(t.get("/api/bookmarks", Some(&ann)).await.json()["data"].as_array().unwrap().len(), 1);
}

#[tokio::test]
async fn destroy_deletes_then_404s() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let id = t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://a.io"}"#).await.json()["data"]["id"].as_i64().unwrap();

    let res = t.delete(&format!("/api/bookmarks/{id}"), Some(&token)).await;
    assert_eq!(res.status, 204);
    assert!(res.body.is_empty());
    assert_eq!(t.delete(&format!("/api/bookmarks/{id}"), Some(&token)).await.status, 404);
    assert_eq!(t.get("/api/bookmarks", Some(&token)).await.json()["data"], json!([]));
}

#[tokio::test]
async fn destroy_accepts_leading_zeros() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    let id = t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://a.io"}"#).await.json()["data"]["id"].as_i64().unwrap();
    assert_eq!(t.delete(&format!("/api/bookmarks/00{id}"), Some(&token)).await.status, 204);
}

#[tokio::test]
async fn bad_ids_are_404_even_without_a_token() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    for id in ["abc", "+5", "-1", "5.0", "%205", "0x1", "99999999999999999999", "9223372036854775808"] {
        let uri = format!("/api/bookmarks/{id}");
        assert_eq!(t.delete(&uri, Some(&token)).await.status, 404, "{id}");
        assert_eq!(t.delete(&uri, None).await.status, 404, "{id}");
    }
    // The largest i64 is a valid id, just missing.
    assert_eq!(t.delete("/api/bookmarks/9223372036854775807", Some(&token)).await.status, 404);
    assert_eq!(t.delete("/api/bookmarks/9223372036854775807", None).await.status, 401);
}

#[tokio::test]
async fn a_bad_row_is_a_500_without_details() {
    let t = common::app().await;
    let token = t.token_for("ann@example.com").await;
    t.post_json("/api/bookmarks", Some(&token), r#"{"url": "https://a.io"}"#).await;
    // Only possible from outside the app: tags with a non-string item.
    t.sql("UPDATE bookmarks SET tags = '[1]'").await;
    let res = t.get("/api/bookmarks", Some(&token)).await;
    assert_eq!(res.status, 500);
    assert_eq!(res.json(), json!({"message": "Server Error"}));
}
