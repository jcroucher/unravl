// Typed config, read from the environment once at startup. The rest of the app reads this.

export type Env = Record<string, string | undefined>;

export interface Config {
  env: string;
  debug: boolean;
  laravelCloud: boolean;
  databaseUrl: string;
  dbConnectTimeout: number;
  dbStatementTimeout: number;
  dbMaxConnections: number;
  host: string;
  port: number;
  shutdownTimeout: number;
}

export class ConfigError extends Error {}

const LOCAL_DATABASE_URL = 'postgres://postgres:secret@127.0.0.1:5432/app';

// LARAVEL_CLOUD (and APP_DEBUG) count as true for 1, true, on or yes, in any case.
export function truthy(value: string | undefined): boolean {
  return ['1', 'true', 'on', 'yes'].includes((value ?? '').trim().toLowerCase());
}

function port(value: string | undefined): number | null {
  if (value === undefined || !/^[0-9]{1,5}$/.test(value.trim())) return null;
  const n = Number(value.trim());
  return n >= 1 && n <= 65535 ? n : null;
}

function seconds(value: string | undefined, fallback: number): number {
  return value !== undefined && /^[0-9]+$/.test(value.trim()) ? Number(value.trim()) : fallback;
}

export function loadConfig(env: Env): Config {
  const appEnv = env.APP_ENV?.trim() || 'production';
  const laravelCloud = truthy(env.LARAVEL_CLOUD);

  // Default 127.0.0.1:8000. On a host (PORT set, or LARAVEL_CLOUD true): :: and PORT (8000 if
  // PORT is missing or invalid). SERVER_HOST and SERVER_PORT, when set, win over both.
  const onHost = (env.PORT !== undefined && env.PORT !== '') || laravelCloud;
  let host = onHost ? '::' : '127.0.0.1';
  let listenPort = onHost ? (port(env.PORT) ?? 8000) : 8000;
  if (env.SERVER_HOST?.trim()) host = env.SERVER_HOST.trim();
  listenPort = port(env.SERVER_PORT) ?? listenPort;

  const databaseUrl = env.DATABASE_URL?.trim() || (appEnv === 'production' ? '' : LOCAL_DATABASE_URL);
  if (databaseUrl === '') {
    throw new ConfigError('DATABASE_URL is not set. Production needs a Postgres URL (postgres://user:pass@host:5432/db).');
  }

  return Object.freeze({
    env: appEnv,
    debug: truthy(env.APP_DEBUG),
    laravelCloud,
    databaseUrl,
    dbConnectTimeout: seconds(env.DB_CONNECT_TIMEOUT, 5),
    dbStatementTimeout: seconds(env.DB_STATEMENT_TIMEOUT, 10),
    dbMaxConnections: Math.max(1, seconds(env.DB_MAX_CONNECTIONS, 10)),
    host,
    port: listenPort,
    shutdownTimeout: seconds(env.SERVER_SHUTDOWN_TIMEOUT, 20),
  });
}
