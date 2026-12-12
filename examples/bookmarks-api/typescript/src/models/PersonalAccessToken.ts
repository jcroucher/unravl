import { createHash, randomBytes, timingSafeEqual } from 'node:crypto';
import type { Sql } from '../support/database.ts';
import { now } from '../support/clock.ts';

// Sanctum's shape: shown once as "<id>|<secret>", stored as the sha256 of the secret.

const sha256 = (s: string) => createHash('sha256').update(s).digest('hex');
const INT64_MAX = 9223372036854775807n;

export async function createToken(sql: Sql, userId: string, name: string): Promise<string> {
  const secret = randomBytes(32).toString('hex');
  const [row] = await sql<{ id: string }[]>`
    INSERT INTO personal_access_tokens (user_id, name, token, created_at)
    VALUES (${userId}, ${name}, ${sha256(secret)}, ${now()})
    RETURNING id`;
  return `${row.id}|${secret}`;
}

// The token's shape is checked before any query, so a bad token never touches the database.
export function parseToken(token: string): { id: string; secret: string } | null {
  const m = /^([0-9]+)\|([0-9a-f]{64})$/.exec(token);
  if (!m || BigInt(m[1]) > INT64_MAX) return null;
  return { id: m[1], secret: m[2] };
}

// Returns the token's user id, or null. Compares sha256 digests in constant time.
export async function userIdForToken(sql: Sql, token: string): Promise<string | null> {
  const parsed = parseToken(token);
  if (!parsed) return null;
  const [row] = await sql<{ user_id: string; token: string }[]>`
    SELECT user_id, token FROM personal_access_tokens WHERE id = ${parsed.id}`;
  if (!row) return null;
  const given = Buffer.from(sha256(parsed.secret), 'hex');
  const stored = Buffer.from(row.token.trim(), 'hex');
  if (stored.length !== given.length || !timingSafeEqual(given, stored)) return null;
  await sql`UPDATE personal_access_tokens SET last_used_at = ${now()} WHERE id = ${parsed.id}`;
  return row.user_id;
}
