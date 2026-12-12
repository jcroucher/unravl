import assert from 'node:assert/strict';
import { beforeEach, describe, test } from 'node:test';
import { runCommand } from '../../src/console/commands.ts';
import { useApp, testConfig } from '../helpers.ts';

const t = useApp();
let out: string[] = [];
let err: string[] = [];
const io = { out: (l: string) => out.push(l), err: (l: string) => err.push(l) };
beforeEach(() => {
  out = [];
  err = [];
});
const run = (argv: string[], env: Record<string, string> = {}) => runCommand(argv, testConfig(env), io, t.app.sql);

describe('user:create and token:create', () => {
  test('creates a user with a trimmed, lowercased email, then a token that works', async () => {
    assert.equal(await run(['user:create', '  Ann@Example.COM ', 'Ann Smith']), 0);
    assert.match(out[0], /ann@example\.com/);
    const [user] = await t.app.sql`SELECT email, name FROM users`;
    assert.deepEqual({ ...user }, { email: 'ann@example.com', name: 'Ann Smith' });

    out = [];
    assert.equal(await run(['token:create', 'ANN@example.com']), 0);
    const line = out.find((l) => l.startsWith('Token: '))!;
    const token = line.slice('Token: '.length);
    assert.match(token, /^[0-9]+\|[0-9a-f]{64}$/);
    assert.ok(out.some((l) => /not be shown again/.test(l)));
    const [row] = await t.app.sql`SELECT name FROM personal_access_tokens`;
    assert.equal(row.name, 'cli');
    assert.equal((await t.request('GET', '/api/bookmarks', { token })).status, 200);
  });

  test('token:create takes an optional name', async () => {
    await run(['user:create', 'ann@example.com', 'Ann']);
    assert.equal(await run(['token:create', 'ann@example.com', 'laptop']), 0);
    const [row] = await t.app.sql`SELECT name FROM personal_access_tokens`;
    assert.equal(row.name, 'laptop');
  });

  test('a taken email, an invalid email, an unknown user: stderr and exit 1', async () => {
    await run(['user:create', 'ann@example.com', 'Ann']);
    assert.equal(await run(['user:create', 'ANN@example.com', 'Other']), 1);
    assert.deepEqual(err, ['The email has already been taken.']);
    err = [];
    assert.equal(await run(['user:create', 'not-an-email', 'X']), 1);
    assert.deepEqual(err, ['The email field must be a valid email address.']);
    err = [];
    assert.equal(await run(['token:create', 'nobody@example.com']), 1);
    assert.match(err[0], /No user/);
  });

  test('missing arguments print the usage line and exit 1', async () => {
    assert.equal(await run(['user:create', 'ann@example.com']), 1);
    assert.deepEqual(err, ['Usage: node src/main.ts user:create <email> <name>']);
    err = [];
    assert.equal(await run(['token:create']), 1);
    assert.deepEqual(err, ['Usage: node src/main.ts token:create <email> [name]']);
  });

  test('an unknown command exits 1; list exits 0', async () => {
    assert.equal(await run(['nope']), 1);
    assert.deepEqual(err, ['Command "nope" is not defined.']);
    assert.equal(await run(['list']), 0);
    assert.ok(out.some((l) => l.includes('user:create')));
  });
});

describe('migrations', () => {
  test('migrate, roll back, migrate again; a second migrate does nothing', async () => {
    assert.equal(await run(['migrate']), 0);
    assert.deepEqual(out, ['Nothing to migrate.']);
    out = [];
    assert.equal(await run(['migrate:rollback']), 0);
    assert.equal(out.length, 3);
    assert.match(out[0], /^Rolled back: .*create_bookmarks_table$/);
    const tables = await t.app.sql`SELECT tablename FROM pg_tables WHERE schemaname = current_schema() ORDER BY tablename`;
    assert.deepEqual(tables.map((r) => r.tablename), ['migrations']);
    out = [];
    assert.equal(await run(['migrate']), 0);
    assert.equal(out.length, 3);
    const [{ batches }] = await t.app.sql`SELECT COUNT(DISTINCT batch)::int AS batches FROM migrations`;
    assert.equal(batches, 1);
  });

  test('migrate:fresh drops every table and migrates', async () => {
    await t.app.sql`CREATE TABLE stray (id int)`;
    assert.equal(await run(['migrate:fresh']), 0);
    const tables = await t.app.sql`SELECT tablename FROM pg_tables WHERE schemaname = current_schema()`;
    assert.ok(!tables.some((r) => r.tablename === 'stray'));
  });

  test('in production, migrate commands refuse without --force', async () => {
    for (const cmd of ['migrate', 'migrate:fresh', 'migrate:rollback']) {
      err = [];
      assert.equal(await run([cmd], { APP_ENV: 'production' }), 1, cmd);
      assert.deepEqual(err, ['Application in production. Use --force to run.']);
    }
    out = [];
    assert.equal(await run(['--force', 'migrate'], { APP_ENV: 'production' }), 0);
    assert.deepEqual(out, ['Nothing to migrate.']);
  });

  test('the bookmarks table refuses tags that are not a list', async () => {
    const [user] = await t.app.sql`INSERT INTO users (name, email, created_at, updated_at) VALUES ('A', 'a@x.com', now(), now()) RETURNING id`;
    await assert.rejects(t.app.sql`INSERT INTO bookmarks (user_id, url, tags, created_at, updated_at) VALUES (${user.id}, 'u', '{}'::jsonb, now(), now())`);
  });
});
