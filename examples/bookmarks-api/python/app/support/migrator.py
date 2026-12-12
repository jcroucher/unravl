"""Runs database/migrations/*.sql (`-- up` / `-- down`) once each, in batches, under an advisory lock."""
from contextlib import contextmanager

from app.config import ROOT

MIGRATIONS = ROOT / "database" / "migrations"
LOCK_KEY = 7262671163   # any fixed bigint; the same for every instance of this app


def files():
    return sorted(MIGRATIONS.glob("*.sql"))


def sections(path):
    up, down, current = [], [], None
    for line in path.read_text(encoding="utf-8").splitlines():
        marker = line.strip().lower()
        if marker == "-- up":
            current = up
        elif marker == "-- down":
            current = down
        elif current is not None:
            current.append(line)
    return "\n".join(up).strip(), "\n".join(down).strip()


@contextmanager
def locked(db):
    """One dedicated connection holds the lock; waiting for it isn't limited by statement_timeout."""
    conn = db.connect()
    conn.autocommit = True
    try:
        (previous,) = conn.execute("SHOW statement_timeout").fetchone()
        conn.execute("SELECT set_config('statement_timeout', '0', false)")
        conn.execute("SELECT pg_advisory_lock(%s)", (LOCK_KEY,))
        conn.execute("SELECT set_config('statement_timeout', %s, false)", (previous,))
        try:
            conn.execute("CREATE TABLE IF NOT EXISTS migrations ("
                         "id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)")
            yield conn
        finally:
            conn.execute("SELECT pg_advisory_unlock(%s)", (LOCK_KEY,))
    finally:
        conn.close()


def migrate(db, out):
    with locked(db) as conn:
        ran = {r[0] for r in conn.execute("SELECT migration FROM migrations")}
        pending = [f for f in files() if f.stem not in ran]
        if not pending:
            out("Nothing to migrate.")
            return
        (batch,) = conn.execute("SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations").fetchone()
        for path in pending:
            up, _ = sections(path)
            with conn.transaction():
                conn.execute(up)
                conn.execute("INSERT INTO migrations (migration, batch) VALUES (%s, %s)", (path.stem, batch))
            out(f"Migrated: {path.stem}")


def rollback(db, out):
    with locked(db) as conn:
        rows = conn.execute("SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations)"
                            " ORDER BY id DESC").fetchall()
        if not rows:
            out("Nothing to rollback.")
            return
        by_name = {f.stem: f for f in files()}
        for (name,) in rows:
            if name not in by_name:
                raise RuntimeError(f"Migration not found: {name}")
            _, down = sections(by_name[name])
            with conn.transaction():
                conn.execute(down)
                conn.execute("DELETE FROM migrations WHERE migration = %s", (name,))
            out(f"Rolled back: {name}")


def fresh(db, out):
    with locked(db) as conn:
        tables = [r[0] for r in conn.execute(
            "SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")]
        with conn.transaction():
            for table in tables:
                conn.execute(f'DROP TABLE IF EXISTS "{table.replace(chr(34), chr(34) * 2)}" CASCADE')
    out("Dropped all tables successfully.")
    migrate(db, out)
