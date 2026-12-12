import type { Sql } from '../support/database.ts';
import type { Router } from '../support/router.ts';
import { BookmarkController } from '../http/controllers/BookmarkController.ts';
import { authenticate } from '../http/middleware/authenticate.ts';

export function apiRoutes(router: Router, sql: Sql): void {
  const bookmarks = new BookmarkController(sql);
  const auth = [authenticate(sql)];

  router.get('/api/bookmarks', bookmarks.index, auth);
  router.post('/api/bookmarks', bookmarks.store, auth);
  router.delete('/api/bookmarks/{id}', bookmarks.destroy, auth);
}
