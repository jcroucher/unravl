import 'dart:io';

/// Typed config, read from the environment once at startup.
class Config {
  final String appEnv;
  final bool debug;
  final String? databaseUrl;
  final bool laravelCloud;
  final String host;
  final int port;
  final Duration shutdownTimeout;
  final Duration dbConnectTimeout;
  final Duration dbStatementTimeout;
  final int dbMaxConnections;

  Config._({
    required this.appEnv,
    required this.debug,
    required this.databaseUrl,
    required this.laravelCloud,
    required this.host,
    required this.port,
    required this.shutdownTimeout,
    required this.dbConnectTimeout,
    required this.dbStatementTimeout,
    required this.dbMaxConnections,
  });

  bool get isProduction => appEnv == 'production';

  /// Builds config from a map of variables (the environment, or a test's map).
  factory Config.fromMap(Map<String, String> env) {
    String? get(String key) {
      final v = env[key]?.trim();
      return (v == null || v.isEmpty) ? null : v;
    }

    int intOr(String key, int fallback) {
      final v = int.tryParse(get(key) ?? '');
      return (v == null || v < 0) ? fallback : v;
    }

    int? validPort(String? v) {
      final p = int.tryParse(v ?? '');
      return (p != null && p > 0 && p < 65536) ? p : null;
    }

    final appEnv = get('APP_ENV') ?? 'production';
    final cloud = truthy(get('LARAVEL_CLOUD'));
    var host = '127.0.0.1';
    var port = 8000;
    if (get('PORT') != null || cloud) {
      host = '::';
      port = validPort(get('PORT')) ?? 8000;
    }
    host = get('SERVER_HOST') ?? host;
    port = validPort(get('SERVER_PORT')) ?? port;

    return Config._(
      appEnv: appEnv,
      debug: truthy(get('APP_DEBUG')),
      databaseUrl: get('DATABASE_URL') ??
          (appEnv == 'production' ? null : 'postgres://postgres:secret@127.0.0.1:5432/app'),
      laravelCloud: cloud,
      host: host,
      port: port,
      shutdownTimeout: Duration(seconds: intOr('SERVER_SHUTDOWN_TIMEOUT', 20)),
      dbConnectTimeout: Duration(seconds: intOr('DB_CONNECT_TIMEOUT', 5)),
      dbStatementTimeout: Duration(seconds: intOr('DB_STATEMENT_TIMEOUT', 10)),
      dbMaxConnections: intOr('DB_MAX_CONNECTIONS', 10),
    );
  }

  /// The process environment over the `.env` file (real variables win).
  factory Config.load({String envFile = '.env'}) {
    final file = File(envFile);
    final values = file.existsSync() ? parseDotEnv(file.readAsStringSync()) : <String, String>{};
    return Config.fromMap({...values, ...Platform.environment});
  }
}

bool truthy(String? v) => const {'1', 'true', 'on', 'yes'}.contains(v?.toLowerCase());

/// `KEY=value` lines, `#` comments, optional surrounding quotes.
Map<String, String> parseDotEnv(String text) {
  final out = <String, String>{};
  for (var line in text.split('\n')) {
    line = line.trim();
    if (line.isEmpty || line.startsWith('#')) continue;
    final eq = line.indexOf('=');
    if (eq <= 0) continue;
    var value = line.substring(eq + 1).trim();
    if (value.length >= 2 &&
        (value[0] == '"' || value[0] == "'") &&
        value[value.length - 1] == value[0]) {
      value = value.substring(1, value.length - 1);
    }
    out[line.substring(0, eq).trim()] = value;
  }
  return out;
}
