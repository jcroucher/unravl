import postgres from 'postgres';
import { ConfigError, type Config } from '../config/app.ts';

export type Sql = postgres.Sql;

// On Laravel Cloud a '+' in the URL's user or password means a space (as Laravel Go and Rust
// read it). Elsewhere a '+' is a plus.
export function cloudUrl(url: string): string {
  const start = url.indexOf('://');
  if (start === -1) return url;
  const rest = url.slice(start + 3);
  const end = rest.search(/[/?#]/);
  const authority = end === -1 ? rest : rest.slice(0, end);
  const at = authority.lastIndexOf('@');
  if (at === -1) return url;
  const userinfo = authority.slice(0, at).replaceAll('+', '%20');
  return url.slice(0, start + 3) + userinfo + rest.slice(at);
}

// Checks the URL's shape and returns its query parameters. The message never contains the URL.
function parse(url: string): URLSearchParams {
  if (!/^postgres(ql)?:\/\//i.test(url)) {
    throw new ConfigError('DATABASE_URL must be a postgres:// or postgresql:// URL.');
  }
  try {
    return new URL(url.replace(/^postgres(ql)?:/i, 'http:')).searchParams;
  } catch {
    throw new ConfigError('DATABASE_URL is not a valid URL.');
  }
}

// One pool, connected lazily on the first query. `queryTimeout` (seconds, 0 = none) covers
// waiting for a pool connection and running, so a request never hangs on the database.
export function connect(config: Config, queryTimeout: number): Sql {
  const url = config.laravelCloud ? cloudUrl(config.databaseUrl) : config.databaseUrl;
  const query = parse(url);
  // Values in the URL win over these defaults; postgres.js gives explicit options priority,
  // so they are only passed when the URL doesn't set them.
  return postgres(url, {
    max: config.dbMaxConnections,
    connect_timeout: query.has('connect_timeout') ? undefined : config.dbConnectTimeout,
    ssl: query.has('sslmode') || process.env.PGSSLMODE ? undefined : 'prefer',
    query_timeout: queryTimeout,
    connection: query.has('statement_timeout') ? {} : { statement_timeout: config.dbStatementTimeout * 1000 },
    onnotice: () => {},
  });
}
