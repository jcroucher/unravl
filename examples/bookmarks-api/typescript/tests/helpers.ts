import { request as httpRequest, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { after, before, beforeEach } from 'node:test';
import { loadConfig, type Config, type Env } from '../src/config/app.ts';
import { createApp, type App } from '../src/bootstrap/app.ts';
import { createHttpServer } from '../src/support/server.ts';
import { fresh } from '../src/support/migrator.ts';
import { createUser, type User } from '../src/models/User.ts';
import { createToken } from '../src/models/PersonalAccessToken.ts';

// Tests build the app as bootstrap does, with APP_ENV=testing, APP_DEBUG=false and the test
// database, which is reset and migrated before every test.

export function testConfig(overrides: Env = {}): Config {
  const url = process.env.DATABASE_URL ?? '';
  return loadConfig({ APP_ENV: 'testing', APP_DEBUG: 'false', DATABASE_URL: url, ...overrides });
}

export function assertTestDatabase(url: string): void {
  const name = new URL(url.replace(/^postgres(ql)?:/, 'http:')).pathname.slice(1);
  if (!name.endsWith('_test')) throw new Error(`refusing to reset "${name}": test databases must end in _test`);
}

export interface Reply {
  status: number;
  headers: Record<string, string | string[] | undefined>;
  text: string;
  json: any;
}

export interface Options {
  token?: string;
  headers?: Record<string, string>;
  body?: unknown; // objects are sent as JSON; strings and Buffers as they are
}

export interface TestApp {
  app: App;
  logs: string[];
  port: () => number;
  request: (method: string, path: string, options?: Options) => Promise<Reply>;
  user: (email?: string, name?: string) => Promise<{ user: User; token: string }>;
}

// Sends a raw request (exact path, headers and bytes) to the app's server on port 0.
export function send(port: number, method: string, path: string, options: Options = {}): Promise<Reply> {
  const headers: Record<string, string> = { ...options.headers };
  let payload: Buffer | undefined;
  if (options.body !== undefined) {
    if (Buffer.isBuffer(options.body)) payload = options.body;
    else if (typeof options.body === 'string') payload = Buffer.from(options.body);
    else {
      payload = Buffer.from(JSON.stringify(options.body));
      headers['Content-Type'] ??= 'application/json';
    }
    if (!headers["Transfer-Encoding"]) headers["Content-Length"] = String(payload.length);
  }
  if (options.token !== undefined) headers.Authorization = `Bearer ${options.token}`;
  return new Promise((resolve, reject) => {
    const req = httpRequest({ host: '127.0.0.1', port, method, path, headers, agent: false }, (res) => {
      const chunks: Buffer[] = [];
      res.on('data', (c) => chunks.push(c));
      res.on('end', () => {
        const text = Buffer.concat(chunks).toString('utf8');
        let json: unknown = undefined;
        try { json = JSON.parse(text); } catch { /* not JSON */ }
        resolve({ status: res.statusCode!, headers: res.headers, text, json });
      });
    });
    req.on('error', reject);
    req.end(payload);
  });
}

// Registers before/after hooks for a test file and returns helpers.
export function useApp(overrides: Env = {}): TestApp {
  const logs: string[] = [];
  const config = testConfig(overrides);
  assertTestDatabase(config.databaseUrl);
  const app = createApp(config, (line) => logs.push(line));
  let server: Server;
  let port = 0;

  before(async () => {
    server = createHttpServer(app);
    await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
    port = (server.address() as AddressInfo).port;
  });
  beforeEach(async () => {
    logs.length = 0;
    await fresh(app.sql, () => {});
  });
  after(async () => {
    await new Promise((r) => server.close(r));
    await app.close();
  });

  return {
    app,
    logs,
    port: () => port,
    request: (method, path, options) => send(port, method, path, options),
    user: async (email = 'ann@example.com', name = 'Ann') => {
      const user = await createUser(app.sql, email, name);
      return { user, token: await createToken(app.sql, user.id, 'test') };
    },
  };
}
