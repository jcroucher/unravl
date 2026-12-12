//! The database connection: `DATABASE_URL`, TLS per `sslmode`, timeouts, and a small lazy pool.

use std::sync::Arc;
use std::time::Duration;

use deadpool_postgres::{Manager, ManagerConfig, Object, Pool, RecyclingMethod, Runtime};
use rustls::client::danger::{HandshakeSignatureValid, ServerCertVerified, ServerCertVerifier};
use rustls::client::WebPkiServerVerifier;
use rustls::crypto::{CryptoProvider, verify_tls12_signature, verify_tls13_signature};
use rustls::pki_types::{CertificateDer, ServerName, UnixTime};
use rustls::{CertificateError, ClientConfig, DigitallySignedStruct, RootCertStore, SignatureScheme};
use tokio_postgres_rustls::MakeRustlsConnect;

use crate::config::Config;
use crate::support::log;

#[derive(Clone)]
pub struct Db {
    pool: Pool,
    pub dbname: String,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum SslMode {
    Disable,
    Prefer,
    Require,
    VerifyCa,
    VerifyFull,
}

impl Db {
    /// Builds the pool without connecting: the first query opens the first connection.
    pub fn new(config: &Config) -> Result<Db, String> {
        let url = config.database_url.as_deref().ok_or(
            "DATABASE_URL is not set. Production needs a database URL (postgres://user:pass@host:5432/db).",
        )?;
        let (pg, mode) = parse_url(url, config)?;
        let dbname = pg.get_dbname().unwrap_or("").to_string();
        let manager = Manager::from_config(
            pg,
            MakeRustlsConnect::new(tls_config(mode)?),
            ManagerConfig { recycling_method: RecyclingMethod::Fast },
        );
        // A free connection is waited for at most 10s; opening one may try two addresses.
        let pool = Pool::builder(manager)
            .max_size(config.db_max_connections)
            .runtime(Runtime::Tokio1)
            .wait_timeout(Some(Duration::from_secs(10)))
            .create_timeout(Some(Duration::from_secs(config.db_connect_timeout * 2 + 1)))
            .build()
            .map_err(|e| format!("Could not build the database pool: {e}"))?;
        Ok(Db { pool, dbname })
    }

    pub async fn client(&self) -> Result<Object, String> {
        self.pool.get().await.map_err(|e| format!("Database connection failed: {}", log::describe(&e)))
    }
}

/// Parse `DATABASE_URL` with tokio-postgres' own parser, after the few changes it needs:
/// on Laravel Cloud a `+` in the user or password is a space; `sslmode=verify-ca|verify-full`
/// (which tokio-postgres 0.7 rejects) and `statement_timeout` (which it doesn't know) are taken
/// out first. The error never contains the URL.
pub fn parse_url(raw: &str, config: &Config) -> Result<(tokio_postgres::Config, SslMode), String> {
    let invalid = || "DATABASE_URL is not a valid postgres:// URL.".to_string();
    let raw = raw.trim();
    let (scheme, rest) = raw.split_once("://").ok_or_else(invalid)?;
    let (base, query) = match rest.split_once('?') {
        Some((b, q)) => (b, Some(q)),
        None => (rest, None),
    };
    let base = match (config.laravel_cloud, base.find('/').map_or(base, |i| &base[..i]).rfind('@')) {
        (true, Some(at)) => format!("{}{}", base[..at].replace('+', "%20"), &base[at..]),
        _ => base.to_string(),
    };

    let mut mode = SslMode::Prefer;
    let mut statement_timeout: Option<String> = None;
    let mut kept = Vec::new();
    for pair in query.unwrap_or("").split('&').filter(|p| !p.is_empty()) {
        let (key, value) = pair.split_once('=').unwrap_or((pair, ""));
        match key {
            "sslmode" => {
                mode = match value {
                    "disable" => SslMode::Disable,
                    "allow" | "prefer" => SslMode::Prefer,
                    "require" => SslMode::Require,
                    "verify-ca" => SslMode::VerifyCa,
                    "verify-full" => SslMode::VerifyFull,
                    _ => return Err("DATABASE_URL has an unknown sslmode.".into()),
                };
                let driver_mode = match mode {
                    SslMode::Disable => "disable",
                    SslMode::Prefer => "prefer",
                    _ => "require",
                };
                kept.push(format!("sslmode={driver_mode}"));
            }
            "statement_timeout" => statement_timeout = Some(value.to_string()),
            _ => kept.push(pair.to_string()),
        }
    }
    let url = if kept.is_empty() { format!("{scheme}://{base}") } else { format!("{scheme}://{base}?{}", kept.join("&")) };
    let mut pg: tokio_postgres::Config = url.parse().map_err(|_| invalid())?;

    if pg.get_connect_timeout().is_none() {
        pg.connect_timeout(Duration::from_secs(config.db_connect_timeout));
    }
    let options = pg.get_options().unwrap_or("").to_string();
    if !options.contains("statement_timeout") {
        let timeout = match statement_timeout {
            Some(t) if !t.is_empty() && t.bytes().all(|b| b.is_ascii_alphanumeric()) => t,
            Some(_) => return Err("DATABASE_URL has an invalid statement_timeout.".into()),
            None => (config.db_statement_timeout * 1000).to_string(),
        };
        pg.options(format!("{options} -c statement_timeout={timeout}").trim());
    }
    Ok((pg, mode))
}

/// libpq's meanings: `prefer`/`require` encrypt without checking the certificate; `verify-ca`
/// checks the chain; `verify-full` checks the chain and the host name.
pub fn tls_config(mode: SslMode) -> Result<ClientConfig, String> {
    #[allow(deprecated)] // ring: chosen and recorded in DECISIONS.md (no post-quantum key exchange)
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let builder = ClientConfig::builder_with_provider(provider.clone())
        .with_safe_default_protocol_versions()
        .map_err(|e| e.to_string())?;
    let roots = Arc::new(RootCertStore { roots: webpki_roots::TLS_SERVER_ROOTS.to_vec() });
    let config = match mode {
        SslMode::VerifyFull => builder.with_root_certificates(roots).with_no_client_auth(),
        SslMode::VerifyCa => {
            let webpki = WebPkiServerVerifier::builder_with_provider(roots, provider)
                .build()
                .map_err(|e| e.to_string())?;
            builder.dangerous().with_custom_certificate_verifier(Arc::new(ChainOnly(webpki))).with_no_client_auth()
        }
        _ => builder.dangerous().with_custom_certificate_verifier(Arc::new(AnyCertificate(provider))).with_no_client_auth(),
    };
    Ok(config)
}

/// `sslmode=require`: any certificate, but the handshake signatures are still checked.
#[derive(Debug)]
struct AnyCertificate(Arc<CryptoProvider>);

impl ServerCertVerifier for AnyCertificate {
    fn verify_server_cert(
        &self,
        _: &CertificateDer<'_>,
        _: &[CertificateDer<'_>],
        _: &ServerName<'_>,
        _: &[u8],
        _: UnixTime,
    ) -> Result<ServerCertVerified, rustls::Error> {
        Ok(ServerCertVerified::assertion())
    }

    fn verify_tls12_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        verify_tls12_signature(message, cert, dss, &self.0.signature_verification_algorithms)
    }

    fn verify_tls13_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        verify_tls13_signature(message, cert, dss, &self.0.signature_verification_algorithms)
    }

    fn supported_verify_schemes(&self) -> Vec<SignatureScheme> {
        self.0.signature_verification_algorithms.supported_schemes()
    }
}

/// `sslmode=verify-ca`: the chain must lead to a trusted root; the host name isn't checked.
#[derive(Debug)]
struct ChainOnly(Arc<WebPkiServerVerifier>);

impl ServerCertVerifier for ChainOnly {
    fn verify_server_cert(
        &self,
        end_entity: &CertificateDer<'_>,
        intermediates: &[CertificateDer<'_>],
        server_name: &ServerName<'_>,
        ocsp: &[u8],
        now: UnixTime,
    ) -> Result<ServerCertVerified, rustls::Error> {
        match self.0.verify_server_cert(end_entity, intermediates, server_name, ocsp, now) {
            Err(rustls::Error::InvalidCertificate(
                CertificateError::NotValidForName | CertificateError::NotValidForNameContext { .. },
            )) => Ok(ServerCertVerified::assertion()),
            other => other,
        }
    }

    fn verify_tls12_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        self.0.verify_tls12_signature(message, cert, dss)
    }

    fn verify_tls13_signature(
        &self,
        message: &[u8],
        cert: &CertificateDer<'_>,
        dss: &DigitallySignedStruct,
    ) -> Result<HandshakeSignatureValid, rustls::Error> {
        self.0.verify_tls13_signature(message, cert, dss)
    }

    fn supported_verify_schemes(&self) -> Vec<SignatureScheme> {
        self.0.supported_verify_schemes()
    }
}
