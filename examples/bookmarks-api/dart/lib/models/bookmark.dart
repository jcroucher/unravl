import 'dart:convert';

import 'package:postgres/postgres.dart';

import '../support/database.dart';
import '../support/http.dart';

class Bookmark {
  final int id;
  final String url;
  final String? title;
  final List<String> tags;
  final DateTime createdAt;

  Bookmark(this.id, this.url, this.title, this.tags, this.createdAt);

  static const _columns = 'id, url, title, tags, created_at';

  static Bookmark _fromRow(ResultRow r) => Bookmark(r[0] as int, r[1] as String, r[2] as String?,
      (r[3] as List).cast<String>(), r[4] as DateTime);

  /// The user's bookmarks, newest first, optionally only those with [tag].
  static Future<List<Bookmark>> forUser(Database db, int userId, {String? tag}) async {
    final rows = await db.execute(
        'SELECT $_columns FROM bookmarks WHERE user_id = @user'
        '${tag == null ? '' : ' AND tags @> CAST(@tag AS jsonb)'} ORDER BY created_at DESC, id DESC',
        {'user': userId, if (tag != null) 'tag': jsonEncode([tag])});
    return rows.map(_fromRow).toList();
  }

  static Future<Bookmark> create(Database db, int userId, String url, String? title, List<String> tags) async {
    final rows = await db.execute(
        'INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at) '
        "VALUES (@user, @url, @title, CAST(@tags AS jsonb), now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC') "
        'RETURNING $_columns',
        {'user': userId, 'url': url, 'title': title, 'tags': jsonEncode(tags)});
    return _fromRow(rows.first);
  }

  /// Deletes the bookmark only if [userId] owns it; false when there was nothing to delete.
  static Future<bool> deleteOwned(Database db, int id, int userId) async {
    final result = await db.execute('DELETE FROM bookmarks WHERE id = @id AND user_id = @user', {'id': id, 'user': userId});
    return result.affectedRows > 0;
  }

  /// The API resource: fields in this order.
  Map<String, Object?> toJson() =>
      {'id': id, 'url': url, 'title': title, 'tags': tags, 'created_at': isoTimestamp(createdAt)};
}
