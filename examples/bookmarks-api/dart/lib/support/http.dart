import 'dart:convert';

import '../models/user.dart';

/// A request as the kernel sees it: the server adapter and the tests both build these.
class Request {
  final String method;

  /// The path as received, still percent-encoded.
  final String rawPath;

  /// The query string as received, still percent-encoded, without `?`.
  final String rawQuery;

  /// Header names lower-cased; repeated headers joined with ", ".
  final Map<String, String> headers;
  final int? contentLength;
  final Stream<List<int>> bodyStream;

  /// Set by the kernel.
  String path = '';
  Map<String, String> params = const {};
  List<int> body = const [];

  /// Set by the auth middleware.
  User? user;

  Request(this.method, String target,
      {Map<String, String>? headers, List<int>? body, Stream<List<int>>? bodyStream, int? contentLength})
      : rawPath = target.split('?').first,
        rawQuery = target.contains('?') ? target.substring(target.indexOf('?') + 1) : '',
        headers = {for (final e in (headers ?? {}).entries) e.key.toLowerCase(): e.value},
        bodyStream = bodyStream ?? Stream.value(body ?? const []),
        contentLength = contentLength ?? body?.length;

  String? header(String name) => headers[name.toLowerCase()];

  Map<String, Object?>? _query;

  /// Query parameters, decoded and normalised; 400 for malformed input.
  Map<String, Object?> query() => _query ??= parseQuery(rawQuery);

  Map<String, Object?>? _input;

  /// The JSON body as a normalised map (empty input for anything that isn't a JSON object).
  Map<String, Object?> input() => _input ??= parseJsonInput(header('content-type'), body);
}

class Response {
  int status;
  final Map<String, String> headers;
  List<int> body;

  Response(this.status, {Map<String, String>? headers, List<int>? body})
      : headers = headers ?? {},
        body = body ?? const [];

  /// JSON with keys in insertion order; `/` and non-ASCII written as themselves.
  factory Response.json(int status, Object? value) => Response(status,
      headers: {'content-type': 'application/json'}, body: utf8.encode(jsonEncode(value)));

  factory Response.html(int status, String html) =>
      Response(status, headers: {'content-type': 'text/html; charset=UTF-8'}, body: utf8.encode(html));

  Object? get json => jsonDecode(utf8.decode(body));
}

/// `abort(status, message)`: thrown anywhere, rendered by the kernel.
class HttpError implements Exception {
  final int status;
  final String message;
  final Map<String, String> headers;
  HttpError(this.status, [String? message, this.headers = const {}])
      : message = message ?? statusText(status);
  @override
  String toString() => 'HttpError($status, $message)';
}

class ValidationException implements Exception {
  final Map<String, List<String>> errors;
  ValidationException(this.errors);

  String get message {
    final all = errors.values.expand((m) => m).toList();
    final more = all.length - 1;
    return all.first + (more == 0 ? '' : ' (and $more more error${more == 1 ? '' : 's'})');
  }
}

String statusText(int status) => switch (status) {
      400 => 'Bad Request',
      401 => 'Unauthenticated.',
      403 => 'Forbidden',
      404 => 'Not Found',
      405 => 'Method Not Allowed',
      413 => 'The POST data is too large.',
      422 => 'Unprocessable Content',
      431 => 'Request Header Fields Too Large',
      _ => 'Server Error',
    };

/// Laravel's `expectsJson()`, plus "everything under /api/ is JSON".
bool wantsJson(String path, Map<String, String> headers) {
  if (path.startsWith('/api/')) return true;
  final preferred = _mostPreferred(headers['accept']);
  if (preferred != null && (preferred.contains('/json') || preferred.contains('+json'))) return true;
  final xhr = headers['x-requested-with'] == 'XMLHttpRequest';
  return xhr && (preferred == null || preferred == '*/*');
}

String? _mostPreferred(String? accept) {
  if (accept == null || accept.trim().isEmpty) return null;
  String? best;
  var bestQ = -1.0;
  for (final part in accept.split(',')) {
    final pieces = part.split(';');
    final type = pieces.first.trim().toLowerCase();
    if (type.isEmpty) continue;
    var q = 1.0;
    for (final p in pieces.skip(1)) {
      final kv = p.split('=');
      if (kv.first.trim().toLowerCase() == 'q') {
        q = kv.length == 2 ? (double.tryParse(kv[1].trim()) ?? 0) : 0;
      }
    }
    if (q > bestQ) {
      best = type;
      bestQ = q;
    }
  }
  return best;
}

/// The error response for [status], as JSON or as a small escaped HTML page.
Response errorResponse(bool json, int status, String message) {
  if (json) return Response.json(status, {'message': message});
  const esc = HtmlEscape();
  return Response.html(
      status,
      '<!DOCTYPE html><html><head><meta charset="utf-8"><title>${esc.convert(message)}</title></head>'
      '<body><h1>$status</h1><p>${esc.convert(message)}</p></body></html>\n');
}

/// `2026-12-09T01:23:01.000000Z`.
String isoTimestamp(DateTime t) {
  final u = t.toUtc();
  String two(int n) => n.toString().padLeft(2, '0');
  return '${u.year.toString().padLeft(4, '0')}-${two(u.month)}-${two(u.day)}'
      'T${two(u.hour)}:${two(u.minute)}:${two(u.second)}.000000Z';
}

/// Decodes a percent-encoded path; 400 for invalid UTF-8 or a NUL.
String decodePath(String raw) {
  final String decoded;
  try {
    decoded = Uri.decodeComponent(raw);
  } on Object {
    throw HttpError(400);
  }
  if (decoded.contains('\u0000')) throw HttpError(400);
  return decoded;
}

/// `a=1&b[]=x&b[]=y`: only `&` separates, last value wins, `name[]` makes a list,
/// values trimmed and empty values absent.
Map<String, Object?> parseQuery(String raw) {
  final out = <String, Object?>{};
  if (raw.isEmpty) return out;
  for (final pair in raw.split('&')) {
    if (pair.isEmpty) continue;
    final eq = pair.indexOf('=');
    final String key, value;
    try {
      key = Uri.decodeQueryComponent(eq < 0 ? pair : pair.substring(0, eq));
      value = eq < 0 ? '' : Uri.decodeQueryComponent(pair.substring(eq + 1));
    } on Object {
      throw HttpError(400);
    }
    if (key.contains('\u0000') || value.contains('\u0000')) throw HttpError(400);
    final v = normalise(value);
    if (key.endsWith('[]')) {
      final name = key.substring(0, key.length - 2);
      final list = out[name] is List ? out[name] as List : <Object?>[];
      if (v != null) list.add(v);
      out[name] = list;
    } else if (v != null) {
      out[key] = v;
    } else {
      out.remove(key);
    }
  }
  return out;
}

/// The body as input: JSON when Content-Type mentions json, otherwise empty input.
Map<String, Object?> parseJsonInput(String? contentType, List<int> body) {
  if (contentType == null || !contentType.toLowerCase().contains('json')) return {};
  final String text;
  try {
    text = utf8.decode(body);
  } on FormatException {
    throw HttpError(400, 'The request body is not valid JSON.');
  }
  if (text.trim().isEmpty) return {};
  final Object? value;
  try {
    value = jsonDecode(text);
  } on FormatException {
    throw HttpError(400, 'The request body is not valid JSON.');
  }
  if (_hasLoneSurrogate(text)) throw HttpError(400, 'The request body is not valid JSON.');
  if (_hasNul(value)) throw HttpError(400);
  if (value is! Map) return {};
  return (normalise(value) as Map).cast<String, Object?>();
}

/// `jsonDecode` turns `"\ud800"` into U+FFFD; find such escapes in the (valid) JSON text.
bool _hasLoneSurrogate(String text) {
  int? unit(int i) => (i + 6 <= text.length && text[i] == '\\' && text[i + 1] == 'u')
      ? int.tryParse(text.substring(i + 2, i + 6), radix: 16)
      : null;
  for (var i = 0; i < text.length; i++) {
    if (text[i] != '\\') continue;
    final u = unit(i);
    if (u == null) {
      i++; // skip the escaped character
      continue;
    }
    if (u >= 0xDC00 && u <= 0xDFFF) return true;
    if (u >= 0xD800 && u <= 0xDBFF) {
      final low = unit(i + 6);
      if (low == null || low < 0xDC00 || low > 0xDFFF) return true;
      i += 6;
    }
    i += 5;
  }
  return false;
}

bool _hasNul(Object? v) => switch (v) {
      String s => s.contains('\u0000'),
      List l => l.any(_hasNul),
      Map m => m.entries.any((e) => _hasNul(e.key) || _hasNul(e.value)),
      _ => false,
    };

final _edges = RegExp(r'^[\s​‎﻿]+|[\s​‎﻿]+$', unicode: true);

/// TrimStrings + ConvertEmptyStringsToNull, recursively.
Object? normalise(Object? v) => switch (v) {
      String s => s.replaceAll(_edges, '').isEmpty ? null : s.replaceAll(_edges, ''),
      List l => l.map(normalise).toList(),
      Map m => {for (final e in m.entries) e.key as String: normalise(e.value)},
      _ => v,
    };
