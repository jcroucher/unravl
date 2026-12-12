import '../support/database.dart';

class User {
  final int id;
  final String name;
  final String email;

  User(this.id, this.name, this.email);

  /// Emails are stored trimmed and lowercased, and looked up the same way.
  static String normaliseEmail(String email) => email.trim().toLowerCase();

  static Future<User?> find(Database db, int id) async {
    final rows = await db.execute('SELECT id, name, email FROM users WHERE id = @id', {'id': id});
    return rows.isEmpty ? null : User(rows.first[0] as int, rows.first[1] as String, rows.first[2] as String);
  }

  static Future<User?> findByEmail(Database db, String email) async {
    final rows = await db.execute(
        'SELECT id, name, email FROM users WHERE email = @email', {'email': normaliseEmail(email)});
    return rows.isEmpty ? null : User(rows.first[0] as int, rows.first[1] as String, rows.first[2] as String);
  }

  /// Null when the email is already taken.
  static Future<User?> create(Database db, String email, String name) async {
    final rows = await db.execute(
        "INSERT INTO users (name, email, created_at, updated_at) "
        "VALUES (@name, @email, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC') "
        'ON CONFLICT (email) DO NOTHING RETURNING id, name, email',
        {'name': name, 'email': normaliseEmail(email)});
    return rows.isEmpty ? null : User(rows.first[0] as int, rows.first[1] as String, rows.first[2] as String);
  }
}
