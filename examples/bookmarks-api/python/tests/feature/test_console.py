import io
import os
from contextlib import redirect_stderr

from app.bootstrap import create_app
from app.console.commands import run
from app.models.user import User
from app.support import migrator
from tests.helpers import AppTestCase, test_config


class ConsoleTest(AppTestCase):
    def artisan(self, *argv, app=None):
        out, err = [], []
        code = run(app or self.app, list(argv), out.append, err.append)
        return code, "\n".join(out), "\n".join(err)

    def tables(self):
        with self.app.db.connection() as conn:
            return {r[0] for r in conn.execute("SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")}

    def test_list(self):
        code, out, _ = self.artisan("list")
        self.assertEqual(code, 0)
        for name in ["migrate", "migrate:fresh", "migrate:rollback", "user:create", "token:create"]:
            self.assertIn(name, out)

    def test_unknown_command(self):
        code, _, err = self.artisan("nope")
        self.assertEqual(code, 1)
        self.assertIn('Command "nope" is not defined.', err)

    def test_migrate_rollback_migrate(self):
        self.assertEqual(self.artisan("migrate"), (0, "Nothing to migrate.", ""))
        code, out, _ = self.artisan("migrate:rollback")
        self.assertEqual(code, 0)
        self.assertEqual(out.splitlines()[0], "Rolled back: 2026_12_12_000003_create_bookmarks_table")
        self.assertEqual(self.tables(), {"migrations"})
        self.assertEqual(self.artisan("migrate:rollback")[1], "Nothing to rollback.")
        code, out, _ = self.artisan("migrate")
        self.assertEqual(code, 0)
        self.assertIn("Migrated: 2026_12_12_000001_create_users_table", out)
        self.assertEqual(self.tables(), {"migrations", "users", "personal_access_tokens", "bookmarks"})
        with self.app.db.connection() as conn:
            self.assertEqual(conn.execute("SELECT DISTINCT batch FROM migrations").fetchall(), [(1,)])

    def test_production_refuses_without_force(self):
        prod = create_app(test_config(APP_ENV="production"))
        try:
            for command in ["migrate", "migrate:fresh", "migrate:rollback"]:
                code, _, err = self.artisan(command, app=prod)
                self.assertEqual(code, 1)
                self.assertEqual(err, "Application in production. Use --force to run.")
            self.assertEqual(self.artisan("migrate", "--force", app=prod), (0, "Nothing to migrate.", ""))
        finally:
            prod.db.close()

    def test_user_create(self):
        code, out, _ = self.artisan("user:create", "  Ann@Example.COM ", "Ann Smith")
        self.assertEqual(code, 0)
        self.assertIn("ann@example.com", out)
        user = User.find_by_email(self.app.db, "ANN@example.com")
        self.assertEqual((user.email, user.name), ("ann@example.com", "Ann Smith"))
        code, _, err = self.artisan("user:create", "ann@example.com", "Again")
        self.assertEqual((code, err), (1, "The email has already been taken."))

    def test_user_create_validates(self):
        self.assertEqual(self.artisan("user:create", "ann@example.com"),
                         (1, "", "Usage: python -m app user:create <email> <name>"))
        code, _, err = self.artisan("user:create", "not-an-email", " ")
        self.assertEqual(code, 1)
        self.assertEqual(err.splitlines(), ["The email field must be a valid email address.",
                                            "The name field is required."])

    def test_token_create(self):
        self.artisan("user:create", "ann@example.com", "Ann")
        code, out, _ = self.artisan("token:create", "ANN@example.com")
        self.assertEqual(code, 0)
        lines = out.splitlines()
        self.assertRegex(lines[0], r"^Token: \d+\|[0-9a-f]{64}$")
        self.assertIn("won't be shown again", lines[1])
        token = lines[0].removeprefix("Token: ")
        self.assertEqual(self.request("GET", "/api/bookmarks", token=token).status, 200)
        with self.app.db.connection() as conn:
            self.assertEqual(conn.execute("SELECT name FROM personal_access_tokens").fetchone(), ("cli",))
        self.assertEqual(self.artisan("token:create", "ann@example.com", "laptop")[0], 0)

    def test_token_create_errors(self):
        self.assertEqual(self.artisan("token:create"), (1, "", "Usage: python -m app token:create <email> [name]"))
        self.assertEqual(self.artisan("token:create", "who@example.com"),
                         (1, "", "No user with email who@example.com."))

    def test_malformed_database_url_never_prints_the_password(self):
        bad = create_app(test_config(DATABASE_URL="postgres://user:hunter2@host:notaport/db_test"))
        code, out, err = self.artisan("migrate", app=bad)
        self.assertEqual(code, 1)
        self.assertNotIn("hunter2", out + err)
        bad = create_app(test_config(DATABASE_URL="postgres://user:hunter2@127.0.0.1:1/db_test",
                                     DB_CONNECT_TIMEOUT="1"))
        code, out, err = self.artisan("migrate", app=bad)
        self.assertEqual(code, 1)
        self.assertNotIn("hunter2", out + err)

    def test_migrations_lock_does_not_leak(self):
        # the lock is released: a second migrate on another connection doesn't wait
        self.assertEqual(self.artisan("migrate")[0], 0)
        with self.app.db.connection() as conn:
            (ok,) = conn.execute("SELECT pg_try_advisory_lock(%s)", (migrator.LOCK_KEY,)).fetchone()
            conn.execute("SELECT pg_advisory_unlock(%s)", (migrator.LOCK_KEY,))
        self.assertTrue(ok)
