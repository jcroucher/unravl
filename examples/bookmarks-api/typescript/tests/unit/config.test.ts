import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadConfig, truthy } from '../../src/config/app.ts';
import { cloudUrl } from '../../src/support/database.ts';
import { redact } from '../../src/support/log.ts';

const DB = { DATABASE_URL: 'postgres://u:p@h/db' };
const listen = (env: Record<string, string>) => {
  const c = loadConfig({ ...DB, ...env });
  return `${c.host} ${c.port}`;
};

test('listens on 127.0.0.1:8000 by default', () => {
  assert.equal(listen({}), '127.0.0.1 8000');
});

test('PORT alone means a host: :: and PORT', () => {
  assert.equal(listen({ PORT: '3000' }), ':: 3000');
});

test('LARAVEL_CLOUD true (1, true, on, yes, any case) means a host', () => {
  for (const v of ['1', 'true', 'TRUE', 'on', 'On', 'yes', 'YES']) {
    assert.equal(listen({ LARAVEL_CLOUD: v }), ':: 8000', v);
    assert.equal(listen({ LARAVEL_CLOUD: v, PORT: '4321' }), ':: 4321', v);
  }
  for (const v of ['0', 'false', 'no', 'off', '']) assert.equal(listen({ LARAVEL_CLOUD: v }), '127.0.0.1 8000', v);
});

test('an invalid PORT keeps 8000', () => {
  for (const v of ['abc', '0', '70000', '-1', '80.5']) assert.equal(listen({ PORT: v }), ':: 8000', v);
});

test('SERVER_HOST and SERVER_PORT win', () => {
  assert.equal(listen({ PORT: '3000', SERVER_HOST: '0.0.0.0', SERVER_PORT: '9000' }), '0.0.0.0 9000');
  assert.equal(listen({ LARAVEL_CLOUD: '1', SERVER_PORT: '9000' }), ':: 9000');
  assert.equal(listen({ SERVER_HOST: '0.0.0.0' }), '0.0.0.0 8000');
});

test('defaults: production, debug off, timeouts, pool of 10', () => {
  const c = loadConfig(DB);
  assert.equal(c.env, 'production');
  assert.equal(c.debug, false);
  assert.equal(c.dbConnectTimeout, 5);
  assert.equal(c.dbStatementTimeout, 10);
  assert.equal(c.dbMaxConnections, 10);
  assert.equal(c.shutdownTimeout, 20);
  assert.equal(truthy('true'), true);
});

test('production requires DATABASE_URL; local falls back to the local database', () => {
  assert.throws(() => loadConfig({}), /DATABASE_URL is not set/);
  assert.match(loadConfig({ APP_ENV: 'local' }).databaseUrl, /127\.0\.0\.1:5432\/app$/);
});

test("on Cloud a '+' in the credentials is a space; not in the host or query", () => {
  assert.equal(cloudUrl('postgresql://cloud:pre+flight@db:5432/main?sslmode=require&x=a+b'), 'postgresql://cloud:pre%20flight@db:5432/main?sslmode=require&x=a+b');
  assert.equal(cloudUrl('postgres://a+b:c+d@h/db'), 'postgres://a%20b:c%20d@h/db');
  assert.equal(cloudUrl('postgres://h/db'), 'postgres://h/db');
});

test('redact() removes credentials from URLs in messages', () => {
  assert.equal(redact('failed postgres://user:s3cret@host/db here'), 'failed postgres://[redacted]@host/db here');
  assert.equal(redact('postgresql://u:p/w@h'), 'postgresql://[redacted]@h');
});
