import hashlib

from app.bootstrap import create_app
from tests.helpers import AppTestCase, test_config


class TokenAuthTest(AppTestCase):
    def setUp(self):
        super().setUp()
        self.user, self.token = self.acting_as()

    def get(self, authorization=None, method="GET"):
        headers = {} if authorization is None else {"Authorization": authorization}
        return self.request(method, "/api/bookmarks", headers=headers)

    def assert_401(self, r):
        self.assertEqual(r.status, 401)
        self.assertEqual(r.json(), {"message": "Unauthenticated."})

    def test_every_route_needs_a_token(self):
        self.assert_401(self.request("GET", "/api/bookmarks"))
        self.assert_401(self.request("POST", "/api/bookmarks", json_body={"url": "https://e.example"}))
        self.assert_401(self.request("DELETE", "/api/bookmarks/1"))
        r = self.request("HEAD", "/api/bookmarks")
        self.assertEqual(r.status, 401)
        self.assertEqual(r.body, b"")

    def test_bad_tokens_are_401(self):
        token_id, secret = self.token.split("|")
        wrong_secret = ("0" if secret[0] != "0" else "1") + secret[1:]
        for header in ["", "Basic " + self.token, f"Token {self.token}", f"Bearer", "Bearer ",
                       f"Bearer {secret}", f"Bearer x|{secret}", f"Bearer 999|{secret}",
                       f"Bearer {token_id}|{wrong_secret}", f"Bearer {token_id}|{secret[:-1]}",
                       f"Bearer {token_id}|{secret}0", f"Bearer {token_id}|{secret.upper()}",
                       f"Bearer {self.token} extra", f"Basic x, Bearer {self.token}",
                       f"Bearer {self.token},x", f"Bearer 99999999999999999999|{secret}",
                       f"Bearer +{token_id}|{secret}"]:
            self.assert_401(self.get(header))

    def test_valid_token_forms(self):
        self.assertEqual(self.get(f"Bearer {self.token}").status, 200)
        self.assertEqual(self.get(f"bearer {self.token}").status, 200)
        self.assertEqual(self.get(f"BEARER  {self.token}").status, 200)
        self.assertEqual(self.get(f"  Bearer {self.token}  ").status, 200)

    def test_database_holds_the_hash_not_the_secret(self):
        token_id, secret = self.token.split("|")
        self.assertEqual(len(secret), 64)
        with self.app.db.connection() as conn:
            stored, used = conn.execute("SELECT token, last_used_at FROM personal_access_tokens WHERE id = %s",
                                        (int(token_id),)).fetchone()
        self.assertEqual(stored, hashlib.sha256(secret.encode()).hexdigest())
        self.assertIsNone(used)
        self.get(f"Bearer {self.token}")
        with self.app.db.connection() as conn:
            (used,) = conn.execute("SELECT last_used_at FROM personal_access_tokens WHERE id = %s",
                                   (int(token_id),)).fetchone()
        self.assertIsNotNone(used)

    def test_deleted_user_is_401(self):
        with self.app.db.connection() as conn:
            conn.execute("DELETE FROM users")
        self.assert_401(self.get(f"Bearer {self.token}"))

    def test_bad_token_shape_is_rejected_without_the_database(self):
        offline = create_app(test_config(DATABASE_URL="postgres://nobody:pw@127.0.0.1:1/none_test"))
        r = self.request("GET", "/api/bookmarks", headers={"Authorization": "Bearer nope"}, app=offline)
        self.assert_401(r)
        r = self.request("GET", "/api/bookmarks", headers={"Authorization": "Bearer 1|" + "a" * 63}, app=offline)
        self.assert_401(r)
        self.assertIsNone(offline.db._pool)
