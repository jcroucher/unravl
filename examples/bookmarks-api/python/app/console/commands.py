"""`python -m app <command>`: Laravel's artisan commands for this app."""
import sys

from app.models.personal_access_token import PersonalAccessToken
from app.models.user import User
from app.support import migrator
from app.support.validator import is_email

PROGRAM = "python -m app"


class CommandError(Exception):
    """Printed to stderr; exit code 1."""


def _production_guard(app, flags):
    if app.config.production and "--force" not in flags:
        raise CommandError("Application in production. Use --force to run.")


def migrate(app, args, flags, out):
    _production_guard(app, flags)
    migrator.migrate(app.db, out)


def migrate_fresh(app, args, flags, out):
    _production_guard(app, flags)
    migrator.fresh(app.db, out)


def migrate_rollback(app, args, flags, out):
    _production_guard(app, flags)
    migrator.rollback(app.db, out)


def user_create(app, args, flags, out):
    if len(args) != 2:
        raise CommandError(f"Usage: {PROGRAM} user:create <email> <name>")
    email, name = User.normalise_email(args[0]), args[1].strip()
    errors = []
    if not email:
        errors.append("The email field is required.")
    elif not is_email(email):
        errors.append("The email field must be a valid email address.")
    elif len(email) > 255:
        errors.append("The email field must not be greater than 255 characters.")
    if not name:
        errors.append("The name field is required.")
    elif len(name) > 255:
        errors.append("The name field must not be greater than 255 characters.")
    if not errors and User.find_by_email(app.db, email):
        errors.append("The email has already been taken.")
    if errors:
        raise CommandError("\n".join(errors))
    user = User.create(app.db, email, name)
    out(f"User created: {user.email} (id {user.id})")


def token_create(app, args, flags, out):
    if len(args) not in (1, 2):
        raise CommandError(f"Usage: {PROGRAM} token:create <email> [name]")
    name = args[1].strip() if len(args) == 2 and args[1].strip() else "cli"
    user = User.find_by_email(app.db, args[0])
    if user is None:
        raise CommandError(f"No user with email {User.normalise_email(args[0])}.")
    token = PersonalAccessToken.issue(app.db, user.id, name)
    out(f"Token: {token}")
    out("Copy it now: it won't be shown again.")


def list_commands(app, args, flags, out):
    for name, (_, description) in COMMANDS.items():
        out(f"  {name:<18} {description}")


COMMANDS = {
    "list": (list_commands, "List commands"),
    "migrate": (migrate, "Run the database migrations"),
    "migrate:fresh": (migrate_fresh, "Drop all tables and re-run all migrations"),
    "migrate:rollback": (migrate_rollback, "Roll back the last batch of migrations"),
    "user:create": (user_create, "Create a user: user:create <email> <name>"),
    "token:create": (token_create, "Create an API token: token:create <email> [name]"),
}


def run(app, argv, out=print, err=None):
    """Returns the exit code. Errors go to stderr, with credentials removed."""
    from app.support.db import redact
    err = err or (lambda line: print(line, file=sys.stderr))
    name, rest = argv[0], argv[1:]
    flags = [a for a in rest if a.startswith("--")]
    args = [a for a in rest if not a.startswith("--")]
    if name not in COMMANDS:
        err(f'Command "{name}" is not defined. Run "{PROGRAM} list".')
        return 1
    try:
        COMMANDS[name][0](app, args, flags, out)
    except CommandError as error:
        err(str(error))
        return 1
    except Exception as error:
        err(f"{type(error).__name__}: {redact(error)}")
        return 1
    return 0
