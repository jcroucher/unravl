# Console commands (`artisan`)

**Laravel's decision:** one console entry point with commands named `group:action`: `migrate`,
`migrate:fresh`, `migrate:rollback`, plus the app's own like `user:create`. `list` prints the
available commands. Laravel Go and Laravel Rust put the console in the same binary as the
server: no arguments serves, a command name runs that command.

## Behaviour
- PHP: `php artisan <command>`. Ruby: `bundle exec ./artisan <command>`. Compiled languages:
  `./app <command>`; `./app` alone (or `./app serve`) serves.
- Through the `run` contract: `./run artisan <command> [args...]` in every language.
- Positional arguments in the order the usage line shows; flags like `--force` anywhere.
  Missing arguments print a usage line to stderr and exit 1, naming the program the way it is
  deployed: `Usage: php artisan user:create <email> <name>` (PHP), `Usage: bundle exec ./artisan
  user:create ...` (Ruby) or `Usage: ./app user:create <email> <name>` (compiled languages),
  whatever wrapper (`./run artisan`) ran it.
- Errors go to stderr with exit code 1; success exits 0.
- Output a human reads, one fact per line. A secret shown once (an API token) is printed on its
  own line as `Token: <token>` with a reminder that it won't be shown again.
- Commands use the same bootstrap and config as the server.

## Bespoke (default)
A map from command name to function. Keep command logic in models or small functions so tests
can call it without spawning a process.

## Escalate when
- Many commands with flags, help text, prompts: the language's established CLI library
  (`symfony/console`, `cobra`, `clap`...). Rare below a dozen commands.

## Tests
- Test the functions the commands call, including `--force` handling. One smoke test may run
  `list` and check exit code 0.
