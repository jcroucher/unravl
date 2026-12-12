import 'dart:async';
import 'dart:io';

import '../bootstrap/app.dart';
import '../models/personal_access_token.dart';
import '../models/user.dart';
import '../support/migrator.dart';
import '../support/server.dart';

/// A console failure: printed to stderr, exit code 1.
class CommandError implements Exception {
  final String message;
  CommandError(this.message);
  @override
  String toString() => message;
}

typedef Command = Future<void> Function(App app, List<String> args, void Function(String) out);

const _usage = {
  'serve': 'serve',
  'migrate': 'migrate [--force]',
  'migrate:fresh': 'migrate:fresh [--force]',
  'migrate:rollback': 'migrate:rollback [--force]',
  'user:create': 'user:create <email> <name>',
  'token:create': 'token:create <email> [name]',
  'list': 'list',
};

final Map<String, Command> commands = {
  'serve': (app, args, out) => serve(app, out),
  'migrate': (app, args, out) => _migration(app, args, out, (m) => m.migrate()),
  'migrate:fresh': (app, args, out) => _migration(app, args, out, (m) => m.fresh()),
  'migrate:rollback': (app, args, out) => _migration(app, args, out, (m) => m.rollback()),
  'user:create': userCreate,
  'token:create': tokenCreate,
  'list': (app, args, out) async {
    out('Available commands:');
    for (final u in _usage.values) {
      out('  $u');
    }
  },
};

/// Runs a command; returns the exit code.
Future<int> runCommand(App app, List<String> argv,
    {void Function(String) out = _stdout, void Function(String) err = _stderr}) async {
  final name = argv.first;
  final command = commands[name];
  if (command == null) {
    err('Command "$name" is not defined.');
    return 1;
  }
  try {
    await command(app, argv.skip(1).toList(), out);
    return 0;
  } on CommandError catch (e) {
    err(e.message);
  } catch (e) {
    app.log.error(e); // redacted
  }
  return 1;
}

List<String> _positional(List<String> args) => args.where((a) => !a.startsWith('--')).toList();

Never _usageError(String name) => throw CommandError('Usage: ./app ${_usage[name]}');

Future<void> _migration(App app, List<String> args, void Function(String) out,
    Future<void> Function(Migrator m) run) async {
  if (app.config.isProduction && !args.contains('--force')) {
    throw CommandError('Application in production. Use --force to run.');
  }
  await run(Migrator(app.db, out: out));
}

Future<void> userCreate(App app, List<String> args, void Function(String) out) async {
  final a = _positional(args);
  if (a.length != 2) _usageError('user:create');
  final email = User.normaliseEmail(a[0]);
  final name = a[1].trim();
  if (!RegExp(r'^[^\s@]+@[^\s@]+$').hasMatch(email)) {
    throw CommandError('The email field must be a valid email address.');
  }
  if (email.length > 255) throw CommandError('The email field must not be greater than 255 characters.');
  if (name.isEmpty) throw CommandError('The name field is required.');
  if (name.runes.length > 255) throw CommandError('The name field must not be greater than 255 characters.');
  final user = await User.create(app.db, email, name);
  if (user == null) throw CommandError('The email has already been taken.');
  out('User created: ${user.email} (id ${user.id})');
}

Future<void> tokenCreate(App app, List<String> args, void Function(String) out) async {
  final a = _positional(args);
  if (a.isEmpty || a.length > 2) _usageError('token:create');
  final user = await User.findByEmail(app.db, a[0]);
  if (user == null) throw CommandError('No user with email ${User.normaliseEmail(a[0])}.');
  final name = a.length == 2 && a[1].trim().isNotEmpty ? a[1].trim() : 'cli';
  final token = await PersonalAccessToken.issue(app.db, user, name);
  out('Token: $token');
  out('Copy it now: it will not be shown again.');
}

/// Serves until SIGTERM or SIGINT, then finishes requests in progress and exits.
Future<void> serve(App app, void Function(String) out) async {
  final server = await Server.bind(app.handle, app.config.host, app.config.port);
  out('Serving on http://${app.config.host.contains(':') ? '[${app.config.host}]' : app.config.host}:${server.port}');
  final stop = Completer<void>();
  final subs = [ProcessSignal.sigterm.watch().listen((_) { if (!stop.isCompleted) stop.complete(); }),
    ProcessSignal.sigint.watch().listen((_) { if (!stop.isCompleted) stop.complete(); })];
  await stop.future;
  for (final s in subs) {
    await s.cancel();
  }
  out('Shutting down');
  await server.close().timeout(app.config.shutdownTimeout, onTimeout: () {});
  await app.close();
}

void _stdout(String line) => stdout.writeln(line);
void _stderr(String line) => stderr.writeln(line);
