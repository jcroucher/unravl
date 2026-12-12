"""bookmarks: a user's saved URLs, tags as a JSONB list."""
from dataclasses import dataclass
from datetime import datetime

from psycopg.types.json import Jsonb

from app.models.user import NOW

COLUMNS = "id, user_id, url, title, tags, created_at"


@dataclass
class Bookmark:
    id: int
    user_id: int
    url: str
    title: str | None
    tags: list
    created_at: datetime

    @classmethod
    def for_user(cls, db, user_id, tag=None):
        """Newest first; id breaks ties within a second."""
        sql = f"SELECT {COLUMNS} FROM bookmarks WHERE user_id = %s"
        params = [user_id]
        if tag is not None:
            sql += " AND tags @> %s"
            params.append(Jsonb([tag]))
        with db.connection() as conn:
            rows = conn.execute(sql + " ORDER BY created_at DESC, id DESC", params).fetchall()
        return [cls(*row) for row in rows]

    @classmethod
    def create(cls, db, user_id, url, title, tags):
        with db.connection() as conn:
            row = conn.execute(
                f"INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at)"
                f" VALUES (%s, %s, %s, %s, {NOW}, {NOW}) RETURNING {COLUMNS}",
                (user_id, url, title, Jsonb(tags))).fetchone()
        return cls(*row)

    @classmethod
    def find_for_user(cls, db, bookmark_id, user_id):
        """Ownership is part of the query: someone else's bookmark is simply not found."""
        with db.connection() as conn:
            row = conn.execute(f"SELECT {COLUMNS} FROM bookmarks WHERE id = %s AND user_id = %s",
                               (bookmark_id, user_id)).fetchone()
        return cls(*row) if row else None

    def delete(self, db):
        with db.connection() as conn:
            conn.execute("DELETE FROM bookmarks WHERE id = %s AND user_id = %s", (self.id, self.user_id))

    def to_json(self):
        """The API resource: fields in this order, timestamps in Laravel's format."""
        if not isinstance(self.tags, list) or not all(isinstance(t, str) for t in self.tags):
            raise ValueError(f"bookmark {self.id} has tags that aren't a list of strings")
        return {
            "id": self.id,
            "url": self.url,
            "title": self.title,
            "tags": self.tags,
            "created_at": self.created_at.strftime("%Y-%m-%dT%H:%M:%S.000000Z"),
        }
