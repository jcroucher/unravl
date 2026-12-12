import 'http.dart';

typedef Handler = Future<Response> Function(Request request);
typedef Middleware = Handler Function(Handler next);

class Route {
  final String method;
  final String pattern;
  final Handler handler;
  final RegExp _regex;

  Route(this.method, this.pattern, this.handler) : _regex = _compile(pattern);

  static RegExp _compile(String pattern) => RegExp('^${pattern.replaceAllMapped(
        RegExp(r'\{(\w+)\}'),
        (m) => '(?<${m[1]}>[0-9]+)', // every {param} in this app is an id: ASCII digits only
      )}\$');

  Map<String, String>? match(String path) {
    final m = _regex.firstMatch(path);
    if (m == null) return null;
    return {for (final n in m.groupNames) n: m.namedGroup(n)!};
  }
}

/// A table of (method, pattern, handler), matched in order.
class Router {
  final List<Route> routes = [];

  void add(String method, String pattern, Handler handler, {List<Middleware> middleware = const []}) {
    var h = handler;
    for (final m in middleware.reversed) {
      h = m(h);
    }
    routes.add(Route(method, pattern, h));
  }

  /// The handler for [request] (params set), or an [HttpError] for 404/405, or OPTIONS' answer.
  Handler resolve(Request request) {
    final methods = <String>{};
    for (final route in routes) {
      final params = route.match(request.path);
      if (params == null) continue;
      methods.add(route.method);
      if (route.method == request.method || (request.method == 'HEAD' && route.method == 'GET')) {
        request.params = params;
        return route.handler;
      }
    }
    if (methods.isEmpty) throw HttpError(404);
    if (methods.contains('GET')) methods.add('HEAD');
    final allow = (methods.toList()..sort()).join(', ');
    if (request.method == 'OPTIONS') {
      return (_) async => Response(200, headers: {'allow': allow});
    }
    throw HttpError(405, null, {'allow': allow});
  }
}
