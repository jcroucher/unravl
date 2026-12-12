import type { Sql } from '../../support/database.ts';
import { abort, type Request } from '../../support/http.ts';
import type { Reply } from '../../support/router.ts';
import { validate } from '../../support/validator.ts';
import { bookmarksForUser, createBookmark, deleteBookmark, findBookmark } from '../../models/Bookmark.ts';

const INT64_MAX = 9223372036854775807n;

export class BookmarkController {
  private sql: Sql;

  constructor(sql: Sql) {
    this.sql = sql;
  }

  // GET /api/bookmarks?tag=x — the user's bookmarks, newest first.
  index = async (req: Request): Promise<Reply> => {
    const { tag } = validate(req.query, { tag: ['string', { max: 50 }] });
    const bookmarks = await bookmarksForUser(this.sql, req.user!.id, tag as string | null);
    return { status: 200, body: { data: bookmarks } };
  };

  // POST /api/bookmarks
  store = async (req: Request): Promise<Reply> => {
    const data = validate(req.input, {
      url: ['required', 'string', 'url', { max: 2048 }],
      title: ['string', { max: 255 }],
      tags: ['array', { max: 10 }, { each: ['required', 'string', { max: 50 }] }],
    });
    const bookmark = await createBookmark(this.sql, req.user!.id, {
      url: data.url as string,
      title: data.title as string | null,
      tags: (data.tags as string[] | null) ?? [],
    });
    return { status: 201, body: { data: bookmark } };
  };

  // DELETE /api/bookmarks/{id} — someone else's bookmark is a 404: its existence is private.
  destroy = async (req: Request): Promise<Reply> => {
    const id = req.params.id;
    if (BigInt(id) > INT64_MAX) abort(404);
    const bookmark = await findBookmark(this.sql, id);
    if (!bookmark || bookmark.userId !== req.user!.id) abort(404);
    await deleteBookmark(this.sql, id);
    return { status: 204 };
  };
}
