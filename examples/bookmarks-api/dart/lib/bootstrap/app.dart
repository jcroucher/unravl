import '../config/config.dart';
import '../routes/api.dart';
import '../support/database.dart';
import '../support/http.dart';
import '../support/kernel.dart';
import '../support/log.dart';
import '../support/router.dart';

/// The one place things are wired. The server and the tests both call [handle].
class App {
  final Config config;
  final Log log;
  final Database db;
  final Router router = Router();
  late final Kernel kernel = Kernel(router, log, debug: config.debug);

  App._(this.config, this.log) : db = Database(config) {
    routes(router, db);
  }

  factory App.create(Config config, {Log? log}) => App._(config, log ?? Log(config.appEnv));

  Future<Response> handle(Request request) => kernel.handle(request);

  Future<void> close() => db.close();
}
