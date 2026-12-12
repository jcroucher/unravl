import '../../models/bookmark.dart';
import '../../support/database.dart';
import '../../support/http.dart';
import '../../support/validator.dart';

class BookmarkController {
  final Database db;

  BookmarkController(this.db);

  /// GET /api/bookmarks[?tag=]
  Future<Response> index(Request request) async {
    final v = Validator(request.query());
    final tag = v.string('tag', max: 50);
    v.validate();
    final bookmarks = await Bookmark.forUser(db, request.user!.id, tag: tag);
    return Response.json(200, {'data': [for (final b in bookmarks) b.toJson()]});
  }

  /// POST /api/bookmarks
  Future<Response> store(Request request) async {
    final v = Validator(request.input());
    final url = v.string('url', required: true, url: true, max: 2048);
    final title = v.string('title', max: 255);
    final tags = v.stringList('tags', maxItems: 20, itemMax: 50);
    v.validate();
    final bookmark = await Bookmark.create(db, request.user!.id, url!, title, tags);
    return Response.json(201, {'data': bookmark.toJson()});
  }

  /// DELETE /api/bookmarks/{id}: someone else's bookmark is a 404, like a missing one.
  Future<Response> destroy(Request request) async {
    final id = int.tryParse(request.params['id']!); // null past 64 bits
    if (id == null || !await Bookmark.deleteOwned(db, id, request.user!.id)) throw HttpError(404);
    return Response(204);
  }
}
