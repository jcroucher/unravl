"""The database connection: DATABASE_URL, opened lazily, pooled, with timeouts."""
import re
import threading

import psycopg
from psycopg.conninfo import conninfo_to_dict, make_conninfo
from psycopg_pool import ConnectionPool

_CREDENTIALS = re.compile(r"([A-Za-z][A-Za-z0-9+.-]*://)[^\s/@]*@")
_PASSWORD = re.compile(r"(password\s*=\s*)('(?:[^'\\]|\\.)*'|\S+)", re.IGNORECASE)


def redact(text):
    """Remove credentials from anything about to be logged or printed."""
    text = _CREDENTIALS.sub(r"\1[redacted]@", str(text))
    return _PASSWORD.sub(r"\1[redacted]", text)


class DatabaseError(Exception):
    """A configuration problem, with a message that is safe to print."""


def conninfo(url, cloud, connect_timeout, statement_timeout):
    """Turn DATABASE_URL into libpq params, with our defaults where the URL sets none.

    Returns (conninfo string, statement timeout in ms or None when the URL sets its own)."""
    if not url:
        raise DatabaseError("DATABASE_URL is not set.")
    if cloud:   # on Laravel Cloud a '+' in the user or password means a space
        url = _plus_to_space(url)
    try:
        params = conninfo_to_dict(url)
    except Exception as error:
        raise DatabaseError("DATABASE_URL is not valid: " + redact(error)) from None
    params.setdefault("connect_timeout", str(connect_timeout))
    if "statement_timeout" in params.get("options", ""):
        return make_conninfo("", **params), None
    return make_conninfo("", **params), statement_timeout * 1000


def _plus_to_space(url):
    scheme, sep, rest = url.partition("://")
    if not sep:
        return url
    end = len(rest)
    for ch in "/?#":
        i = rest.find(ch)
        if i != -1:
            end = min(end, i)
    authority = rest[:end]
    if "@" not in authority:
        return url
    userinfo, _, host = authority.rpartition("@")
    return scheme + sep + userinfo.replace("+", "%20") + "@" + host + rest[end:]


def set_statement_timeout(conn, ms):
    if ms is not None:
        conn.execute("SELECT set_config('statement_timeout', %s, false)", (str(ms),))


class Database:
    """Opens its pool on first use, so /up and commands that don't query never connect."""

    def __init__(self, config):
        self.config = config
        self._pool = None
        self._lock = threading.Lock()

    def _params(self):
        c = self.config
        return conninfo(c.database_url, c.laravel_cloud, c.db_connect_timeout, c.db_statement_timeout)

    def connect(self):
        """A dedicated connection (not from the pool), e.g. for the migration lock."""
        info, ms = self._params()
        conn = psycopg.connect(info)
        set_statement_timeout(conn, ms)
        conn.commit()
        return conn

    def pool(self):
        with self._lock:
            if self._pool is None:
                info, ms = self._params()

                def configure(conn):
                    set_statement_timeout(conn, ms)
                    conn.commit()

                self._pool = ConnectionPool(
                    info, min_size=0, max_size=self.config.db_max_connections,
                    timeout=15, configure=configure, open=False, name="app")
                self._pool.open()
            return self._pool

    def connection(self):
        """`with db.connection() as conn:` commits on success, rolls back on error."""
        return self.pool().connection()

    def close(self):
        with self._lock:
            if self._pool is not None:
                self._pool.close()
                self._pool = None
