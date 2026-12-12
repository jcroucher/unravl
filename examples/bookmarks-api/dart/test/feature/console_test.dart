import 'package:app/bootstrap/app.dart';
import 'package:app/console/commands.dart';
import 'package:app/support/migrator.dart';
import 'package:test/test.dart';

import '../helpers.dart';

void main() {
  late App app;
  final out = <String>[];
  final err = <String>[];

  setUpAll(() => app = testApp());
  tearDownAll(() => app.close());
  setUp(() async {
    await freshDatabase(app);
    out.clear();
    err.clear();
  });

  Future<int> artisan(App app, List<String> argv) => runCommand(app, argv, out: out.add, err: err.add);

  test('user:create stores a trimmed, lowercased email', () async {
    expect(await artisan(app, ['user:create', ' Ann@Example.COM ', 'Ann Smith']), 0);
    expect(out.single, startsWith('User created: ann@example.com'));
    final rows = await app.db.execute('SELECT email, name FROM users');
    expect(rows.first.toList(), ['ann@example.com', 'Ann Smith']);
  });

  test('user:create refuses a duplicate email in any case, and a bad email', () async {
    await artisan(app, ['user:create', 'ann@example.com', 'Ann']);
    expect(await artisan(app, ['user:create', 'ANN@example.com', 'Other']), 1);
    expect(err.last, 'The email has already been taken.');
    expect(await artisan(app, ['user:create', 'not-an-email', 'Ann']), 1);
    expect(err.last, 'The email field must be a valid email address.');
    expect(await artisan(app, ['user:create', 'b@example.com', '  ']), 1);
    expect(err.last, 'The name field is required.');
  });

  test('missing arguments print the usage line and exit 1', () async {
    expect(await artisan(app, ['user:create', 'ann@example.com']), 1);
    expect(err.last, 'Usage: ./app user:create <email> <name>');
    expect(await artisan(app, ['token:create']), 1);
    expect(err.last, 'Usage: ./app token:create <email> [name]');
  });

  test('token:create prints the token once, on its own line, and it works', () async {
    await artisan(app, ['user:create', 'ann@example.com', 'Ann']);
    expect(await artisan(app, ['token:create', 'ANN@example.com']), 0);
    final line = out.firstWhere((l) => l.startsWith('Token: '));
    expect(line, matches(RegExp(r'^Token: \d+\|[0-9a-f]{64}$')));
    expect(out.last, contains('not be shown again'));
    final res = await send(app, 'GET', '/api/bookmarks', token: line.substring(7));
    expect(res.status, 200);
    final name = await app.db.execute('SELECT name FROM personal_access_tokens');
    expect(name.first[0], 'cli');
  });

  test('token:create for an unknown email fails', () async {
    expect(await artisan(app, ['token:create', 'who@example.com']), 1);
    expect(err.last, 'No user with email who@example.com.');
  });

  test('list exits 0; an unknown command exits 1', () async {
    expect(await artisan(app, ['list']), 0);
    expect(out.join('\n'), contains('user:create <email> <name>'));
    expect(await artisan(app, ['nope']), 1);
    expect(err.last, 'Command "nope" is not defined.');
  });

  test('migrate twice does nothing the second time; rollback then migrate', () async {
    expect(await artisan(app, ['migrate']), 0);
    expect(out.last, 'Nothing to migrate.');
    expect(await artisan(app, ['migrate:rollback']), 0);
    expect(out.where((l) => l.startsWith('Rolled back: ')), hasLength(3));
    final tables = await app.db.execute("SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'migrations'");
    expect(tables.first[0], 0);
    expect(await artisan(app, ['migrate']), 0);
    expect(out.where((l) => l.startsWith('Migrated: ')), hasLength(3));
  });

  test('a new migration runs in the next batch; rollback undoes only that batch', () async {
    final extra = (name: '2099_01_01_000000_create_notes_table', up: 'CREATE TABLE notes (id INT)', down: 'DROP TABLE notes');
    final m = Migrator(app.db, migrations: [...Migrator(app.db, out: (_) {}).migrations, extra], out: out.add);
    await m.migrate();
    expect(out.last, 'Migrated: ${extra.name}');
    final batches = await app.db.execute('SELECT migration, batch FROM migrations ORDER BY id');
    expect(batches.last.toList(), [extra.name, 2]);
    await m.rollback();
    expect(out.last, 'Rolled back: ${extra.name}');
    expect((await app.db.execute('SELECT count(*) FROM migrations')).first[0], 3);
  });

  test('in production, migrate commands refuse without --force', () async {
    final prod = testApp({'APP_ENV': 'production'});
    for (final c in ['migrate', 'migrate:fresh', 'migrate:rollback']) {
      expect(await artisan(prod, [c]), 1, reason: c);
      expect(err.last, 'Application in production. Use --force to run.');
    }
    expect(await artisan(prod, ['migrate', '--force']), 0);
    expect(out.last, 'Nothing to migrate.');
    await prod.close();
  });

  test('migration files split into up and down', () {
    final m = parseMigration('x', '-- up\nCREATE TABLE a (id INT);\n\n-- down\nDROP TABLE a;\n');
    expect(m.up, 'CREATE TABLE a (id INT);');
    expect(m.down, 'DROP TABLE a;');
  });
}
