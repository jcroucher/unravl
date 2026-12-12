import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import { useApp } from '../helpers.ts';

const t = useApp();
const TIMESTAMP = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.000000Z$/;

describe('POST /api/bookmarks', () => {
  test('creates a bookmark: 201 with the record in data, fields in order', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://example.com/a', title: 'Example', tags: ['news', 'tech'] } });
    assert.equal(r.status, 201);
    assert.match(r.headers['content-type'] as string, /^application\/json/);
    assert.deepEqual(Object.keys(r.json.data), ['id', 'url', 'title', 'tags', 'created_at']);
    assert.equal(typeof r.json.data.id, 'number');
    assert.equal(r.json.data.url, 'https://example.com/a');
    assert.equal(r.json.data.title, 'Example');
    assert.deepEqual(r.json.data.tags, ['news', 'tech']);
    assert.match(r.json.data.created_at, TIMESTAMP);
    const created = Date.parse(r.json.data.created_at);
    assert.ok(Math.abs(Date.now() - created) < 5000, 'created_at is now, in UTC');
  });

  test('title is null and tags empty when not given; strings are trimmed', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { url: '  https://example.com  ', title: '   ', tags: [' a ', 'b'] } });
    assert.equal(r.status, 201);
    assert.equal(r.json.data.url, 'https://example.com');
    assert.equal(r.json.data.title, null);
    assert.deepEqual(r.json.data.tags, ['a', 'b']);
    const bare = await t.request('POST', '/api/bookmarks', { token, body: { url: 'http://example.com' } });
    assert.equal(bare.json.data.title, null);
    assert.deepEqual(bare.json.data.tags, []);
    const emptyList = await t.request('POST', '/api/bookmarks', { token, body: { url: 'http://example.com', tags: [], title: null } });
    assert.equal(emptyList.status, 201);
    assert.deepEqual(emptyList.json.data.tags, []);
  });

  test('writes / and non-ASCII as themselves', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://例え.jp/ü', title: 'Café <b>&' } });
    assert.equal(r.status, 201);
    assert.ok(r.text.includes('"https://例え.jp/ü"'));
    assert.ok(r.text.includes('"Café <b>&"'));
  });

  test('url is required: 422 with the message and errors', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: {} });
    assert.equal(r.status, 422);
    assert.deepEqual(r.json, { message: 'The url field is required.', errors: { url: ['The url field is required.'] } });
  });

  test('every failing field and rule is reported, in declared order, with the count', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', {
      token,
      body: { url: 'not a url' + 'x'.repeat(2050), title: 't'.repeat(256), tags: ['ok', '', 5, 'y'.repeat(51), 'e', 'f', 'g', 'h', 'i', 'j', 'k'] },
    });
    assert.equal(r.status, 422);
    assert.deepEqual(r.json.errors, {
      url: ['The url field must be a valid URL.', 'The url field must not be greater than 2048 characters.'],
      title: ['The title field must not be greater than 255 characters.'],
      tags: ['The tags field must not have more than 10 items.'],
      'tags.1': ['The tags.1 field is required.'],
      'tags.2': ['The tags.2 field must be a string.'],
      'tags.3': ['The tags.3 field must not be greater than 50 characters.'],
    });
    assert.equal(r.json.message, 'The url field must be a valid URL. (and 6 more errors)');
  });

  test('(and 1 more error) in the singular', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { title: 5 } });
    assert.equal(r.json.message, 'The url field is required. (and 1 more error)');
    assert.deepEqual(r.json.errors.title, ['The title field must be a string.']);
  });

  test('wrong shapes: no conversion, other rules skipped', async () => {
    const { token } = await t.user();
    const cases: [unknown, Record<string, string[]>][] = [
      [{ url: 123 }, { url: ['The url field must be a string.'] }],
      [{ url: ['https://example.com'] }, { url: ['The url field must be a string.'] }],
      [{ url: true }, { url: ['The url field must be a string.'] }],
      [{ url: 'https://example.com', tags: 'news' }, { tags: ['The tags field must be an array.'] }],
      [{ url: 'https://example.com', tags: {} }, { tags: ['The tags field must be an array.'] }],
      [{ url: 'https://example.com', tags: { 0: 'a' } }, { tags: ['The tags field must be an array.'] }],
      [{ url: 'https://example.com', tags: [null] }, { 'tags.0': ['The tags.0 field is required.'] }],
      [{ url: 'https://example.com', tags: [['a']] }, { 'tags.0': ['The tags.0 field must be a string.'] }],
      [{ url: 'https://example.com', title: { a: 1 } }, { title: ['The title field must be a string.'] }],
    ];
    for (const [body, errors] of cases) {
      const r = await t.request('POST', '/api/bookmarks', { token, body });
      assert.equal(r.status, 422, JSON.stringify(body));
      assert.deepEqual(r.json.errors, errors, JSON.stringify(body));
    }
  });

  test('URL rule: http or https only, a host, no whitespace', async () => {
    const { token } = await t.user();
    const good = ['https://example.com', 'HTTP://Example.com/path?q=1#f', 'https://例え.jp', 'https://example.com:99999',
      'http://user:pass@example.com', 'http://127.0.0.1:8000/x', 'http://[::1]/', 'https://localhost'];
    const bad = ['https://', 'http:///x', 'ftp://example.com', 'https://example.com/a b', 'example.com', 'javascript:alert(1)',
      'https://exa mple.com', 'https://example.com/\u0007', 'http://[nothex]/', 'https://ex_ample.com'];
    for (const url of good) assert.equal((await t.request('POST', '/api/bookmarks', { token, body: { url } })).status, 201, url);
    for (const url of bad) {
      const r = await t.request('POST', '/api/bookmarks', { token, body: { url } });
      assert.equal(r.status, 422, url);
      assert.deepEqual(r.json.errors.url, ['The url field must be a valid URL.'], url);
    }
  });

  test('a body that is not JSON-typed is empty input; JSON that is not an object is empty input', async () => {
    const { token } = await t.user();
    const form = await t.request('POST', '/api/bookmarks', { token, body: 'url=https://example.com', headers: { 'Content-Type': 'application/x-www-form-urlencoded' } });
    assert.equal(form.status, 422);
    for (const body of ['[1,2]', '"x"', 'null', '   ', '']) {
      const r = await t.request('POST', '/api/bookmarks', { token, body, headers: { 'Content-Type': 'application/json' } });
      assert.equal(r.status, 422, body);
      assert.equal(r.json.message, 'The url field is required.');
    }
  });

  test('only the declared fields are stored', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://example.com', id: 999, user_id: 1, created_at: 'x' } });
    assert.equal(r.status, 201);
    assert.notEqual(r.json.data.id, 999);
    assert.notEqual(r.json.data.created_at, 'x');
  });
});

describe('GET /api/bookmarks', () => {
  test('lists only my bookmarks, newest first, in data', async () => {
    const ann = await t.user('ann@example.com', 'Ann');
    const bob = await t.user('bob@example.com', 'Bob');
    for (const n of [1, 2, 3]) await t.request('POST', '/api/bookmarks', { token: ann.token, body: { url: `https://a.example/${n}` } });
    await t.request('POST', '/api/bookmarks', { token: bob.token, body: { url: 'https://b.example/' } });
    const r = await t.request('GET', '/api/bookmarks', { token: ann.token });
    assert.equal(r.status, 200);
    assert.deepEqual(r.json.data.map((b: { url: string }) => b.url), ['https://a.example/3', 'https://a.example/2', 'https://a.example/1']);
    const empty = await t.request('GET', '/api/bookmarks', { token: (await t.user('cy@example.com')).token });
    assert.deepEqual(empty.json, { data: [] });
  });

  test('newest first by created_at, then id', async () => {
    const { user, token } = await t.user();
    await t.app.sql`INSERT INTO bookmarks (user_id, url, created_at, updated_at) VALUES
      (${user.id}, 'https://old.example', '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
      (${user.id}, 'https://new.example', '2026-06-01 00:00:00', '2026-06-01 00:00:00'),
      (${user.id}, 'https://older.example', '2025-01-01 00:00:00', '2025-01-01 00:00:00')`;
    const r = await t.request('GET', '/api/bookmarks', { token });
    assert.deepEqual(r.json.data.map((b: { url: string }) => b.url), ['https://new.example', 'https://old.example', 'https://older.example']);
    assert.equal(r.json.data[0].created_at, '2026-06-01T00:00:00.000000Z');
  });

  test('?tag= filters on one exact tag; an empty tag means no filter', async () => {
    const { token } = await t.user();
    await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://1.example', tags: ['news', 'tech'] } });
    await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://2.example', tags: ['tech'] } });
    await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://3.example' } });
    const urls = async (q: string) => (await t.request('GET', `/api/bookmarks${q}`, { token })).json.data.map((b: { url: string }) => b.url);
    assert.deepEqual(await urls('?tag=tech'), ['https://2.example', 'https://1.example']);
    assert.deepEqual(await urls('?tag=news'), ['https://1.example']);
    assert.deepEqual(await urls('?tag=%20news%20'), ['https://1.example']);
    assert.deepEqual(await urls('?tag=News'), []);
    assert.deepEqual(await urls('?tag=nope'), []);
    assert.equal((await urls('?tag=')).length, 3);
    assert.deepEqual(await urls('?tag=x&tag=tech'), ['https://2.example', 'https://1.example']);
  });

  test('?tag= is validated like body input', async () => {
    const { token } = await t.user();
    const list = await t.request('GET', '/api/bookmarks?tag[]=a', { token });
    assert.equal(list.status, 422);
    assert.deepEqual(list.json, { message: 'The tag field must be a string.', errors: { tag: ['The tag field must be a string.'] } });
    const long = await t.request('GET', `/api/bookmarks?tag=${'a'.repeat(51)}`, { token });
    assert.equal(long.status, 422);
    assert.deepEqual(long.json.errors.tag, ['The tag field must not be greater than 50 characters.']);
  });

  test('HEAD answers like GET with no body', async () => {
    const { token } = await t.user();
    const get = await t.request('GET', '/api/bookmarks', { token });
    const head = await t.request('HEAD', '/api/bookmarks', { token });
    assert.equal(head.status, 200);
    assert.equal(head.text, '');
    assert.equal(head.headers['content-length'], get.headers['content-length']);
    assert.equal((await t.request('HEAD', '/api/bookmarks')).status, 401);
  });
});

describe('DELETE /api/bookmarks/{id}', () => {
  test('deletes my bookmark: 204, no body, then gone', async () => {
    const { token } = await t.user();
    const created = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://example.com' } });
    const r = await t.request('DELETE', `/api/bookmarks/${created.json.data.id}`, { token });
    assert.equal(r.status, 204);
    assert.equal(r.text, '');
    assert.deepEqual((await t.request('GET', '/api/bookmarks', { token })).json.data, []);
    assert.equal((await t.request('DELETE', `/api/bookmarks/${created.json.data.id}`, { token })).status, 404);
  });

  test("someone else's bookmark is a 404 and is not deleted", async () => {
    const ann = await t.user('ann@example.com');
    const bob = await t.user('bob@example.com');
    const created = await t.request('POST', '/api/bookmarks', { token: ann.token, body: { url: 'https://example.com' } });
    const r = await t.request('DELETE', `/api/bookmarks/${created.json.data.id}`, { token: bob.token });
    assert.equal(r.status, 404);
    assert.deepEqual(r.json, { message: 'Not Found' });
    assert.equal((await t.request('GET', '/api/bookmarks', { token: ann.token })).json.data.length, 1);
    assert.equal((await t.request('GET', '/api/bookmarks', { token: bob.token })).json.data.length, 0);
  });

  test('bad ids are 404: abc, +5, -1, 5.0, %205, 20 digits; leading zeros are allowed', async () => {
    const { token } = await t.user();
    for (const id of ['abc', '+5', '-1', '5.0', '%205', '0x5', '99999999999999999999', '9223372036854775808']) {
      const r = await t.request('DELETE', `/api/bookmarks/${id}`, { token });
      assert.equal(r.status, 404, id);
      assert.deepEqual(r.json, { message: 'Not Found' }, id);
    }
    const created = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://example.com' } });
    assert.equal((await t.request('DELETE', `/api/bookmarks/00${created.json.data.id}`, { token })).status, 204);
    assert.equal((await t.request('DELETE', '/api/bookmarks/9223372036854775807', { token })).status, 404);
  });

  test('a token is needed before the id is looked at', async () => {
    assert.equal((await t.request('DELETE', '/api/bookmarks/1')).status, 401);
    assert.equal((await t.request('DELETE', '/api/bookmarks/99999999999999999999')).status, 401);
  });
});
