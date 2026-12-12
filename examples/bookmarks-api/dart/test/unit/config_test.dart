import 'package:app/config/config.dart';
import 'package:test/test.dart';

void main() {
  String listen(Map<String, String> env) {
    final c = Config.fromMap(env);
    return '${c.host} ${c.port}';
  }

  test('defaults: 127.0.0.1:8000, production, debug off', () {
    expect(listen({}), '127.0.0.1 8000');
    final c = Config.fromMap({});
    expect(c.appEnv, 'production');
    expect(c.debug, isFalse);
    expect(c.databaseUrl, isNull); // required in production
    expect(c.shutdownTimeout, const Duration(seconds: 20));
    expect(c.dbMaxConnections, 10);
  });

  test('PORT alone listens on :: and PORT; an invalid PORT keeps 8000', () {
    expect(listen({'PORT': '9000'}), ':: 9000');
    expect(listen({'PORT': 'abc'}), ':: 8000');
    expect(listen({'PORT': '70000'}), ':: 8000');
  });

  test('LARAVEL_CLOUD true in any spelling means a host', () {
    for (final v in ['1', 'true', 'TRUE', 'on', 'Yes']) {
      expect(listen({'LARAVEL_CLOUD': v}), ':: 8000', reason: v);
    }
    expect(listen({'LARAVEL_CLOUD': '0'}), '127.0.0.1 8000');
    expect(listen({'LARAVEL_CLOUD': 'true', 'PORT': '8080'}), ':: 8080');
  });

  test('SERVER_HOST and SERVER_PORT win', () {
    expect(listen({'PORT': '9000', 'SERVER_HOST': '0.0.0.0', 'SERVER_PORT': '7000'}), '0.0.0.0 7000');
    expect(listen({'SERVER_PORT': '7000'}), '127.0.0.1 7000');
  });

  test('local env has a default database URL', () {
    expect(Config.fromMap({'APP_ENV': 'local'}).databaseUrl, startsWith('postgres://'));
  });

  test('.env parsing', () {
    expect(parseDotEnv('# c\nA=1\nB="two words"\nC=\'x\'\n\nD = y \nbad\n'), {'A': '1', 'B': 'two words', 'C': 'x', 'D': 'y'});
  });
}
