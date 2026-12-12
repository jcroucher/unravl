import type { Sql } from '../support/database.ts';
import { now } from '../support/clock.ts';

export interface User {
  id: string;
  name: string;
  email: string;
}

// Emails are stored trimmed and lowercased, and looked up the same way.
export const normaliseEmail = (email: string) => email.trim().toLowerCase();

export async function findUserByEmail(sql: Sql, email: string): Promise<User | null> {
  const [row] = await sql<User[]>`SELECT id, name, email FROM users WHERE email = ${normaliseEmail(email)}`;
  return row ?? null;
}

export async function findUser(sql: Sql, id: string): Promise<User | null> {
  const [row] = await sql<User[]>`SELECT id, name, email FROM users WHERE id = ${id}`;
  return row ?? null;
}

export async function createUser(sql: Sql, email: string, name: string): Promise<User> {
  const at = now();
  const [row] = await sql<User[]>`
    INSERT INTO users (name, email, created_at, updated_at)
    VALUES (${name}, ${normaliseEmail(email)}, ${at}, ${at})
    RETURNING id, name, email`;
  return row;
}
