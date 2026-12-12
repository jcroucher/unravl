"""Entry point: `python -m app` (or `serve`) serves; `python -m app <command>` runs a command."""
import logging
import sys

from app import config as app_config
from app.bootstrap import create_app
from app.console.commands import run
from app.support.db import DatabaseError, conninfo, redact


class Redact(logging.Filter):
    """Libraries log too (psycopg-pool): no credentials reach stderr from any logger."""

    def filter(self, record):
        record.msg, record.args = redact(record.getMessage()), None
        return True


def main(argv):
    logging.basicConfig(stream=sys.stderr, level=logging.INFO, format="[%(asctime)s] %(levelname)s %(message)s")
    for handler in logging.getLogger().handlers:
        handler.addFilter(Redact())
    config = app_config.load()
    if config.production:
        try:   # no usable DATABASE_URL in production: stop now, never fall back
            conninfo(config.database_url, config.laravel_cloud, 1, 1)
        except DatabaseError as error:
            print(f"{error} DATABASE_URL is required in production.", file=sys.stderr)
            return 1
    app = create_app(config)
    if not argv or argv[0] == "serve":
        from app.support.server import serve
        serve(app, config)
        return 0
    try:
        return run(app, argv)
    finally:
        app.db.close()


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
