"""users: id, name, email (stored trimmed and lowercased), created_at, updated_at."""
from dataclasses import dataclass
from datetime import datetime

NOW = "date_trunc('second', now() AT TIME ZONE 'UTC')"


@dataclass
class User:
    id: int
    name: str
    email: str
    created_at: datetime
    updated_at: datetime

    @staticmethod
    def normalise_email(email):
        return email.strip().lower()

    @classmethod
    def create(cls, db, email, name):
        with db.connection() as conn:
            row = conn.execute(
                f"INSERT INTO users (name, email, created_at, updated_at) VALUES (%s, %s, {NOW}, {NOW})"
                " RETURNING id, name, email, created_at, updated_at",
                (name, cls.normalise_email(email))).fetchone()
        return cls(*row)

    @classmethod
    def find_by_email(cls, db, email):
        with db.connection() as conn:
            row = conn.execute("SELECT id, name, email, created_at, updated_at FROM users WHERE email = %s",
                               (cls.normalise_email(email),)).fetchone()
        return cls(*row) if row else None

    @classmethod
    def find(cls, db, user_id):
        with db.connection() as conn:
            row = conn.execute("SELECT id, name, email, created_at, updated_at FROM users WHERE id = %s",
                               (user_id,)).fetchone()
        return cls(*row) if row else None
