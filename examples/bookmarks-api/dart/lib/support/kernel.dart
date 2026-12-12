import 'dart:async';

import 'http.dart';
import 'log.dart';
import 'router.dart';

const maxBodyBytes = 2 * 1024 * 1024;
const requestTimeLimit = Duration(seconds: 30);

/// The HTTP kernel: path → route (404/405/OPTIONS) → body size (413) → route middleware and
/// action, with every error turned into a response in one place.
class Kernel {
  final Router router;
  final Log log;
  final bool debug;

  Kernel(this.router, this.log, {required this.debug});

  Future<Response> handle(Request request) async {
    var json = wantsJson(request.rawPath, request.headers);
    Response response;
    try {
      request.path = _clean(decodePath(request.rawPath));
      json = wantsJson(request.path, request.headers);
      final handler = router.resolve(request);
      request.body = await _readBody(request);
      response = await handler(request).timeout(requestTimeLimit);
    } on HttpError catch (e) {
      response = errorResponse(json, e.status, e.message)..headers.addAll(e.headers);
    } on ValidationException catch (e) {
      response = Response.json(422, {'message': e.message, 'errors': e.errors});
    } catch (e, stack) {
      log.error('$e\n$stack');
      response = errorResponse(json, 500, debug ? '$e' : 'Server Error');
    }
    response.headers['x-content-type-options'] = 'nosniff';
    response.headers['x-frame-options'] = 'SAMEORIGIN';
    if (response.status != 204) response.headers['content-length'] = '${response.body.length}';
    if (request.method == 'HEAD') response.body = const [];
    return response;
  }

  /// Trailing slashes are ignored, however many.
  String _clean(String path) {
    var p = path;
    while (p.length > 1 && p.endsWith('/')) {
      p = p.substring(0, p.length - 1);
    }
    return p;
  }

  Future<List<int>> _readBody(Request request) async {
    if ((request.contentLength ?? 0) > maxBodyBytes) throw HttpError(413);
    final bytes = <int>[];
    await for (final chunk in request.bodyStream) {
      bytes.addAll(chunk);
      if (bytes.length > maxBodyBytes) throw HttpError(413);
    }
    return bytes;
  }
}
