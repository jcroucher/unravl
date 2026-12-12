import { createServer, type Server } from 'node:http';
import type { App } from '../bootstrap/app.ts';
import type { Logger } from './log.ts';

// Serves the app. Node's defaults (5 min request timeout) are replaced by the app's own.
export function createHttpServer(app: App): Server {
  return createServer({ requestTimeout: 30_000, headersTimeout: 20_000 }, (req, res) => {
    void app.handle(req, res);
  });
}

// Listens on the configured host and port; on SIGTERM or SIGINT stops accepting, lets requests
// in progress finish, and exits within SERVER_SHUTDOWN_TIMEOUT seconds.
export function serve(app: App, log: Logger): Server {
  const server = createHttpServer(app);
  const { host, port, shutdownTimeout } = app.config;
  server.listen(port, host, () => {
    const shown = host.includes(':') ? `[${host}]` : host;
    log(`Server running on http://${shown}:${port}`);
  });

  let stopping = false;
  const stop = (signal: string) => {
    if (stopping) return;
    stopping = true;
    log(`${signal} received, shutting down`);
    setTimeout(() => process.exit(0), shutdownTimeout * 1000).unref();
    server.close(() => {
      app.close().finally(() => process.exit(0));
    });
    server.closeIdleConnections();
  };
  process.on('SIGTERM', () => stop('SIGTERM'));
  process.on('SIGINT', () => stop('SIGINT'));
  return server;
}
