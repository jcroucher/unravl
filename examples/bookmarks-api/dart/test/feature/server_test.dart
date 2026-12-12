import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:app/bootstrap/app.dart';
import 'package:app/support/http.dart';
import 'package:app/support/server.dart';
import 'package:test/test.dart';

import '../helpers.dart';

/// The real dart:io server, over a socket: what in-process tests can't see.
void main() {
  late App app;
  late Server server;
  late String token;

  setUpAll(() async {
    app = testApp();
    await freshDatabase(app);
    token = (await userWithToken(app)).token;
    app.router.add('GET', '/slow', (_) async {
      await Future<void>.delayed(const Duration(milliseconds: 500));
      return Response.json(200, {'ok': true});
    });
    server = await Server.bind(app.handle, '::', 0);
  });
  tearDownAll(() async {
    await server.close();
    await app.close();
  });

  /// Sends raw bytes and returns the raw response.
  Future<String> raw(String request) async {
    final s = await Socket.connect('127.0.0.1', server.port); // IPv4 to a server on ::
    s.add(latin1.encode(request));
    final bytes = await s.fold<List<int>>([], (a, b) => a..addAll(b)).timeout(const Duration(seconds: 5));
    s.destroy();
    return utf8.decode(bytes, allowMalformed: true);
  }

  String get(String target, [String extra = '']) =>
      'GET $target HTTP/1.1\r\nHost: x\r\n${extra}Connection: close\r\n\r\n';

  test('/up over the wire, on :: reached over IPv4, with only our headers', () async {
    final res = await raw(get('/up'));
    expect(res, startsWith('HTTP/1.1 200'));
    expect(res.toLowerCase(), contains('x-content-type-options: nosniff'));
    expect(res.toLowerCase(), isNot(contains('x-xss-protection')));
  });

  test('HEAD has the GET headers and no body', () async {
    final res = await raw('HEAD /up HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n');
    expect(res, startsWith('HTTP/1.1 200'));
    expect(res.toLowerCase(), contains('content-length: '));
    expect(res.split('\r\n\r\n').last, isEmpty);
  });

  test('//x is a 404, not a redirect', () async {
    expect(await raw(get('//api/bookmarks', 'Accept: application/json\r\n')), startsWith('HTTP/1.1 404'));
    expect(await raw(get('//up')), startsWith('HTTP/1.1 404'));
  });

  test('a path with invalid UTF-8 or NUL is a 400', () async {
    expect(await raw(get('/api/%FF')), startsWith('HTTP/1.1 400'));
    expect(await raw(get('/up%00')), startsWith('HTTP/1.1 400'));
  });

  test('known dart:io limits: %ZZ and dot segments are rewritten before the app sees them', () async {
    // dart:io turns %ZZ into %25ZZ and /a/../b into /b; there is no raw request line to check.
    expect(await raw(get('/api/x/../../up')), startsWith('HTTP/1.1 200'));
    expect(await raw(get('/api/%ZZ')), startsWith('HTTP/1.1 404'));
  });

  test('a 422 has its reason phrase', () async {
    final res = await raw('POST /api/bookmarks HTTP/1.1\r\nHost: x\r\nContent-Length: 0\r\nAuthorization: Bearer $token\r\nConnection: close\r\n\r\n');
    expect(res, startsWith('HTTP/1.1 422 Unprocessable Content'));
  });

  test('oversized headers get a 431, never a 401', () async {
    final res = await raw(get('/api/bookmarks', 'Authorization: Bearer ${'a' * 20000}\r\n'));
    expect(res, startsWith('HTTP/1.1 431'));
    expect(res, contains('{"message":"Request Header Fields Too Large"}'));
  });

  test('a large Content-Length is a 413 before the body is read', () async {
    final res = await raw('POST /api/bookmarks HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\n'
        'Content-Length: 99999999\r\n\r\n{');
    expect(res, startsWith('HTTP/1.1 413'));
  });

  test('a chunked body over 2 MiB is a 413', () async {
    final client = HttpClient();
    final req = await client.post('127.0.0.1', server.port, '/api/bookmarks');
    req.headers.contentType = ContentType.json;
    req.bufferOutput = false;
    final chunk = List.filled(64 * 1024, 0x20);
    for (var i = 0; i < 33; i++) {
      req.add(chunk);
    }
    final res = await req.close().catchError((Object e) => throw e);
    expect(res.statusCode, 413);
    client.close(force: true);
  });

  test('shutdown lets a request in progress finish, then refuses new ones', () async {
    final local = await Server.bind(app.handle, '127.0.0.1', 0);
    final port = local.port;
    final client = HttpClient();
    final pending = client.get('127.0.0.1', port, '/slow').then((q) => q.close()).then((r) async {
      final body = await r.transform(utf8.decoder).join();
      return '${r.statusCode} $body';
    });
    await Future<void>.delayed(const Duration(milliseconds: 100));
    final closing = local.close();
    expect(await pending, '200 {"ok":true}');
    await closing.timeout(const Duration(seconds: 5));
    await expectLater(Socket.connect('127.0.0.1', port), throwsA(isA<SocketException>()));
    client.close(force: true);
  });
}
