//! Storage-level tests: schema management and token handling.

use bookmarks::db::{hash_token, Db};

fn db() -> Db {
    let db = Db::open_in_memory().unwrap();
    db.migrate().unwrap();
    db
}

#[test]
fn migrate_is_idempotent() {
    let db = db();
    db.migrate().unwrap();
    db.migrate().unwrap();
}

#[test]
fn migrate_fresh_wipes_all_data() {
    let mut db = db();
    let u = db.create_user("a@example.com", "A").unwrap();
    let token = db.create_token(u.id).unwrap();
    db.create_bookmark(u.id, "https://a.com", None, &["x".into()]).unwrap();

    db.migrate_fresh().unwrap();
    assert!(db.find_user_by_email("a@example.com").unwrap().is_none());
    assert!(db.user_id_for_token(&token).unwrap().is_none());
    assert!(db.list_bookmarks(u.id, None).unwrap().is_empty());
}

#[test]
fn tokens_are_random_and_resolve_to_their_user() {
    let db = db();
    let u = db.create_user("a@example.com", "A").unwrap();
    let t1 = db.create_token(u.id).unwrap();
    let t2 = db.create_token(u.id).unwrap();
    assert_ne!(t1, t2);
    assert_eq!(t1.len(), 64);
    assert_eq!(db.user_id_for_token(&t1).unwrap(), Some(u.id));
    assert_eq!(db.user_id_for_token(&t2).unwrap(), Some(u.id));
    // Only the hash is stored, so the hash itself is not a valid token.
    assert_eq!(db.user_id_for_token(&hash_token(&t1)).unwrap(), None);
}

#[test]
fn emails_are_unique_case_insensitively() {
    let db = db();
    db.create_user("a@example.com", "A").unwrap();
    assert!(db.create_user("A@Example.com", "A2").is_err());
    assert!(db.find_user_by_email("A@EXAMPLE.COM").unwrap().is_some());
}

#[test]
fn deleting_a_bookmark_removes_its_tags() {
    let mut db = db();
    let u = db.create_user("a@example.com", "A").unwrap();
    let b = db.create_bookmark(u.id, "https://a.com", None, &["x".into()]).unwrap();
    assert!(db.delete_bookmark(u.id, b.id).unwrap());
    db.create_bookmark(u.id, "https://b.com", None, &[]).unwrap();
    assert!(db.list_bookmarks(u.id, Some("x")).unwrap().is_empty());
}
