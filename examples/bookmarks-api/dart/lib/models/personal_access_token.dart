import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';

import '../support/database.dart';
import 'user.dart';

/// Sanctum-shaped tokens: shown once as `<id>|<secret>`, stored as sha256(secret).
class PersonalAccessToken {
  static final _shape = RegExp(r'^([0-9]+)\|([0-9a-f]{64})$');

  /// Issues a token for [user]; returns the plain `<id>|<secret>`, which is never stored.
  static Future<String> issue(Database db, User user, String name) async {
    final random = Random.secure();
    final secret = List.generate(32, (_) => random.nextInt(256))
        .map((b) => b.toRadixString(16).padLeft(2, '0'))
        .join();
    final rows = await db.execute(
        "INSERT INTO personal_access_tokens (user_id, name, token, created_at) "
        "VALUES (@user, @name, @token, now() AT TIME ZONE 'UTC') RETURNING id",
        {'user': user.id, 'name': name, 'token': sha256.convert(utf8.encode(secret)).toString()});
    return '${rows.first[0]}|$secret';
  }

  /// The token's user, or null. A token of the wrong shape never reaches the database.
  static Future<User?> findUser(Database db, String token) async {
    final m = _shape.firstMatch(token);
    final id = m == null ? null : int.tryParse(m[1]!);
    if (id == null) return null;
    final rows = await db.execute('SELECT user_id, token FROM personal_access_tokens WHERE id = @id', {'id': id});
    if (rows.isEmpty) return null;
    final stored = Digest(_hexBytes(rows.first[1] as String));
    // Digest's == compares in constant time.
    if (sha256.convert(utf8.encode(m![2]!)) != stored) return null;
    final user = await User.find(db, rows.first[0] as int);
    if (user != null) {
      await db.execute("UPDATE personal_access_tokens SET last_used_at = now() AT TIME ZONE 'UTC' WHERE id = @id",
          {'id': id});
    }
    return user;
  }

  static List<int> _hexBytes(String hex) =>
      [for (var i = 0; i + 1 < hex.length; i += 2) int.parse(hex.substring(i, i + 2), radix: 16)];
}
