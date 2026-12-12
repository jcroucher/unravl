<?php

namespace App\Console;

use App\Models\PersonalAccessToken;
use App\Models\User;
use App\Support\Application;
use App\Support\Migrator;

/** `php artisan <command>`: a map from command name to method. */
final class Commands
{
    public const COMMANDS = [
        'list' => 'List the commands',
        'serve' => 'Serve the app with PHP\'s built-in server (development)',
        'migrate' => 'Run the database migrations',
        'migrate:rollback' => 'Roll back the last batch of migrations',
        'migrate:fresh' => 'Drop all tables and run every migration',
        'user:create' => 'Create a user: user:create <email> <name>',
        'token:create' => 'Create an API token for a user: token:create <email> [name]',
    ];

    /** @param resource $out @param resource $err */
    public function __construct(private Application $app, private $out = STDOUT, private $err = STDERR)
    {
    }

    public function run(array $argv): int
    {
        $flags = array_values(array_filter($argv, static fn ($a) => str_starts_with($a, '--')));
        $args = array_values(array_filter($argv, static fn ($a) => !str_starts_with($a, '--')));
        $name = $args[0] ?? 'list';
        $force = in_array('--force', $flags, true);

        return match ($name) {
            'list' => $this->list(),
            'serve' => $this->serve(),
            'migrate', 'migrate:rollback', 'migrate:fresh' => $this->migrate($name, $force),
            'user:create' => $this->createUser($args[1] ?? null, $args[2] ?? null),
            'token:create' => $this->createToken($args[1] ?? null, $args[2] ?? 'cli'),
            default => $this->fail("Command \"$name\" is not defined. Run: php artisan list"),
        };
    }

    private function list(): int
    {
        foreach (self::COMMANDS as $name => $description) {
            $this->line(sprintf('  %-18s %s', $name, $description));
        }

        return 0;
    }

    /** "host:port" for php -S, from the listening rules in config/app.php. */
    public static function serveAddress(array $config): string
    {
        $host = $config['server']['host'];

        return (str_contains($host, ':') ? "[$host]" : $host) . ':' . $config['server']['port'];
    }

    /** PHP reports an oversized body (over post_max_size) before the app runs: keep that out of the response. */
    private function serve(): int
    {
        $root = dirname(__DIR__, 2);
        $this->line('Serving on http://' . self::serveAddress($this->app->config));
        $process = proc_open([PHP_BINARY, '-d', 'display_errors=0', '-S', self::serveAddress($this->app->config), '-t', "$root/public", "$root/public/index.php"], [STDIN, STDOUT, STDERR], $pipes);

        return $process === false ? 1 : proc_close($process);
    }

    private function migrate(string $command, bool $force): int
    {
        if (!self::allowedToRun($this->app->config, $force)) {
            return $this->fail('Application in production. Use --force to run.');
        }
        $migrator = new Migrator($this->app->db, dirname(__DIR__, 2) . '/database/migrations');
        if ($command === 'migrate:fresh') {
            $this->line('Dropped all tables.');
        }
        $names = match ($command) {
            'migrate' => $migrator->migrate(),
            'migrate:rollback' => $migrator->rollback(),
            'migrate:fresh' => $migrator->fresh(),
        };
        if ($names === []) {
            $this->line($command === 'migrate:rollback' ? 'Nothing to rollback.' : 'Nothing to migrate.');
        }
        foreach ($names as $name) {
            $this->line(($command === 'migrate:rollback' ? 'Rolled back: ' : 'Migrated: ') . $name);
        }

        return 0;
    }

    /** In production, migrations refuse to run without --force. */
    public static function allowedToRun(array $config, bool $force): bool
    {
        return $force || $config['env'] !== 'production';
    }

    private function createUser(?string $email, ?string $name): int
    {
        $email = $email === null ? '' : User::normaliseEmail($email);
        $name = trim((string) $name);
        if ($email === '' || $name === '') {
            return $this->fail('Usage: php artisan user:create <email> <name>');
        }
        if (!filter_var($email, FILTER_VALIDATE_EMAIL)) {
            return $this->fail('The email field must be a valid email address.');
        }
        if (User::findByEmail($this->app->db, $email) !== null) {
            return $this->fail('The email has already been taken.');
        }
        $user = User::create($this->app->db, $email, $name);
        $this->line("User created: {$user['email']} (id {$user['id']})");

        return 0;
    }

    private function createToken(?string $email, string $name): int
    {
        if ($email === null || trim($email) === '') {
            return $this->fail('Usage: php artisan token:create <email> [name]');
        }
        $user = User::findByEmail($this->app->db, $email);
        if ($user === null) {
            return $this->fail('No user with the email ' . User::normaliseEmail($email) . '.');
        }
        $token = PersonalAccessToken::create($this->app->db, (int) $user['id'], $name);
        $this->line("Token created for {$user['email']}.");
        $this->line("Token: $token");
        $this->line('Copy it now: it will not be shown again.');

        return 0;
    }

    private function line(string $text): void
    {
        fwrite($this->out, $text . "\n");
    }

    private function fail(string $message): int
    {
        fwrite($this->err, $message . "\n");

        return 1;
    }
}
