import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { test } from 'node:test';
import { useApp } from '../helpers.ts';
import { bearerToken } from '../../src/http/middleware/authenticate.ts';

const t = useApp();

const get = (authorization?: string) =>
  t.request('GET', '/api/bookmarks', { headers: authorization === undefined ? {} : { Authorization: authorization } });

test('401 Unauthenticated. for every bad Authorization header', async () => {
  const { token } = await t.user();
  const [id, secret] = token.split('|');
  const bad = [
    undefined, '', 'Bearer', 'Bearer ', `Basic ${token}`, `Token ${token}`, `Bearer${token}`,
    'Bearer abc', `Bearer ${id}${secret}`, `Bearer x|${secret}`, `Bearer 999|${secret}`,
    `Bearer ${id}|${'0'.repeat(64)}`, `Bearer ${id}|${secret.slice(1)}`, `Bearer ${id}|${secret}0`,
    `Bearer ${id}|${secret.toUpperCase()}`, `Bearer ${token} extra`, `Bearer ${token},`, `Basic x, Bearer ${token}`,
    `Bearer 99999999999999999999|${secret}`, `Bearer -1|${secret}`, `Bearer +${id}|${secret}`,
  ];
  for (const header of bad) {
    const r = await get(header);
    assert.equal(r.status, 401, String(header));
    assert.deepEqual(r.json, { message: 'Unauthenticated.' }, String(header));
  }
});

test('bearer in any case, and several spaces after the scheme, are accepted', async () => {
  const { token } = await t.user();
  for (const header of [`Bearer ${token}`, `bearer ${token}`, `BEARER ${token}`, `Bearer  ${token}`, `Bearer ${token}  `]) {
    assert.equal((await get(header)).status, 200, header);
  }
});

test('a deleted user’s token no longer works', async () => {
  const { user, token } = await t.user();
  await t.app.sql`DELETE FROM users WHERE id = ${user.id}`;
  assert.equal((await get(`Bearer ${token}`)).status, 401);
});

test('the database holds the sha256 of the secret, never the secret; last_used_at is set on use', async () => {
  const { token } = await t.user();
  const [id, secret] = token.split('|');
  assert.match(secret, /^[0-9a-f]{64}$/);
  const [before] = await t.app.sql`SELECT token, last_used_at FROM personal_access_tokens WHERE id = ${id}`;
  assert.equal(before.token, createHash('sha256').update(secret).digest('hex'));
  assert.notEqual(before.token, secret);
  assert.equal(before.last_used_at, null);
  await get(`Bearer ${token}`);
  const [afterUse] = await t.app.sql`SELECT last_used_at FROM personal_access_tokens WHERE id = ${id}`;
  assert.ok(afterUse.last_used_at instanceof Date);
});

test('bearerToken() parsing', () => {
  assert.equal(bearerToken('Bearer 1|abc'), '1|abc');
  assert.equal(bearerToken('bEaReR   1|abc  '), '1|abc');
  assert.equal(bearerToken('Bearer 1|a b'), null);
  assert.equal(bearerToken('Bearer 1|a,b'), null);
  assert.equal(bearerToken('Basic 1|abc'), null);
  assert.equal(bearerToken(undefined), null);
});
