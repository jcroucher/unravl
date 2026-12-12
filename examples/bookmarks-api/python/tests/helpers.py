"""Builds the app as bootstrap does, against the test database, and calls it in-process."""
import io
import json
import os
import unittest
from urllib.parse import urlsplit
from wsgiref.util import setup_testing_defaults

from app import config as app_config
from app.bootstrap import create_app
from app.models.personal_access_token import PersonalAccessToken
from app.models.user import User
from app.support import migrator


def test_config(**overrides):
    env = {
        "APP_ENV": "testing",
        "APP_DEBUG": "false",
        "DATABASE_URL": os.environ.get("DATABASE_URL", ""),
    }
    env.update(overrides)
    return app_config.load(env, dotenv=False)


def check_test_database(url):
    name = urlsplit(url).path.lstrip("/")
    if not name.endswith("_test"):
        raise RuntimeError(f"Refusing to reset a database whose name doesn't end in _test: {name!r}")


class Result:
    def __init__(self, status, headers, body):
        self.status = int(status.split(" ", 1)[0])
        self.status_line = status
        self.headers = headers
        self.body = body

    def header(self, name):
        for key, value in self.headers:
            if key.lower() == name.lower():
                return value
        return None

    def json(self):
        return json.loads(self.body)


class AppTestCase(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.app = create_app(test_config())
        check_test_database(cls.app.config.database_url)

    @classmethod
    def tearDownClass(cls):
        cls.app.db.close()

    def setUp(self):
        migrator.fresh(self.app.db, lambda line: None)

    def request(self, method, target, body=None, headers=None, json_body=None, token=None, app=None):
        """`target` is the raw request target, sent as is (like RAW_URI from gunicorn)."""
        headers = dict(headers or {})
        if json_body is not None:
            body = json.dumps(json_body).encode()
            headers.setdefault("Content-Type", "application/json")
        if isinstance(body, str):
            body = body.encode()
        if token:
            headers["Authorization"] = f"Bearer {token}"
        path, _, query = target.partition("?")
        environ = {"REQUEST_METHOD": method, "RAW_URI": target, "PATH_INFO": path, "QUERY_STRING": query}
        setup_testing_defaults(environ)
        environ["wsgi.input"] = io.BytesIO(body or b"")
        if body is not None:
            environ["CONTENT_LENGTH"] = str(len(body))
        for key, value in headers.items():
            if key.lower() == "content-type":
                environ["CONTENT_TYPE"] = value
            elif key.lower() == "content-length":
                environ["CONTENT_LENGTH"] = value
            else:
                environ["HTTP_" + key.upper().replace("-", "_")] = value
        captured = {}

        def start_response(status, response_headers):
            captured["status"], captured["headers"] = status, response_headers

        chunks = (app or self.app)(environ, start_response)
        return Result(captured["status"], captured["headers"], b"".join(chunks))

    def make_user(self, email="ann@example.com", name="Ann"):
        return User.create(self.app.db, email, name)

    def token_for(self, user):
        return PersonalAccessToken.issue(self.app.db, user.id)

    def acting_as(self, email="ann@example.com"):
        """A user and a token for them."""
        user = User.find_by_email(self.app.db, email) or self.make_user(email, email.split("@")[0])
        return user, self.token_for(user)
