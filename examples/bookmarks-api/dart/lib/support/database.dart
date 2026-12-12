import 'package:postgres/postgres.dart';

import '../config/config.dart';

/// Thrown for an unusable DATABASE_URL; its message never contains the URL.
class DatabaseConfigError implements Exception {
  final String message;
  DatabaseConfigError(this.message);
  @override
  String toString() => message;
}

/// What the app needs from DATABASE_URL, parsed with Dart's URL parser.
class DatabaseUrl {
  final Endpoint endpoint;
  final String sslmode;
  final Duration connectTimeout;
  final String statementTimeout;

  DatabaseUrl(this.endpoint, this.sslmode, this.connectTimeout, this.statementTimeout);

  String get database => endpoint.database;

  factory DatabaseUrl.parse(String url, Config config) {
    var source = url;
    if (config.laravelCloud) {
      // On Laravel Cloud a '+' in the user or password means a space.
      final m = RegExp(r'^([^:/]+://)([^@/]*)@').firstMatch(source);
      if (m != null) source = '${m[1]}${m[2]!.replaceAll('+', '%20')}@${source.substring(m.end)}';
    }
    final Uri uri;
    final String? user, password;
    try {
      uri = Uri.parse(source);
      final info = uri.userInfo;
      final colon = info.indexOf(':');
      user = info.isEmpty ? null : Uri.decodeComponent(colon < 0 ? info : info.substring(0, colon));
      password = colon < 0 ? null : Uri.decodeComponent(info.substring(colon + 1));
    } on Object {
      throw DatabaseConfigError('DATABASE_URL is not a valid URL.');
    }
    if (uri.scheme != 'postgres' && uri.scheme != 'postgresql') {
      throw DatabaseConfigError('DATABASE_URL must start with postgres://.');
    }
    final q = uri.queryParameters;
    final sslmode = q['sslmode'] ?? 'prefer';
    if (!const {'disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full'}.contains(sslmode)) {
      throw DatabaseConfigError('DATABASE_URL has an unknown sslmode.');
    }
    final connect = int.tryParse(q['connect_timeout'] ?? '');
    return DatabaseUrl(
      Endpoint(
        host: uri.host.isEmpty ? 'localhost' : uri.host,
        port: uri.hasPort ? uri.port : 5432,
        database: uri.pathSegments.isEmpty ? 'postgres' : uri.pathSegments.first,
        username: user,
        password: password,
      ),
      sslmode,
      connect != null && connect > 0 ? Duration(seconds: connect) : config.dbConnectTimeout,
      q['statement_timeout'] ?? '${config.dbStatementTimeout.inSeconds}s',
    );
  }
}

/// One lazily opened pool. Nothing connects until the first query.
class Database {
  final Config config;
  DatabaseUrl? _url;
  SslMode? _ssl;
  Pool? _pool;

  Database(this.config);

  DatabaseUrl get url {
    final raw = config.databaseUrl;
    if (raw == null) throw DatabaseConfigError('DATABASE_URL is not set.');
    return _url ??= DatabaseUrl.parse(raw, config);
  }

  Future<Pool> get pool async {
    if (_pool != null) return _pool!;
    final settings = await _settings();
    return _pool ??= Pool.withEndpoints([url.endpoint],
        settings: PoolSettings(
          maxConnectionCount: config.dbMaxConnections,
          connectTimeout: settings.connectTimeout,
          sslMode: settings.sslMode,
          onOpen: settings.onOpen,
          resetSession: false, // keeps the statement_timeout set in onOpen
        ));
  }

  Future<Result> execute(String sql, [Map<String, Object?> params = const {}]) async =>
      (await pool).execute(Sql.named(sql), parameters: params);

  Future<R> transaction<R>(Future<R> Function(TxSession tx) fn) async => (await pool).runTx(fn);

  /// A connection of its own (for the migration lock), not one from the pool.
  Future<Connection> open() async => Connection.open(url.endpoint, settings: await _settings());

  Future<void> close() async {
    await _pool?.close();
    _pool = null;
  }

  Future<ConnectionSettings> _settings() async {
    final u = url;
    _ssl ??= await _sslMode(u);
    return ConnectionSettings(
      sslMode: _ssl,
      connectTimeout: u.connectTimeout,
      onOpen: (c) async {
        await c.execute(Sql.named("SELECT set_config('statement_timeout', @v, false)"),
            parameters: {'v': u.statementTimeout});
      },
    );
  }

  /// The driver has no `prefer` (or `allow`): try TLS, fall back to plain only when the server
  /// says it has none, as libpq does.
  Future<SslMode> _sslMode(DatabaseUrl u) async {
    switch (u.sslmode) {
      case 'disable':
        return SslMode.disable;
      case 'require':
        return SslMode.require;
      case 'verify-ca' || 'verify-full':
        return SslMode.verifyFull;
    }
    try {
      final c = await Connection.open(u.endpoint,
          settings: ConnectionSettings(sslMode: SslMode.require, connectTimeout: u.connectTimeout));
      await c.close();
      return SslMode.require;
    } on PgException catch (e) {
      if (e.message.contains('does not support SSL')) return SslMode.disable;
      rethrow;
    }
  }
}
