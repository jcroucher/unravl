import 'package:app/config/config.dart';
import 'package:app/support/database.dart';
import 'package:app/support/log.dart';
import 'package:test/test.dart';

import '../helpers.dart';

void main() {
  DatabaseUrl parse(String url, [Map<String, String> env = const {}]) =>
      DatabaseUrl.parse(url, Config.fromMap({'APP_ENV': 'testing', ...env}));

  test('reads host, port, database, credentials, sslmode and timeouts', () {
    final u = parse('postgres://us%40er:p%2Bw@db.example.com:6543/my_db?sslmode=require&connect_timeout=3&statement_timeout=2s');
    expect(u.endpoint.host, 'db.example.com');
    expect(u.endpoint.port, 6543);
    expect(u.database, 'my_db');
    expect(u.endpoint.username, 'us@er');
    expect(u.endpoint.password, 'p+w');
    expect(u.sslmode, 'require');
    expect(u.connectTimeout, const Duration(seconds: 3));
    expect(u.statementTimeout, '2s');
  });

  test('defaults: prefer, 5s connect, 10s statement', () {
    final u = parse('postgres://u:p@h/db');
    expect(u.sslmode, 'prefer');
    expect(u.endpoint.port, 5432);
    expect(u.connectTimeout, const Duration(seconds: 5));
    expect(u.statementTimeout, '10s');
  });

  test('a + in the password is a space only on Laravel Cloud', () {
    expect(parse('postgres://u:a+b@h/db').endpoint.password, 'a+b');
    expect(parse('postgres://u:a+b@h/db', {'LARAVEL_CLOUD': '1'}).endpoint.password, 'a b');
    expect(parse('postgres://u:a+b@h/db', {'PORT': '8000'}).endpoint.password, 'a+b');
  });

  test('a malformed URL never shows the password', () {
    for (final url in ['postgres://u:s3cret@[bad/db', 'mysql://u:s3cret@h/db', 'postgres://u:s3cret%FF@h/db', 'postgres://u:s3cret@h/db?sslmode=nope']) {
      expect(() => parse(url), throwsA(isA<DatabaseConfigError>().having((e) => e.message, 'message', isNot(contains('s3cret')))));
    }
  });

  test('a malformed DATABASE_URL is a 500 with the password in no output', () async {
    final app = testApp({'DATABASE_URL': 'postgres://u:s3cret@[bad/db_test'});
    logged.clear();
    final res = await send(app, 'GET', '/api/bookmarks', headers: {'authorization': 'Bearer 1|${'a' * 64}'});
    expect(res.status, 500);
    expect(String.fromCharCodes(res.body), isNot(contains('s3cret')));
    expect(logged, isNotEmpty);
    expect(logged.join(), isNot(contains('s3cret')));
    await app.close();
  });

  test('an unreachable database answers 500 within the connect timeout', () async {
    final app = testApp({'DATABASE_URL': 'postgres://u:s3cret@10.255.255.1:5432/db_test?connect_timeout=1&sslmode=disable'});
    final watch = Stopwatch()..start();
    final res = await send(app, 'GET', '/api/bookmarks', headers: {'authorization': 'Bearer 1|${'a' * 64}'});
    expect(res.status, 500);
    expect(watch.elapsed, lessThan(const Duration(seconds: 10)));
    expect(logged.join(), isNot(contains('s3cret')));
    await app.close();
  });

  test('statement_timeout is set on pooled connections', () async {
    final app = testApp();
    expect((await app.db.execute('SHOW statement_timeout')).first[0], '10s');
    await app.close();
    final fromUrl = testApp({'DATABASE_URL': '$testDatabaseUrl?statement_timeout=1500'});
    expect((await fromUrl.db.execute('SHOW statement_timeout')).first[0], '1500ms');
    await fromUrl.close();
  });

  test('redact hides URL credentials', () {
    expect(redact('failed: postgres://user:pa@ss@host/db and more'), 'failed: postgres://[redacted]@host/db and more');
  });
}
