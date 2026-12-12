mod common;

#[tokio::test]
async fn user_create_stores_a_lowercased_email() {
    let t = common::app().await;
    let (out, err, code) = t.artisan(&["user:create", "  Ann@Example.COM ", "Ann Smith"]).await;
    assert_eq!(code, 0, "{err}");
    assert!(out.contains("ann@example.com"), "{out}");
    let (_, err, code) = t.artisan(&["user:create", "ann@example.com", "Again"]).await;
    assert_eq!(code, 1);
    assert_eq!(err.trim(), "The email has already been taken.");
}

#[tokio::test]
async fn user_create_validates_and_prints_usage() {
    let t = common::app().await;
    let (_, err, code) = t.artisan(&["user:create", "ann@example.com"]).await;
    assert_eq!((code, err.trim()), (1, "Usage: ./app user:create <email> <name>"));
    let (_, err, code) = t.artisan(&["user:create", "not-an-email", "Ann"]).await;
    assert_eq!((code, err.trim()), (1, "The email field must be a valid email address."));
    let (_, err, code) = t.artisan(&["user:create", "ann@example.com", "  "]).await;
    assert_eq!((code, err.trim()), (1, "The name field is required."));
}

#[tokio::test]
async fn token_create_prints_the_token_once() {
    let t = common::app().await;
    t.artisan(&["user:create", "ann@example.com", "Ann"]).await;
    let (out, err, code) = t.artisan(&["token:create", "ANN@example.com", "laptop"]).await;
    assert_eq!(code, 0, "{err}");
    let token = out.lines().find_map(|l| l.strip_prefix("Token: ")).unwrap();
    assert!(token.contains('|'));
    assert!(out.contains("won't be shown again"));
    let (_, err, code) = t.artisan(&["token:create", "bob@example.com"]).await;
    assert_eq!(code, 1);
    assert!(err.contains("No user"), "{err}");
    let (_, err, code) = t.artisan(&["token:create"]).await;
    assert_eq!((code, err.trim()), (1, "Usage: ./app token:create <email> [name]"));
}

#[tokio::test]
async fn list_and_unknown_commands() {
    let t = common::app().await;
    let (out, _, code) = t.artisan(&["list"]).await;
    assert_eq!(code, 0);
    assert!(out.contains("migrate:rollback") && out.contains("token:create"));
    let (_, err, code) = t.artisan(&["nope"]).await;
    assert_eq!(code, 1);
    assert!(err.contains("not defined"));
}

#[tokio::test]
async fn migrate_rollback_and_migrate_again() {
    let t = common::app().await;
    let (out, _, code) = t.artisan(&["migrate"]).await;
    assert_eq!((code, out.trim()), (0, "Nothing to migrate."));
    let (out, err, code) = t.artisan(&["migrate:rollback"]).await;
    assert_eq!(code, 0, "{err}");
    assert_eq!(out.lines().count(), 3);
    assert!(out.lines().next().unwrap().contains("create_bookmarks_table"), "{out}");
    let (out, _, code) = t.artisan(&["migrate"]).await;
    assert_eq!(code, 0);
    assert_eq!(out.lines().filter(|l| l.starts_with("Migrated: ")).count(), 3);
    let (out, _, _) = t.artisan(&["migrate"]).await;
    assert_eq!(out.trim(), "Nothing to migrate.");
}

#[tokio::test]
async fn production_refuses_to_migrate_without_force() {
    let config = common::test_config(&[("APP_ENV", "production")]);
    let app = app::create(config).unwrap();
    for command in ["migrate", "migrate:fresh", "migrate:rollback"] {
        let (out, err, code) = common::artisan(&app.state, &[command]).await;
        assert_eq!(code, 1);
        assert!(out.is_empty());
        assert_eq!(err.trim(), "Application in production. Use --force to run.");
    }
    let (out, err, code) = common::artisan(&app.state, &["migrate", "--force"]).await;
    assert_eq!(code, 0, "{err}");
    assert!(out.contains("Nothing to migrate.") || out.contains("Migrated"));
}
