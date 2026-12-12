import 'dart:io';

/// Replaces `scheme://user:password@` with `scheme://[redacted]@`.
String redact(String text) =>
    text.replaceAllMapped(RegExp(r'([a-zA-Z][a-zA-Z0-9+.-]*://)\S*@'), (m) => '${m[1]}[redacted]@');

/// Log lines to stderr (LOG_CHANNEL=stderr), credentials redacted.
class Log {
  final String env;
  final void Function(String line) write;

  Log(this.env, {void Function(String line)? write}) : write = write ?? stderr.writeln;

  void error(Object message) => _line('ERROR', message);
  void info(Object message) => _line('INFO', message);

  void _line(String level, Object message) =>
      write(redact('[${DateTime.now().toUtc().toIso8601String()}] $env.$level: $message'));
}
