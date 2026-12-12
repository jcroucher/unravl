mod common;

use std::collections::HashMap;

use app::config::Config;
use app::support::db::{Db, SslMode, parse_url};
use app::support::log::redact;

fn config(pairs: &[(&str, &str)]) -> Config {
    Config::from_map(&pairs.iter().copied().collect::<HashMap<_, _>>())
}

#[test]
fn listening_rules() {
    let c = config(&[]);
    assert_eq!((c.host.as_str(), c.port), ("127.0.0.1", 8000));
    let c = config(&[("PORT", "3000")]);
    assert_eq!((c.host.as_str(), c.port), ("::", 3000));
    for v in ["1", "true", "TRUE", "on", "On", "yes", "YES"] {
        let c = config(&[("LARAVEL_CLOUD", v)]);
        assert_eq!((c.host.as_str(), c.port, c.laravel_cloud), ("::", 8000, true), "{v}");
    }
    for v in ["0", "false", "no", "2", ""] {
        let c = config(&[("LARAVEL_CLOUD", v)]);
        assert_eq!((c.host.as_str(), c.laravel_cloud), ("127.0.0.1", false), "{v}");
    }
    let c = config(&[("LARAVEL_CLOUD", "1"), ("PORT", "4321")]);
    assert_eq!((c.host.as_str(), c.port), ("::", 4321));
    for bad in ["abc", "0", "70000", "-1"] {
        let c = config(&[("PORT", bad)]);
        assert_eq!((c.host.as_str(), c.port), ("::", 8000), "{bad}");
    }
    let c = config(&[("PORT", "3000"), ("SERVER_HOST", "0.0.0.0"), ("SERVER_PORT", "9000")]);
    assert_eq!((c.host.as_str(), c.port), ("0.0.0.0", 9000));
    let c = config(&[("SERVER_PORT", "9001")]);
    assert_eq!((c.host.as_str(), c.port), ("127.0.0.1", 9001));
}

#[test]
fn defaults() {
    let c = config(&[]);
    assert_eq!(c.env, "production");
    assert!(!c.debug);
    assert_eq!(c.database_url, None);
    assert_eq!((c.shutdown_timeout, c.db_max_connections, c.db_connect_timeout, c.db_statement_timeout), (20, 10, 5, 10));
    let c = config(&[("APP_ENV", "local")]);
    assert_eq!(c.database_url.as_deref(), Some(app::config::LOCAL_DATABASE_URL));
}

#[test]
fn production_without_database_url_fails_at_startup() {
    let err = app::create(config(&[])).err().unwrap();
    assert!(err.contains("DATABASE_URL is not set"), "{err}");
}

#[test]
fn dotenv_format() {
    let values = app::support::dotenv::parse("# comment\nA=1\n B = \"two words\" \nC='x'\nexport D=4\n\nbad line\n");
    assert_eq!(values.get("A").unwrap(), "1");
    assert_eq!(values.get("B").unwrap(), "two words");
    assert_eq!(values.get("C").unwrap(), "x");
    assert_eq!(values.get("D").unwrap(), "4");
    assert_eq!(values.len(), 4);
}

#[test]
fn plus_in_the_password_is_a_space_only_on_cloud() {
    let url = "postgres://cloud:pre+flight@db:5432/main?sslmode=require";
    let (pg, mode) = parse_url(url, &config(&[("LARAVEL_CLOUD", "1")])).unwrap();
    assert_eq!(pg.get_password(), Some(&b"pre flight"[..]));
    assert_eq!(mode, SslMode::Require);
    let (pg, _) = parse_url(url, &config(&[("PORT", "3000")])).unwrap();
    assert_eq!(pg.get_password(), Some(&b"pre+flight"[..]));
    let (pg, _) = parse_url("postgres://cloud:pre%20flight@db/main", &config(&[])).unwrap();
    assert_eq!(pg.get_password(), Some(&b"pre flight"[..]));
}

#[test]
fn timeouts_from_config_unless_the_url_says_otherwise() {
    let (pg, mode) = parse_url("postgres://u:p@db/main", &config(&[])).unwrap();
    assert_eq!(mode, SslMode::Prefer);
    assert_eq!(pg.get_connect_timeout(), Some(&std::time::Duration::from_secs(5)));
    assert_eq!(pg.get_options(), Some("-c statement_timeout=10000"));
    let (pg, _) = parse_url("postgres://u:p@db/main?connect_timeout=2&statement_timeout=500", &config(&[])).unwrap();
    assert_eq!(pg.get_connect_timeout(), Some(&std::time::Duration::from_secs(2)));
    assert_eq!(pg.get_options(), Some("-c statement_timeout=500"));
    let (_, mode) = parse_url("postgres://u:p@db/main?sslmode=verify-full", &config(&[])).unwrap();
    assert_eq!(mode, SslMode::VerifyFull);
    let (_, mode) = parse_url("postgres://u:p@db/main?sslmode=verify-ca", &config(&[])).unwrap();
    assert_eq!(mode, SslMode::VerifyCa);
}

#[test]
fn a_malformed_database_url_never_shows_its_password() {
    for url in ["postgres://user:s3cret@db:notaport/main", "postgres://user:s3cret@db/main?sslmode=bogus", "nonsense s3cret"] {
        let err = app::create(config(&[("DATABASE_URL", url)])).err().unwrap();
        assert!(!err.contains("s3cret"), "{err}");
    }
    assert_eq!(redact("failed: postgres://user:s3cret@db:5432/main?x=1 then"), "failed: postgres://[redacted]@db:5432/main?x=1 then");
    assert_eq!(redact("no url here"), "no url here");
}

/// `./run`'s Postgres serves TLS with a self-signed certificate.
#[tokio::test]
async fn sslmode_require_encrypts_and_verify_full_rejects_self_signed() {
    let with = |mode: &str| {
        let url = format!("{}?sslmode={mode}", common::database_url());
        Db::new(&common::test_config(&[("DATABASE_URL", url.as_str())])).unwrap()
    };
    let db = with("require");
    let ssl: bool = db
        .client()
        .await
        .unwrap()
        .query_one("SELECT ssl FROM pg_stat_ssl WHERE pid = pg_backend_pid()", &[])
        .await
        .unwrap()
        .get(0);
    assert!(ssl);
    let err = with("verify-full").client().await.err().expect("a self-signed certificate must be refused");
    assert!(!err.contains("secret"), "{err}");
}
