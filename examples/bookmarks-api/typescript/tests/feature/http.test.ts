import assert from 'node:assert/strict';
import { connect } from 'node:net';
import { describe, test } from 'node:test';
import { useApp } from '../helpers.ts';

const t = useApp();

// Sends raw bytes (for request lines that http.request would refuse to send).
function rawRequest(port: number, bytes: Buffer): Promise<string> {
  return new Promise((resolve, reject) => {
    const socket = connect(port, '127.0.0.1', () => socket.end(bytes));
    const chunks: Buffer[] = [];
    socket.on('data', (c: Buffer) => chunks.push(c));
    socket.on('end', () => resolve(Buffer.concat(chunks).toString('latin1')));
    socket.on('error', reject);
  });
}

describe('routing', () => {
  test('GET /up is 200 without auth, whatever the query or headers', async () => {
    for (const path of ['/up', '/up?%ZZ', '/up?a=%00', '/up/']) {
      const r = await t.request('GET', path, { headers: { Authorization: 'Bearer nonsense', 'Content-Type': 'application/json' }, body: '{bad' });
      assert.equal(r.status, 200, path);
    }
    assert.equal((await t.request('HEAD', '/up')).status, 200);
  });

  test('security headers on every response', async () => {
    for (const [method, path] of [['GET', '/up'], ['GET', '/api/bookmarks'], ['GET', '/nope'], ['PUT', '/api/bookmarks']]) {
      const r = await t.request(method, path);
      assert.equal(r.headers['x-content-type-options'], 'nosniff', path);
      assert.equal(r.headers['x-frame-options'], 'SAMEORIGIN', path);
    }
  });

  test('unknown path is 404 JSON under /api/ and for JSON clients, HTML otherwise', async () => {
    const api = await t.request('GET', '/api/nope');
    assert.equal(api.status, 404);
    assert.deepEqual(api.json, { message: 'Not Found' });
    const html = await t.request('GET', '/nope', { headers: { Accept: 'text/html' } });
    assert.equal(html.status, 404);
    assert.match(html.headers['content-type'] as string, /^text\/html/);
    assert.match(html.text, /404/);
    const none = await t.request('GET', '/nope');
    assert.match(none.headers['content-type'] as string, /^text\/html/);
    const jsonClient = await t.request('GET', '/nope', { headers: { Accept: 'application/json' } });
    assert.deepEqual(jsonClient.json, { message: 'Not Found' });
    const preferHtml = await t.request('GET', '/nope', { headers: { Accept: 'text/html, application/json' } });
    assert.match(preferHtml.headers['content-type'] as string, /^text\/html/);
    const qJson = await t.request('GET', '/nope', { headers: { Accept: 'text/html;q=0.5, application/vnd.api+json' } });
    assert.deepEqual(qJson.json, { message: 'Not Found' });
    const xhr = await t.request('GET', '/nope', { headers: { 'X-Requested-With': 'XMLHttpRequest' } });
    assert.deepEqual(xhr.json, { message: 'Not Found' });
    const xhrHtml = await t.request('GET', '/nope', { headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'text/html' } });
    assert.match(xhrHtml.headers['content-type'] as string, /^text\/html/);
  });

  test('wrong verb is 405 with Allow, before auth', async () => {
    const r = await t.request('PUT', '/api/bookmarks');
    assert.equal(r.status, 405);
    assert.equal(r.headers.allow, 'GET, HEAD, POST');
    assert.deepEqual(r.json, { message: 'Method Not Allowed' });
    const one = await t.request('GET', '/api/bookmarks/1');
    assert.equal(one.status, 405);
    assert.equal(one.headers.allow, 'DELETE');
    assert.equal((await t.request('POST', '/up')).headers.allow, 'GET, HEAD');
  });

  test('OPTIONS: 200, empty, Allow, no auth; 404 on an unknown path', async () => {
    const r = await t.request('OPTIONS', '/api/bookmarks');
    assert.equal(r.status, 200);
    assert.equal(r.text, '');
    assert.equal(r.headers.allow, 'GET, HEAD, POST');
    assert.equal((await t.request('OPTIONS', '/api/bookmarks/7')).headers.allow, 'DELETE');
    assert.equal((await t.request('OPTIONS', '/api/nope')).status, 404);
  });

  test('trailing slashes are ignored; no redirects; doubled slashes, dot segments and case differ', async () => {
    assert.equal((await t.request('GET', '/api/bookmarks/')).status, 401);
    assert.equal((await t.request('GET', '/api/bookmarks//')).status, 401);
    for (const path of ['//api/bookmarks', '/api//bookmarks', '/API/bookmarks', '/api/x/../bookmarks', '/api/./bookmarks']) {
      const r = await t.request('GET', path);
      assert.equal(r.status, 404, path);
      assert.equal(r.headers.location, undefined, path);
    }
  });

  test('percent-encoded paths are decoded before matching', async () => {
    assert.equal((await t.request('GET', '/api/%62ookmarks')).status, 401);
  });
});

describe('malformed input is a 400, never a 500', () => {
  test('bad percent-encoding, invalid UTF-8 or NUL in the path', async () => {
    for (const path of ['/api/bookmarks%ZZ', '/api/%FF', '/api/bookmarks%00', '/x%C3']) {
      const r = await t.request('GET', path);
      assert.equal(r.status, 400, path);
    }
    assert.deepEqual((await t.request('GET', '/api/%FF')).json, { message: 'Bad Request' });
  });

  test("raw non-UTF-8 bytes and NUL in the request line", async () => {
    for (const target of [Buffer.from([0x2f, 0x61, 0x70, 0x69, 0x2f, 0xff]), Buffer.from("/api/b\u00e9")]) {
      const head = Buffer.concat([Buffer.from("GET "), target, Buffer.from(" HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")]);
      const text = await rawRequest(t.port(), head);
      assert.match(text, /^HTTP\/1.1 (400|404) /, text.slice(0, 40));
    }
  });

  test('bad query strings, after auth', async () => {
    const { token } = await t.user();
    for (const q of ['?tag=%ZZ', '?tag=%FF', '?tag=a%00b', '?x=%E2%82']) {
      const r = await t.request('GET', `/api/bookmarks${q}`, { token });
      assert.equal(r.status, 400, q);
      assert.deepEqual(r.json, { message: 'Bad Request' }, q);
    }
    assert.equal((await t.request('GET', '/api/bookmarks?tag=%ZZ')).status, 401);
  });

  test('invalid JSON is 400 "The request body is not valid JSON."', async () => {
    const { token } = await t.user();
    const bodies: (string | Buffer)[] = [
      '{', '{"url": "x",}', '{/* c */ "url": "x"}', '{"url": NaN}', "{'url': 'x'}", '{"url": "a\u0001b"}',
      '{"url": "\\ud800"}', '{"\\udc00": 1}', '{"tags": ["\\ud83d"]}', Buffer.from([0x7b, 0x22, 0x75, 0x22, 0x3a, 0x22, 0xff, 0x22, 0x7d]),
      Buffer.from('﻿{"url": "https://example.com"}'), '['.repeat(600) + ']'.repeat(600),
    ];
    for (const body of bodies) {
      const r = await t.request('POST', '/api/bookmarks', { token, body, headers: { 'Content-Type': 'application/json' } });
      assert.equal(r.status, 400, String(body).slice(0, 40));
      assert.deepEqual(r.json, { message: 'The request body is not valid JSON.' }, String(body).slice(0, 40));
    }
    const pair = await t.request('POST', '/api/bookmarks', { token, body: '{"url": "https://example.com", "title": "\\ud83d\\ude00"}', headers: { 'Content-Type': 'application/json' } });
    assert.equal(pair.status, 201);
    assert.equal(pair.json.data.title, '😀');
  });

  test('a NUL inside a valid JSON string is 400 Bad Request', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: { url: 'https://example.com', title: 'a\u0000b' } });
    assert.equal(r.status, 400);
    assert.deepEqual(r.json, { message: 'Bad Request' });
  });

  test('invalid JSON without a token is a 401 (auth comes first)', async () => {
    const r = await t.request('POST', '/api/bookmarks', { body: '{', headers: { 'Content-Type': 'application/json' } });
    assert.equal(r.status, 401);
  });

  test('duplicate keys: the last wins', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', { token, body: '{"url": "https://a.example", "url": "https://b.example"}', headers: { 'Content-Type': 'application/json' } });
    assert.equal(r.json.data.url, 'https://b.example');
  });
});

describe('body size', () => {
  test('over 2 MiB is 413, before auth; exactly 2 MiB is read', async () => {
    const big = Buffer.alloc(2 * 1024 * 1024 + 1, 0x20);
    const r = await t.request('POST', '/api/bookmarks', { body: big, headers: { 'Content-Type': 'application/json' } });
    assert.equal(r.status, 413);
    assert.deepEqual(r.json, { message: 'The POST data is too large.' });
    const { token } = await t.user();
    const limit = Buffer.alloc(2 * 1024 * 1024, 0x20);
    const ok = await t.request('POST', '/api/bookmarks', { token, body: limit, headers: { 'Content-Type': 'application/json' } });
    assert.equal(ok.status, 422);
  });

  test('a chunked body over the limit is 413 too', async () => {
    const { token } = await t.user();
    const r = await t.request('POST', '/api/bookmarks', {
      token, body: Buffer.alloc(3 * 1024 * 1024, 0x20), headers: { 'Content-Type': 'application/json', 'Transfer-Encoding': 'chunked' },
    }).catch((e: Error) => ({ status: 0, error: e }));
    assert.equal(r.status, 413);
  });

  test('a route match comes first: 404 and 405 win over 413', async () => {
    const big = Buffer.alloc(2 * 1024 * 1024 + 1, 0x20);
    assert.equal((await t.request('POST', '/api/nope', { body: big })).status, 404);
    assert.equal((await t.request('PUT', '/api/bookmarks', { body: big })).status, 405);
  });
});
