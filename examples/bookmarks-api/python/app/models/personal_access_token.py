"""personal_access_tokens: Sanctum's shape, simplified (auth-tokens.md)."""
import hashlib
import secrets
from dataclasses import dataclass

from app.models.user import NOW


def sha256(secret):
    return hashlib.sha256(secret.encode("ascii")).hexdigest()


@dataclass
class PersonalAccessToken:
    id: int
    user_id: int
    token: str

    @staticmethod
    def issue(db, user_id, name="cli"):
        """Returns the plain-text token `<id>|<secret>`; only its sha256 is stored."""
        secret = secrets.token_bytes(32).hex()
        with db.connection() as conn:
            (token_id,) = conn.execute(
                f"INSERT INTO personal_access_tokens (user_id, name, token, created_at) VALUES (%s, %s, %s, {NOW})"
                " RETURNING id", (user_id, name, sha256(secret))).fetchone()
        return f"{token_id}|{secret}"

    @classmethod
    def find(cls, db, token_id):
        with db.connection() as conn:
            row = conn.execute("SELECT id, user_id, token FROM personal_access_tokens WHERE id = %s",
                               (token_id,)).fetchone()
        return cls(*row) if row else None

    def touch(self, db):
        with db.connection() as conn:
            conn.execute(f"UPDATE personal_access_tokens SET last_used_at = {NOW} WHERE id = %s", (self.id,))
