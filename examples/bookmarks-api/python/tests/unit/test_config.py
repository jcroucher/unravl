import unittest

from app import config as app_config
from app.support.db import DatabaseError, conninfo, redact
from app.support.validator import is_url
from psycopg.conninfo import conninfo_to_dict


def load(**env):
    return app_config.load(env, dotenv=False)


class ListenTest(unittest.TestCase):
    def test_default_is_loopback_8000(self):
        c = load()
        self.assertEqual((c.server_host, c.server_port), ("127.0.0.1", 8000))
        self.assertEqual((c.app_env, c.app_debug), ("production", False))

    def test_port_means_all_interfaces(self):
        c = load(PORT="3000")
        self.assertEqual((c.server_host, c.server_port), ("::", 3000))

    def test_laravel_cloud_values(self):
        for value in ["1", "true", "TRUE", "on", "On", "yes", "YES"]:
            c = load(LARAVEL_CLOUD=value)
            self.assertEqual((c.server_host, c.server_port, c.laravel_cloud), ("::", 8000, True), value)
        for value in ["0", "false", "", "no", "2"]:
            self.assertEqual(load(LARAVEL_CLOUD=value).server_host, "127.0.0.1", value)

    def test_invalid_port_keeps_8000(self):
        for value in ["abc", "0", "-1", "70000", " "]:
            self.assertEqual(load(PORT=value).server_port, 8000, value)

    def test_server_host_and_port_win(self):
        c = load(PORT="3000", LARAVEL_CLOUD="1", SERVER_HOST="0.0.0.0", SERVER_PORT="9000")
        self.assertEqual((c.server_host, c.server_port), ("0.0.0.0", 9000))

    def test_dotenv_is_under_real_variables(self):
        import tempfile, os, pathlib
        with tempfile.TemporaryDirectory() as d:
            path = pathlib.Path(d) / ".env"
            path.write_text("# c\nA=1\nB=\"two words\"\nexport C='x'\n\nbroken\n")
            self.assertEqual(app_config.load_dotenv(path), {"A": "1", "B": "two words", "C": "x"})


class DatabaseUrlTest(unittest.TestCase):
    def test_defaults_added_but_url_wins(self):
        info, ms = conninfo("postgres://u:p@h:5432/d?sslmode=require", False, 5, 10)
        params = conninfo_to_dict(info)
        self.assertEqual((params["connect_timeout"], params["sslmode"], ms), ("5", "require", 10000))
        info, ms = conninfo("postgresql://u:p@h/d?connect_timeout=2&options=-c%20statement_timeout%3D500", False, 5, 10)
        self.assertEqual((conninfo_to_dict(info)["connect_timeout"], ms), ("2", None))

    def test_plus_is_a_space_only_on_cloud(self):
        self.assertEqual(conninfo_to_dict(conninfo("postgresql://cloud:pre+flight@h/d", True, 5, 10)[0])["password"],
                         "pre flight")
        self.assertEqual(conninfo_to_dict(conninfo("postgres://cloud:pre+flight@h/d", False, 5, 10)[0])["password"],
                         "pre+flight")
        self.assertEqual(conninfo_to_dict(conninfo("postgres://cloud:pre%20flight@h/d?application_name=a+b", True, 5, 10)[0])["password"],
                         "pre flight")

    def test_missing_or_bad_url(self):
        with self.assertRaises(DatabaseError):
            conninfo("", False, 5, 10)
        with self.assertRaises(DatabaseError) as raised:
            conninfo("postgres://u:hunter2@h/d?bogus=1", False, 5, 10)
        self.assertNotIn("hunter2", str(raised.exception))

    def test_redact(self):
        self.assertEqual(redact("x postgres://u:pw@h/d y"), "x postgres://[redacted]@h/d y")
        self.assertEqual(redact("at postgresql://user:secret@host/db"), "at postgresql://[redacted]@host/db")
        self.assertEqual(redact("password=secret host=h"), "password=[redacted] host=h")


class UrlRuleTest(unittest.TestCase):
    def test_examples_from_the_skill(self):
        self.assertFalse(is_url("https://example.com/a b"))
        self.assertTrue(is_url("https://例え.jp"))
        self.assertTrue(is_url("https://example.com:99999"))
        self.assertFalse(is_url("https://"))
        self.assertFalse(is_url("http:///x"))
