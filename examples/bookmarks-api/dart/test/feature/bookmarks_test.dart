import 'dart:convert';

import 'package:app/bootstrap/app.dart';
import 'package:test/test.dart';

import '../helpers.dart';

void main() {
  late App app;
  late String ann;
  late String bob;

  setUpAll(() => app = testApp());
  tearDownAll(() => app.close());
  setUp(() async {
    await freshDatabase(app);
    ann = (await userWithToken(app, 'ann@example.com')).token;
    bob = (await userWithToken(app, 'bob@example.com')).token;
  });

  Future<int> create(String token, Map<String, Object?> body) async =>
      ((await send(app, 'POST', '/api/bookmarks', json: body, token: token)).json as Map)['data']['id'] as int;

  group('store', () {
    test('creates a bookmark with all fields: 201 and the record', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          json: {'url': 'https://example.com/a', 'title': ' Example ', 'tags': ['dart', ' news ']}, token: ann);
      expect(res.status, 201);
      final data = (res.json as Map)['data'] as Map;
      expect(data.keys.toList(), ['id', 'url', 'title', 'tags', 'created_at']);
      expect(data['url'], 'https://example.com/a');
      expect(data['title'], 'Example');
      expect(data['tags'], ['dart', 'news']);
      expect(data['created_at'], matches(RegExp(r'^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.000000Z$')));
      expect(res.headers['content-type'], 'application/json');
    });

    test('title is null and tags empty when not given', () async {
      final res = await send(app, 'POST', '/api/bookmarks', json: {'url': 'http://example.com'}, token: ann);
      expect(res.status, 201);
      expect((res.json as Map)['data']['title'], isNull);
      expect((res.json as Map)['data']['tags'], <String>[]);
    });

    test('empty title and empty tags list are stored as null and []', () async {
      final res =
          await send(app, 'POST', '/api/bookmarks', json: {'url': 'http://example.com', 'title': '  ', 'tags': []}, token: ann);
      expect(res.status, 201);
      expect((res.json as Map)['data']['title'], isNull);
      expect((res.json as Map)['data']['tags'], <String>[]);
    });

    test('url is required', () async {
      final res = await send(app, 'POST', '/api/bookmarks', json: {'title': 'x'}, token: ann);
      expect(res.status, 422);
      expect(res.json, {
        'message': 'The url field is required.',
        'errors': {
          'url': ['The url field is required.']
        }
      });
    });

    test('every failing field and rule is reported, in declared order', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          json: {
            'url': 'ftp://${'a' * 2050}',
            'title': 5,
            'tags': ['ok', null, 7, 'x' * 51],
          },
          token: ann);
      expect(res.status, 422);
      final body = res.json as Map;
      expect(body['errors'], {
        'url': ['The url field must be a valid URL.', 'The url field must not be greater than 2048 characters.'],
        'title': ['The title field must be a string.'],
        'tags.1': ['The tags.1 field is required.'],
        'tags.2': ['The tags.2 field must be a string.'],
        'tags.3': ['The tags.3 field must not be greater than 50 characters.'],
      });
      expect((body['errors'] as Map).keys.toList(), ['url', 'title', 'tags.1', 'tags.2', 'tags.3']);
      expect(body['message'], 'The url field must be a valid URL. (and 5 more errors)');
    });

    test('one more error is singular', () async {
      final res = await send(app, 'POST', '/api/bookmarks', json: {'title': 'x' * 256}, token: ann);
      expect((res.json as Map)['message'], 'The url field is required. (and 1 more error)');
    });

    test('too many tags reports the list and still checks each item', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          json: {'url': 'https://a.io', 'tags': [...List.filled(20, 'a'), '']}, token: ann);
      expect((res.json as Map)['errors'], {
        'tags': ['The tags field must not have more than 20 items.'],
        'tags.20': ['The tags.20 field is required.'],
      });
    });

    test('a JSON object is never a list, and a list is never a string', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          json: {'url': ['https://a.io'], 'tags': {'0': 'a'}, 'title': {}}, token: ann);
      expect((res.json as Map)['errors'], {
        'url': ['The url field must be a string.'],
        'title': ['The title field must be a string.'],
        'tags': ['The tags field must be an array.'],
      });
    });

    test('url rule edges', () async {
      for (final ok in ['https://例え.jp', 'https://example.com:99999', 'HTTP://Example.COM/a?b=c#d', 'http://u:p@1.2.3.4/x', 'http://[::1]:80/']) {
        expect((await send(app, 'POST', '/api/bookmarks', json: {'url': ok}, token: ann)).status, 201, reason: ok);
      }
      for (final bad in ['https://', 'http:///x', 'https://example.com/a b', 'example.com', 'javascript:alert(1)', 'https://exa mple.com']) {
        final res = await send(app, 'POST', '/api/bookmarks', json: {'url': bad}, token: ann);
        expect((res.json as Map)['errors'], {
          'url': ['The url field must be a valid URL.']
        }, reason: bad);
      }
    });

    test('max counts characters, not bytes', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          json: {'url': 'https://a.io', 'title': 'é' * 255, 'tags': ['日' * 50]}, token: ann);
      expect(res.status, 201);
      final body = utf8.decode(res.body);
      expect(body, contains('é' * 255)); // written as itself, not \u00e9
    });

    test('a body that is not a JSON object is empty input: 422', () async {
      for (final raw in ['[1]', '"x"', '', '  \n ', 'null']) {
        final res = await send(app, 'POST', '/api/bookmarks',
            body: utf8.encode(raw), headers: {'content-type': 'application/json'}, token: ann);
        expect(res.status, 422, reason: raw);
      }
    });

    test('a form body is empty input: 422', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          body: utf8.encode('url=https://a.io'),
          headers: {'content-type': 'application/x-www-form-urlencoded'},
          token: ann);
      expect(res.status, 422);
    });

    test('invalid JSON is a 400', () async {
      for (final raw in ['{"url":', '{"url":"a",}', '{"a":1 /* c */}', '{"a":NaN}', '{"a":"\\ud800"}', '{"a":"\\udc00x"}', '{"a":"x\ty"}']) {
        final res = await send(app, 'POST', '/api/bookmarks',
            body: utf8.encode(raw), headers: {'content-type': 'application/json'}, token: ann);
        expect(res.status, 400, reason: raw);
        expect(res.json, {'message': 'The request body is not valid JSON.'});
      }
      final bad = await send(app, 'POST', '/api/bookmarks',
          body: [0x7B, 0x22, 0x61, 0x22, 0x3A, 0x22, 0xFF, 0x22, 0x7D], headers: {'content-type': 'application/json'}, token: ann);
      expect(bad.json, {'message': 'The request body is not valid JSON.'});
    });

    test('a valid surrogate pair is fine', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          body: utf8.encode('{"url":"https://a.io","title":"\\ud83d\\ude00"}'),
          headers: {'content-type': 'application/json'},
          token: ann);
      expect(res.status, 201);
      expect((res.json as Map)['data']['title'], '😀');
    });

    test('a NUL inside JSON is a 400 Bad Request', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          body: utf8.encode('{"url":"https://a.io","title":"a\\u0000b"}'),
          headers: {'content-type': 'application/json'},
          token: ann);
      expect(res.status, 400);
      expect(res.json, {'message': 'Bad Request'});
    });

    test('a body over 2 MiB is a 413, before auth', () async {
      final big = List.filled(2 * 1024 * 1024 + 1, 0x20);
      final res = await send(app, 'POST', '/api/bookmarks', body: big, headers: {'content-type': 'application/json'});
      expect(res.status, 413);
      expect(res.json, {'message': 'The POST data is too large.'});
      final exactly = await send(app, 'POST', '/api/bookmarks',
          body: List.filled(2 * 1024 * 1024, 0x20), headers: {'content-type': 'application/json'}, token: ann);
      expect(exactly.status, 422);
    });

    test('auth comes before reading the input', () async {
      final res = await send(app, 'POST', '/api/bookmarks',
          body: utf8.encode('{bad'), headers: {'content-type': 'application/json'});
      expect(res.status, 401);
    });
  });

  group('index', () {
    test('lists only my bookmarks, newest first', () async {
      final first = await create(ann, {'url': 'https://one.io'});
      final second = await create(ann, {'url': 'https://two.io'});
      await create(bob, {'url': 'https://bob.io'});
      final res = await send(app, 'GET', '/api/bookmarks', token: ann);
      expect(res.status, 200);
      final data = (res.json as Map)['data'] as List;
      expect(data.map((b) => b['id']), [second, first]);
    });

    test('newest first by created_at, not only by id', () async {
      final older = await create(ann, {'url': 'https://old.io'});
      final newer = await create(ann, {'url': 'https://new.io'});
      await app.db.execute("UPDATE bookmarks SET created_at = created_at - interval '1 day' WHERE id = @id", {'id': newer});
      final data = ((await send(app, 'GET', '/api/bookmarks', token: ann)).json as Map)['data'] as List;
      expect(data.map((b) => b['id']), [older, newer]);
    });

    test('filters by tag, exactly', () async {
      final dart = await create(ann, {'url': 'https://a.io', 'tags': ['dart', 'web']});
      await create(ann, {'url': 'https://b.io', 'tags': ['darts']});
      await create(bob, {'url': 'https://c.io', 'tags': ['dart']});
      final res = await send(app, 'GET', '/api/bookmarks?tag=dart', token: ann);
      expect(((res.json as Map)['data'] as List).map((b) => b['id']), [dart]);
      final none = await send(app, 'GET', '/api/bookmarks?tag=Dart', token: ann);
      expect((none.json as Map)['data'], isEmpty);
    });

    test('an empty tag means no filter; the last repeated value wins; ; is part of a value', () async {
      await create(ann, {'url': 'https://a.io', 'tags': ['a;b']});
      await create(ann, {'url': 'https://b.io', 'tags': ['c']});
      expect(((await send(app, 'GET', '/api/bookmarks?tag=', token: ann)).json as Map)['data'], hasLength(2));
      expect(((await send(app, 'GET', '/api/bookmarks?tag=zz&tag=c', token: ann)).json as Map)['data'], hasLength(1));
      expect(((await send(app, 'GET', '/api/bookmarks?tag=a;b', token: ann)).json as Map)['data'], hasLength(1));
      expect(((await send(app, 'GET', '/api/bookmarks?tag=+c+', token: ann)).json as Map)['data'], hasLength(1));
    });

    test('tag is validated like a body field', () async {
      final list = await send(app, 'GET', '/api/bookmarks?tag[]=a', token: ann);
      expect(list.status, 422);
      expect(list.json, {
        'message': 'The tag field must be a string.',
        'errors': {
          'tag': ['The tag field must be a string.']
        }
      });
      final long = await send(app, 'GET', '/api/bookmarks?tag=${'x' * 51}', token: ann);
      expect((long.json as Map)['errors'], {
        'tag': ['The tag field must not be greater than 50 characters.']
      });
    });

    test('malformed query input is a 400, after auth', () async {
      for (final q in ['tag=%FF', 'tag=%00', 'ta%C3g=x']) {
        final res = await send(app, 'GET', '/api/bookmarks?$q', token: ann);
        expect(res.status, 400, reason: q);
        expect(res.json, {'message': 'Bad Request'});
      }
      expect((await send(app, 'GET', '/api/bookmarks?tag=%FF')).status, 401);
    });

    test('HEAD answers like GET with no body', () async {
      final get = await send(app, 'GET', '/api/bookmarks', token: ann);
      final head = await send(app, 'HEAD', '/api/bookmarks', token: ann);
      expect(head.status, 200);
      expect(head.body, isEmpty);
      expect(head.headers['content-length'], get.headers['content-length']);
      expect((await send(app, 'HEAD', '/api/bookmarks')).status, 401);
    });

    test('trailing slashes are ignored', () async {
      expect((await send(app, 'GET', '/api/bookmarks//', token: ann)).status, 200);
    });
  });

  group('destroy', () {
    test('deletes my bookmark: 204, no body', () async {
      final id = await create(ann, {'url': 'https://a.io'});
      final res = await send(app, 'DELETE', '/api/bookmarks/$id', token: ann);
      expect(res.status, 204);
      expect(res.body, isEmpty);
      expect(((await send(app, 'GET', '/api/bookmarks', token: ann)).json as Map)['data'], isEmpty);
      expect((await send(app, 'DELETE', '/api/bookmarks/$id', token: ann)).status, 404);
    });

    test("someone else's bookmark is a 404 and stays", () async {
      final id = await create(bob, {'url': 'https://bob.io'});
      final res = await send(app, 'DELETE', '/api/bookmarks/$id', token: ann);
      expect(res.status, 404);
      expect(res.json, {'message': 'Not Found'});
      expect(((await send(app, 'GET', '/api/bookmarks', token: bob)).json as Map)['data'], hasLength(1));
    });

    test('leading zeros are allowed', () async {
      final id = await create(ann, {'url': 'https://a.io'});
      expect((await send(app, 'DELETE', '/api/bookmarks/00$id', token: ann)).status, 204);
    });

    test('bad ids are 404', () async {
      for (final id in ['abc', '+5', '-1', '%205', '5.0', '0x5', '99999999999999999999', '9223372036854775808']) {
        expect((await send(app, 'DELETE', '/api/bookmarks/$id', token: ann)).status, 404, reason: id);
      }
      expect((await send(app, 'DELETE', '/api/bookmarks/9223372036854775807', token: ann)).status, 404);
    });

    test('wrong verb on a known path is 405 with Allow, even without a token', () async {
      final res = await send(app, 'GET', '/api/bookmarks/1');
      expect(res.status, 405);
      expect(res.headers['allow'], 'DELETE');
      expect(res.json, {'message': 'Method Not Allowed'});
      final put = await send(app, 'PUT', '/api/bookmarks');
      expect(put.status, 405);
      expect(put.headers['allow'], 'GET, HEAD, POST');
    });

    test('OPTIONS lists the methods with no auth', () async {
      final res = await send(app, 'OPTIONS', '/api/bookmarks');
      expect(res.status, 200);
      expect(res.body, isEmpty);
      expect(res.headers['allow'], 'GET, HEAD, POST');
      expect((await send(app, 'OPTIONS', '/api/bookmarks/3')).headers['allow'], 'DELETE');
      expect((await send(app, 'OPTIONS', '/api/nothing')).status, 404);
    });
  });
}
