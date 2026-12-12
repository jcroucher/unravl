import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import type { AddressInfo } from 'node:net';
import { after, before, test } from 'node:test';
import { createApp } from '../../src/bootstrap/app.ts';
import { createHttpServer } from '../../src/support/server.ts';
import { send, testConfig } from '../helpers.ts';

// An app whose database doesn't exist: every query fails, so requests that reach one are 500s.
const url = new URL((process.env.DATABASE_URL ?? '').replace(/^postgres(ql)?:/, 'http:'));
url.pathname = '/no_such_database_test';
const brokenUrl = url.toString().replace(/^http:/, 'postgres:');
const logs: string[] = [];
const app = createApp(testConfig({ DATABASE_URL: brokenUrl }), (l) => logs.push(l));
const server = createHttpServer(app);
let port = 0;
before(async () => {
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  port = (server.address() as AddressInfo).port;
});
after(async () => {
  await new Promise((r) => server.close(r));
  await app.close();
});

const TOKEN = `1|${'a'.repeat(64)}`;

test('an unexpected error is a 500 "Server Error" with no detail, logged without credentials', async () => {
  const r = await send(port, 'GET', '/api/bookmarks', { token: TOKEN });
  assert.equal(r.status, 500);
  assert.deepEqual(r.json, { message: 'Server Error' });
  assert.ok(!r.text.includes('no_such_database'));
  assert.equal(logs.length, 1);
  assert.match(logs[0], /no_such_database_test/);
  assert.ok(!logs[0].includes('secret'), 'the password is not logged');
});

test('a 500 under /api/ is JSON even for a client that prefers HTML', async () => {
  const r = await send(port, 'GET', '/api/bookmarks', { token: TOKEN, headers: { Accept: 'text/html' } });
  assert.equal(r.status, 500);
  assert.deepEqual(r.json, { message: 'Server Error' });
});

test('a malformed token is refused without touching the database', async () => {
  logs.length = 0;
  const r = await send(port, 'GET', '/api/bookmarks', { token: 'not-a-token' });
  assert.equal(r.status, 401);
  assert.equal(logs.length, 0);
});

test('/up answers 200 without the database', async () => {
  assert.equal((await send(port, 'GET', '/up')).status, 200);
});

function main(args: string[], env: Record<string, string>) {
  return spawnSync(process.execPath, ['src/main.ts', ...args], {
    env: { PATH: process.env.PATH ?? '', HOME: '/tmp', ...env }, encoding: 'utf8', timeout: 20_000,
  });
}

test('a malformed DATABASE_URL with a password: exit 1, the password in no output', () => {
  for (const bad of ['postgres://user:hunter2pw@[bad/db', 'mysql://user:hunter2pw@host/db', 'postgres://user:hunter2pw@host:99x/db']) {
    const r = main(['migrate'], { APP_ENV: 'local', DATABASE_URL: bad });
    assert.equal(r.status, 1, bad);
    assert.ok(!(r.stdout + r.stderr).includes('hunter2pw'), `${bad}: ${r.stderr}`);
    assert.match(r.stderr, /DATABASE_URL/);
  }
});

test('production without DATABASE_URL fails at startup with a clear message', () => {
  const r = main(['migrate', '--force'], { APP_ENV: 'production', DATABASE_URL: '' }); // '' also hides the app's .env value
  assert.equal(r.status, 1);
  assert.match(r.stderr, /DATABASE_URL is not set/);
});

test('a command against an unreachable database fails within the connect timeout, password never printed', () => {
  const r = main(['user:create', 'a@example.com', 'A'], {
    APP_ENV: 'local', DATABASE_URL: 'postgres://user:hunter2pw@10.255.255.1:5432/app_test', DB_CONNECT_TIMEOUT: '2',
  });
  assert.equal(r.status, 1);
  assert.ok(!(r.stdout + r.stderr).includes('hunter2pw'));
});

test('a request whose database is unreachable answers 500 within the connect timeout, never hangs', async () => {
  const unreachable = createApp(testConfig({ DATABASE_URL: 'postgres://u:hunter2pw@10.255.255.1:5432/x_test', DB_CONNECT_TIMEOUT: '1' }), () => {});
  const s = createHttpServer(unreachable);
  await new Promise<void>((r) => s.listen(0, '127.0.0.1', r));
  const started = Date.now();
  const r = await send((s.address() as AddressInfo).port, 'GET', '/api/bookmarks', { token: TOKEN });
  assert.equal(r.status, 500);
  assert.ok(Date.now() - started < 10_000, `took ${Date.now() - started}ms`);
  await new Promise((done) => s.close(done));
  await unreachable.close();
});
