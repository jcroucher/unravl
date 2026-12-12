import '../http/controllers/bookmark_controller.dart';
import '../http/middleware/authenticate.dart';
import '../support/database.dart';
import '../support/http.dart';
import '../support/router.dart';

void routes(Router router, Database db) {
  final bookmarks = BookmarkController(db);
  final auth = [authenticate(db)];

  // GET  /up                    health: no auth, no database
  // GET  /api/bookmarks         BookmarkController.index    [auth]
  // POST /api/bookmarks         BookmarkController.store    [auth]
  // DELETE /api/bookmarks/{id}  BookmarkController.destroy  [auth]
  router.add('GET', '/up', (_) async => Response.html(200,
      '<!DOCTYPE html><html><head><meta charset="utf-8"><title>Up</title></head><body>Application up</body></html>\n'));
  router.add('GET', '/api/bookmarks', bookmarks.index, middleware: auth);
  router.add('POST', '/api/bookmarks', bookmarks.store, middleware: auth);
  router.add('DELETE', '/api/bookmarks/{id}', bookmarks.destroy, middleware: auth);
}
