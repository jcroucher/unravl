//! Bootstrap: the one place config, database, router and middleware are wired.

use std::process::ExitCode;
use std::sync::Arc;
use std::time::Duration;

use axum::Router;
use axum::middleware::from_fn_with_state;

use crate::config::Config;
use crate::support::db::Db;
use crate::support::log;

#[derive(Clone)]
pub struct AppState {
    pub config: Arc<Config>,
    pub db: Db,
}

pub struct App {
    pub state: AppState,
    pub router: Router,
}

/// Builds the app (no database connection yet). Tests call this in-process.
pub fn create(config: Config) -> Result<App, String> {
    let db = Db::new(&config)?;
    let state = AppState { config: Arc::new(config), db };
    // The kernel wraps the router as a fallback service so it runs before routing.
    let router = Router::new()
        .fallback_service(crate::routes::api::routes(state.clone()))
        .layer(from_fn_with_state(state.clone(), crate::http::middleware::kernel::handle));
    Ok(App { state, router })
}

/// `app` or `app serve` serves; `app <command> [args]` runs a console command.
pub fn run() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let config = Config::from_env();
    let runtime = match tokio::runtime::Runtime::new() {
        Ok(r) => r,
        Err(e) => {
            log::info(&format!("Could not start the runtime: {e}"));
            return ExitCode::FAILURE;
        }
    };
    let code = runtime.block_on(async move {
        let app = match create(config) {
            Ok(app) => app,
            Err(e) => {
                log::info(&e);
                return 1;
            }
        };
        if args.is_empty() || args[0] == "serve" {
            return match serve(app).await {
                Ok(()) => 0,
                Err(e) => {
                    log::info(&format!("Server error: {e}"));
                    1
                }
            };
        }
        crate::console::run(&app.state, &args, &mut std::io::stdout(), &mut std::io::stderr()).await
    });
    ExitCode::from(code as u8)
}

/// Serves until SIGTERM or Ctrl+C, then finishes in-flight requests for up to
/// `SERVER_SHUTDOWN_TIMEOUT` seconds.
pub async fn serve(app: App) -> std::io::Result<()> {
    let config = app.state.config.clone();
    let listener = tokio::net::TcpListener::bind((config.host.as_str(), config.port)).await?;
    log::info(&format!("Listening on http://{}", listener.local_addr()?));
    let (stop, mut stopped_rx) = tokio::sync::watch::channel(false);
    let server = axum::serve(listener, app.router)
        .with_graceful_shutdown(async move {
            let _ = stopped_rx.wait_for(|s| *s).await;
        })
        .into_future();
    let mut server = std::pin::pin!(server);
    tokio::select! {
        result = &mut server => return result,
        () = shutdown_signal() => {}
    }
    log::info("Shutting down: finishing requests in progress.");
    let _ = stop.send(true);
    match tokio::time::timeout(Duration::from_secs(config.shutdown_timeout), server).await {
        Ok(result) => result,
        Err(_) => {
            log::info("Shutdown timeout reached; exiting.");
            Ok(())
        }
    }
}

async fn shutdown_signal() {
    let ctrl_c = async {
        let _ = tokio::signal::ctrl_c().await;
    };
    #[cfg(unix)]
    let term = async {
        match tokio::signal::unix::signal(tokio::signal::unix::SignalKind::terminate()) {
            Ok(mut s) => {
                s.recv().await;
            }
            Err(_) => std::future::pending::<()>().await,
        }
    };
    #[cfg(not(unix))]
    let term = std::future::pending::<()>();
    tokio::select! { () = ctrl_c => {}, () = term => {} }
}
