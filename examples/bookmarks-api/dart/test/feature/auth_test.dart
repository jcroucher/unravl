import 'package:app/bootstrap/app.dart';
import 'package:crypto/crypto.dart';
import 'dart:convert';
import 'package:test/test.dart';

import '../helpers.dart';

void main() {
  late App app;
  late String token;

  setUpAll(() => app = testApp());
  tearDownAll(() => app.close());
  setUp(() async {
    await freshDatabase(app);
    token = (await userWithToken(app)).token;
  });

  Future<int> status(String? authorization) async =>
      (await send(app, 'GET', '/api/bookmarks', headers: {if (authorization != null) 'authorization': authorization})).status;

  test('a valid token is 200', () async {
    expect(await status('Bearer $token'), 200);
  });

  test('Bearer in any case, and several spaces after it', () async {
    expect(await status('bearer $token'), 200);
    expect(await status('BEARER $token'), 200);
    expect(await status('Bearer  $token'), 200);
  });

  test('401 with Unauthenticated. for every bad header', () async {
    final id = token.split('|').first;
    final secret = token.split('|').last;
    final cases = <String?>[
      null,
      '',
      'Basic $token',
      'Bearer',
      'Bearer ',
      token,
      'Bearer ${id}x$secret', // no |
      'Bearer abc|$secret', // non-numeric id
      'Bearer 999|$secret', // unknown id
      'Bearer $id|${'0' * 64}', // wrong secret
      'Bearer $id|${secret.substring(1)}', // wrong length
      'Bearer $id|${secret.toUpperCase()}', // not lowercase hex
      'Bearer 99999999999999999999|$secret', // id past 64 bits
      'Bearer $token, Bearer $token', // comma
      'Basic x, Bearer $token',
      'Bearer $token extra',
    ];
    for (final c in cases) {
      final res = await send(app, 'GET', '/api/bookmarks', headers: {if (c != null) 'authorization': c});
      expect(res.status, 401, reason: '$c');
      expect(res.json, {'message': 'Unauthenticated.'});
    }
  });

  test('a token of the wrong shape is refused without the database', () async {
    final broken = testApp({'DATABASE_URL': 'postgres://nobody:pw@127.0.0.1:1/none_test'});
    final res = await send(broken, 'GET', '/api/bookmarks', headers: {'authorization': 'Bearer nope'});
    expect(res.status, 401);
    await broken.close();
  });

  test('the database holds the sha256 hash, not the secret; last_used_at is set', () async {
    final rows = await app.db.execute('SELECT token, last_used_at FROM personal_access_tokens');
    final secret = token.split('|').last;
    expect(rows.first[0], sha256.convert(utf8.encode(secret)).toString());
    expect(rows.first[0], isNot(contains(secret)));
    expect(rows.first[1], isNull);
    await status('Bearer $token');
    expect((await app.db.execute('SELECT last_used_at FROM personal_access_tokens')).first[0], isNotNull);
  });

  test('a token whose user is gone is a 401', () async {
    await app.db.execute('DELETE FROM users');
    expect(await status('Bearer $token'), 401);
  });
}
