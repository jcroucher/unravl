import 'dart:async';
import 'dart:io';

import 'http.dart';
import 'kernel.dart' show maxBodyBytes;

const maxHeaderBytes = 16 * 1024;

/// Serves [handle] with dart:io's HttpServer.
class Server {
  final Future<Response> Function(Request) handle;
  final HttpServer _server;

  Server._(this.handle, this._server) {
    _server.defaultResponseHeaders.clear();
    _server.listen((r) => _serve(r).catchError((Object _) {})); // a client that went away
  }

  static Future<Server> bind(Future<Response> Function(Request) handle, String host, int port) async =>
      Server._(handle, await HttpServer.bind(host, port, v6Only: false));

  int get port => _server.port;

  /// Stops accepting, lets requests in progress finish (idle connections are closed).
  Future<void> close() async {
    await _server.close();
  }

  Future<void> _serve(HttpRequest r) async {
    final headers = <String, String>{};
    var size = 0;
    r.headers.forEach((name, values) {
      headers[name] = values.join(', ');
      size += name.length + values.fold<int>(0, (n, v) => n + v.length + 4);
    });
    Response response;
    if (size > maxHeaderBytes) {
      response = Response.json(431, {'message': statusText(431)});
      r.response.persistentConnection = false;
    } else {
      // dart:io parses `//x` as host `x`; put the doubled slash back so it doesn't match a route.
      final path = r.uri.hasAuthority ? '//${r.uri.authority}${r.uri.path}' : r.uri.path;
      response = await handle(Request(r.method, r.uri.hasQuery ? '$path?${r.uri.query}' : path,
          headers: headers, bodyStream: r, contentLength: r.contentLength < 0 ? null : r.contentLength));
      if (response.status == 413) {
        r.response.persistentConnection = false;
        // A Content-Length over the cap was never read: don't wait for it.
        if (r.contentLength > maxBodyBytes) unawaited(r.listen(null).cancel());
      }
    }
    final out = r.response..statusCode = response.status;
    if (response.status == 422) out.reasonPhrase = 'Unprocessable Content'; // dart:io has no phrase for it
    if (response.status == 431) out.reasonPhrase = 'Request Header Fields Too Large';
    response.headers.forEach(out.headers.set);
    if (response.status == 431) {
      out.headers
        ..set('x-content-type-options', 'nosniff')
        ..set('x-frame-options', 'SAMEORIGIN');
    }
    out.contentLength = response.status == 204 ? 0 : int.parse(response.headers['content-length'] ?? '${response.body.length}');
    if (response.body.isNotEmpty) out.add(response.body);
    await out.close();
  }
}
