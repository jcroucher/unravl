import 'package:postgres/postgres.dart';

import '../database/migrations.g.dart' as embedded;
import 'database.dart';

/// A migration: its file name, and the SQL of its `-- up` and `-- down` sections.
typedef Migration = ({String name, String up, String down});

const _lockKey = 727372; // any constant: one advisory lock for this app's migrations

/// migrate, migrate:rollback and migrate:fresh, under a Postgres advisory lock held on one
/// dedicated connection.
class Migrator {
  final Database db;
  final List<Migration> migrations;
  final void Function(String line) out;

  Migrator(this.db, {List<Migration>? migrations, required this.out})
      : migrations = migrations ?? embedded.migrations;

  Future<void> migrate() => _locked(_migrate);

  Future<void> rollback() => _locked((c) async {
        await _ensureTable(c);
        final rows = await c.execute(
            'SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY id DESC');
        if (rows.isEmpty) return out('Nothing to rollback.');
        for (final row in rows) {
          final name = row[0] as String;
          final m = migrations.firstWhere((m) => m.name == name);
          await c.runTx((tx) async {
            await tx.execute(m.down, queryMode: QueryMode.simple);
            await tx.execute(Sql.named('DELETE FROM migrations WHERE migration = @m'), parameters: {'m': name});
          });
          out('Rolled back: $name');
        }
      });

  Future<void> fresh() => _locked((c) async {
        final tables = await c.execute('SELECT tablename FROM pg_tables WHERE schemaname = current_schema()');
        for (final t in tables) {
          // Identifier from the catalogue, quoted; never from input.
          await c.execute('DROP TABLE IF EXISTS "${(t[0] as String).replaceAll('"', '""')}" CASCADE');
        }
        out('Dropped all tables.');
        await _migrate(c);
      });

  Future<void> _migrate(Connection c) async {
    await _ensureTable(c);
    final ran = {for (final r in await c.execute('SELECT migration FROM migrations')) r[0] as String};
    final pending = migrations.where((m) => !ran.contains(m.name)).toList()
      ..sort((a, b) => a.name.compareTo(b.name));
    if (pending.isEmpty) return out('Nothing to migrate.');
    final batch = ((await c.execute('SELECT COALESCE(MAX(batch), 0) FROM migrations')).first[0] as int) + 1;
    for (final m in pending) {
      await c.runTx((tx) async {
        await tx.execute(m.up, queryMode: QueryMode.simple);
        await tx.execute(Sql.named('INSERT INTO migrations (migration, batch) VALUES (@m, @b)'),
            parameters: {'m': m.name, 'b': batch});
      });
      out('Migrated: ${m.name}');
    }
  }

  Future<void> _ensureTable(Connection c) => c.execute(
      'CREATE TABLE IF NOT EXISTS migrations (id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)');

  Future<void> _locked(Future<void> Function(Connection c) work) async {
    final c = await db.open();
    try {
      // Waiting for the lock is exempt from the statement timeout; restore it afterwards.
      final previous = (await c.execute('SHOW statement_timeout')).first[0] as String;
      await c.execute('SET statement_timeout = 0');
      await c.execute('SELECT pg_advisory_lock($_lockKey)', timeout: const Duration(days: 1));
      await c.execute(Sql.named("SELECT set_config('statement_timeout', @v, false)"),
          parameters: {'v': previous});
      try {
        await work(c);
      } finally {
        await c.execute('SELECT pg_advisory_unlock($_lockKey)');
      }
    } finally {
      await c.close();
    }
  }
}

/// Splits a migration file into its `-- up` and `-- down` sections.
Migration parseMigration(String name, String sql) {
  final down = sql.indexOf(RegExp(r'^-- down\s*$', multiLine: true));
  final upStart = sql.indexOf(RegExp(r'^-- up\s*$', multiLine: true));
  if (upStart < 0 || down < upStart) throw FormatException('$name needs "-- up" then "-- down"');
  return (
    name: name,
    up: sql.substring(sql.indexOf('\n', upStart) + 1, down).trim(),
    down: sql.substring(sql.indexOf('\n', down) + 1).trim(),
  );
}
