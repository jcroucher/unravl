"""Typed config, read from the environment (and `.env` locally) once at startup."""
import os
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TRUE = {"1", "true", "on", "yes"}


def load_dotenv(path):
    """KEY=value lines, # comments, optional quotes. Never overrides real variables."""
    values = {}
    try:
        text = Path(path).read_text(encoding="utf-8")
    except OSError:
        return values
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.partition("=")
        key, value = key.strip().removeprefix("export ").strip(), value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
            value = value[1:-1]
        values[key] = value
    return values


def _int(value, default):
    try:
        number = int(str(value).strip())
    except (TypeError, ValueError):
        return default
    return number if number > 0 else default


@dataclass(frozen=True)
class Config:
    app_env: str
    app_debug: bool
    database_url: str
    laravel_cloud: bool
    server_host: str
    server_port: int
    shutdown_timeout: int
    db_connect_timeout: int
    db_statement_timeout: int
    db_max_connections: int

    @property
    def production(self):
        return self.app_env == "production"


def load(env=None, dotenv=True):
    """Build the config from `env` (default os.environ), with `.env` underneath it."""
    source = dict(load_dotenv(ROOT / ".env")) if dotenv else {}
    source.update(os.environ if env is None else env)
    get = lambda key, default="": source.get(key, default)

    cloud = get("LARAVEL_CLOUD").strip().lower() in TRUE
    host, port = "127.0.0.1", 8000
    port_env = get("PORT").strip()
    if port_env or cloud:
        host = "::"
        port = _port(port_env, port)
    if get("SERVER_HOST").strip():
        host = get("SERVER_HOST").strip()
    if get("SERVER_PORT").strip():
        port = _port(get("SERVER_PORT"), port)

    return Config(
        app_env=get("APP_ENV", "production").strip() or "production",
        app_debug=get("APP_DEBUG", "false").strip().lower() in TRUE,
        database_url=get("DATABASE_URL").strip(),
        laravel_cloud=cloud,
        server_host=host,
        server_port=port,
        shutdown_timeout=_int(get("SERVER_SHUTDOWN_TIMEOUT"), 20),
        db_connect_timeout=_int(get("DB_CONNECT_TIMEOUT"), 5),
        db_statement_timeout=_int(get("DB_STATEMENT_TIMEOUT"), 10),
        db_max_connections=_int(get("DB_MAX_CONNECTIONS"), 10),
    )


def _port(value, default):
    port = _int(value, default)
    return port if 0 < port < 65536 else default
