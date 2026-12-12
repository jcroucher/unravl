import '../../models/personal_access_token.dart';
import '../../support/database.dart';
import '../../support/http.dart';
import '../../support/router.dart';

final _bearer = RegExp(r'^bearer +(.*)$', caseSensitive: false);

/// The token guard: sets `request.user` or answers 401.
Middleware authenticate(Database db) => (Handler next) => (Request request) async {
      final token = bearerToken(request);
      final user = token == null ? null : await PersonalAccessToken.findUser(db, token);
      if (user == null) throw HttpError(401);
      request.user = user;
      return next(request);
    };

/// The token from `Authorization: Bearer <token>`; null for another scheme, or a token with a
/// space or a comma in it.
String? bearerToken(Request request) {
  final m = _bearer.firstMatch(request.header('authorization') ?? '');
  final token = m?[1]!.trim();
  if (token == null || token.isEmpty || token.contains(' ') || token.contains(',')) return null;
  return token;
}
