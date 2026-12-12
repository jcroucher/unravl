import type { Sql } from '../support/database.ts';
import { iso, now } from '../support/clock.ts';

export interface Bookmark {
  id: number;
  url: string;
  title: string | null;
  tags: string[];
  created_at: string;
}

interface Row {
  id: string;
  user_id: string;
  url: string;
  title: string | null;
  tags: unknown;
  created_at: Date;
}

// The API resource: fields in this order, id first, timestamps last.
export function toResource(row: Row): Bookmark {
  if (!Array.isArray(row.tags) || !row.tags.every((t) => typeof t === 'string')) {
    throw new Error(`bookmark ${row.id} has tags that aren't a list of strings`);
  }
  return { id: Number(row.id), url: row.url, title: row.title, tags: row.tags, created_at: iso(row.created_at) };
}

const COLUMNS = 'id, user_id, url, title, tags, created_at';

export async function bookmarksForUser(sql: Sql, userId: string, tag: string | null): Promise<Bookmark[]> {
  const rows = tag === null
    ? await sql<Row[]>`SELECT ${sql.unsafe(COLUMNS)} FROM bookmarks WHERE user_id = ${userId} ORDER BY created_at DESC, id DESC`
    : await sql<Row[]>`SELECT ${sql.unsafe(COLUMNS)} FROM bookmarks
        WHERE user_id = ${userId} AND tags @> jsonb_build_array(${tag}::text) ORDER BY created_at DESC, id DESC`;
  return rows.map(toResource);
}

export async function createBookmark(sql: Sql, userId: string, fields: { url: string; title: string | null; tags: string[] }): Promise<Bookmark> {
  const at = now();
  const [row] = await sql<Row[]>`
    INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at)
    VALUES (${userId}, ${fields.url}, ${fields.title}, ${JSON.stringify(fields.tags)}::text::jsonb, ${at}, ${at})
    RETURNING ${sql.unsafe(COLUMNS)}`;
  return toResource(row);
}

export async function findBookmark(sql: Sql, id: string): Promise<{ userId: string } | null> {
  const [row] = await sql<{ user_id: string }[]>`SELECT user_id FROM bookmarks WHERE id = ${id}`;
  return row ? { userId: row.user_id } : null;
}

export async function deleteBookmark(sql: Sql, id: string): Promise<void> {
  await sql`DELETE FROM bookmarks WHERE id = ${id}`;
}
