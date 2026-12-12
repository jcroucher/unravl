import 'dart:convert';
import 'dart:io';

import 'package:app/bootstrap/app.dart';
import 'package:app/config/config.dart';
import 'package:app/models/personal_access_token.dart';
import 'package:app/models/user.dart';
import 'package:app/support/http.dart';
import 'package:app/support/log.dart';
import 'package:app/support/migrator.dart';

final testDatabaseUrl =
    Platform.environment['DATABASE_URL'] ?? 'postgres://postgres:secret@127.0.0.1:5432/app_test';

/// Log lines written during a test (expected errors are kept out of the output).
final logged = <String>[];

/// The app as bootstrap builds it, with testing config and the test database.
App testApp([Map<String, String> extra = const {}]) => App.create(
    Config.fromMap({'APP_ENV': 'testing', 'APP_DEBUG': 'false', 'DATABASE_URL': testDatabaseUrl, ...extra}),
    log: Log('testing', write: logged.add));

/// Drops every table and migrates; refuses any database not named `*_test`.
Future<void> freshDatabase(App app) async {
  if (!app.db.url.database.endsWith('_test')) {
    throw StateError('Refusing to reset ${app.db.url.database}: not a _test database');
  }
  await Migrator(app.db, out: (_) {}).fresh();
}

/// Sends a request in-process. [json] is encoded as the body with a JSON content type.
Future<Response> send(App app, String method, String target,
    {Object? json, String? token, Map<String, String> headers = const {}, List<int>? body}) {
  return app.handle(Request(method, target,
      headers: {
        if (json != null) 'content-type': 'application/json',
        if (token != null) 'authorization': 'Bearer $token',
        ...headers,
      },
      body: body ?? (json == null ? null : utf8.encode(jsonEncode(json)))));
}

/// actingAs: a new user and a token for them.
Future<({User user, String token})> userWithToken(App app, [String email = 'ann@example.com']) async {
  final user = (await User.create(app.db, email, 'Test User'))!;
  return (user: user, token: await PersonalAccessToken.issue(app.db, user, 'test'));
}
