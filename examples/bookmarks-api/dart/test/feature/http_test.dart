import 'package:app/bootstrap/app.dart';
import 'package:app/support/http.dart';
import 'package:test/test.dart';

import '../helpers.dart';

void main() {
  late App app;

  setUpAll(() => app = testApp());
  tearDownAll(() => app.close());

  test('GET /up is 200 with no auth, no database, whatever the query', () async {
    final broken = testApp({'DATABASE_URL': 'postgres://nobody:pw@127.0.0.1:1/none_test'});
    for (final target in ['/up', '/up?x=%FF', '/up?%ZZ', '/up/']) {
      final res = await send(broken, 'GET', target, headers: {'authorization': 'Bearer junk', 'content-type': 'application/json'});
      expect(res.status, 200, reason: target);
    }
    expect((await send(broken, 'HEAD', '/up')).status, 200);
    expect((await send(broken, 'POST', '/up')).headers['allow'], 'GET, HEAD');
    await broken.close();
  });

  test('every response carries nosniff and X-Frame-Options', () async {
    for (final r in [await send(app, 'GET', '/up'), await send(app, 'GET', '/nope'), await send(app, 'GET', '/api/bookmarks')]) {
      expect(r.headers['x-content-type-options'], 'nosniff');
      expect(r.headers['x-frame-options'], 'SAMEORIGIN');
    }
  });

  test('unknown path is 404: JSON under /api/, HTML for browsers elsewhere', () async {
    final api = await send(app, 'GET', '/api/nope', headers: {'accept': 'text/html'});
    expect(api.status, 404);
    expect(api.json, {'message': 'Not Found'});
    final page = await send(app, 'GET', '/nope', headers: {'accept': 'text/html'});
    expect(page.status, 404);
    expect(page.headers['content-type'], startsWith('text/html'));
    expect(String.fromCharCodes(page.body), contains('Not Found'));
    final none = await send(app, 'GET', '/nope');
    expect(none.headers['content-type'], startsWith('text/html'));
    final json = await send(app, 'GET', '/nope', headers: {'accept': 'application/json'});
    expect(json.json, {'message': 'Not Found'});
  });

  test('doubled slashes and case make a different path', () async {
    expect((await send(app, 'GET', '//api/bookmarks')).status, 404);
    expect((await send(app, 'GET', '/API/bookmarks')).status, 404);
    expect((await send(app, 'GET', '/api//bookmarks')).status, 404);
  });

  test('a malformed path is a 400', () async {
    for (final path in ['/api/%FF', '/api/bookmarks%00', '/api/x%C3']) {
      final res = await send(app, 'GET', path);
      expect(res.status, 400, reason: path);
      expect(res.json, {'message': 'Bad Request'});
    }
    final html = await send(app, 'GET', '/x%FF', headers: {'accept': 'text/html'});
    expect(html.status, 400);
    expect(html.headers['content-type'], startsWith('text/html'));
  });

  test('wantsJson follows Laravel', () {
    bool w(Map<String, String> h, [String path = '/x']) => wantsJson(path, h);
    expect(w({'accept': 'application/json'}), isTrue);
    expect(w({'accept': 'application/vnd.api+json'}), isTrue);
    expect(w({'accept': 'text/html, application/json'}), isFalse);
    expect(w({'accept': 'text/html;q=0.5, application/json'}), isTrue);
    expect(w({'accept': 'text/html;q=abc, application/json;q=0.1'}), isTrue);
    expect(w({'accept': 'application/json;q=0, text/html;q=0'}), isTrue);
    expect(w({'x-requested-with': 'XMLHttpRequest'}), isTrue);
    expect(w({'x-requested-with': 'XMLHttpRequest', 'accept': '*/*'}), isTrue);
    expect(w({'x-requested-with': 'XMLHttpRequest', 'accept': 'text/html'}), isFalse);
    expect(w({}), isFalse);
    expect(w({}, '/api/x'), isTrue);
  });

  test('an unexpected error is a 500 with no details, logged', () async {
    final local = testApp();
    local.router.add('GET', '/boom', (_) async => throw StateError('secret internals'));
    logged.clear();
    final res = await send(local, 'GET', '/boom', headers: {'accept': 'application/json'});
    expect(res.status, 500);
    expect(res.json, {'message': 'Server Error'});
    expect(logged.join(), contains('secret internals'));
    await local.close();
  });

  test('HTML error pages escape what they show', () {
    final res = errorResponse(false, 500, '<script>x</script>');
    expect(String.fromCharCodes(res.body), isNot(contains('<script>')));
  });
}
