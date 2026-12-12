import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { ReservedSql } from 'postgres';
import type { Sql } from './database.ts';

// Timestamped .sql files with `-- up` and `-- down` sections, run once each in name order,
// tracked in batches in `migrations`. Everything runs on one reserved connection holding a
// Postgres advisory lock, so two deploys can't migrate at once.

export const MIGRATIONS_DIR = new URL('../../database/migrations/', import.meta.url).pathname;
const LOCK_KEY = 4_216_007_731; // any fixed number; identifies this app's migration lock

type Out = (line: string) => void;

function sections(file: string): { up: string; down: string } {
  const text = readFileSync(file, 'utf8');
  const m = /^--\s*up\s*$([\s\S]*?)^--\s*down\s*$([\s\S]*)$/im.exec(text);
  if (!m) throw new Error(`${file} needs "-- up" and "-- down" sections`);
  return { up: m[1].trim(), down: m[2].trim() };
}

function files(dir: string): string[] {
  return readdirSync(dir).filter((f) => f.endsWith('.sql')).sort();
}

async function locked<T>(sql: Sql, fn: (db: ReservedSql) => Promise<T>): Promise<T> {
  const db = await sql.reserve();
  try {
    // Waiting for the lock is exempt from the statement timeout; restore it afterwards.
    const [{ statement_timeout: previous }] = await db`SHOW statement_timeout`;
    await db`SET statement_timeout = 0`;
    await db.unsafe(`SELECT pg_advisory_lock(${LOCK_KEY})`);
    await db`SELECT set_config('statement_timeout', ${previous}, false)`;
    try {
      await db`CREATE TABLE IF NOT EXISTS migrations (id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)`;
      return await fn(db);
    } finally {
      await db.unsafe(`SELECT pg_advisory_unlock(${LOCK_KEY})`);
    }
  } finally {
    db.release();
  }
}

async function transaction(db: ReservedSql, fn: () => Promise<void>): Promise<void> {
  await db.unsafe('BEGIN');
  try {
    await fn();
    await db.unsafe('COMMIT');
  } catch (error) {
    await db.unsafe('ROLLBACK').catch(() => {});
    throw error;
  }
}

async function runPending(db: ReservedSql, dir: string, out: Out): Promise<void> {
  const done = new Set((await db`SELECT migration FROM migrations`).map((r) => r.migration as string));
  const pending = files(dir).filter((f) => !done.has(f.replace(/\.sql$/, '')));
  if (pending.length === 0) {
    out('Nothing to migrate.');
    return;
  }
  const [{ batch }] = await db`SELECT COALESCE(MAX(batch), 0) + 1 AS batch FROM migrations`;
  for (const file of pending) {
    const name = file.replace(/\.sql$/, '');
    await transaction(db, async () => {
      await db.unsafe(sections(join(dir, file)).up);
      await db`INSERT INTO migrations (migration, batch) VALUES (${name}, ${batch})`;
    });
    out(`Migrated: ${name}`);
  }
}

export function migrate(sql: Sql, out: Out, dir = MIGRATIONS_DIR): Promise<void> {
  return locked(sql, (db) => runPending(db, dir, out));
}

export function rollback(sql: Sql, out: Out, dir = MIGRATIONS_DIR): Promise<void> {
  return locked(sql, async (db) => {
    const rows = await db`SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY migration DESC`;
    if (rows.length === 0) {
      out('Nothing to rollback.');
      return;
    }
    for (const { migration } of rows) {
      await transaction(db, async () => {
        await db.unsafe(sections(join(dir, `${migration}.sql`)).down);
        await db`DELETE FROM migrations WHERE migration = ${migration}`;
      });
      out(`Rolled back: ${migration}`);
    }
  });
}

// Drops every table in the current schema (not the schema itself), then migrates.
export function fresh(sql: Sql, out: Out, dir = MIGRATIONS_DIR): Promise<void> {
  return locked(sql, async (db) => {
    const tables = await db`SELECT tablename FROM pg_tables WHERE schemaname = current_schema()`;
    for (const { tablename } of tables) await db`DROP TABLE IF EXISTS ${db(tablename as string)} CASCADE`;
    out('Dropped all tables successfully.');
    await db`CREATE TABLE IF NOT EXISTS migrations (id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)`;
    await runPending(db, dir, out);
  });
}
