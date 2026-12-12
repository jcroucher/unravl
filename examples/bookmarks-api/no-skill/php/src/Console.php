<?php

declare(strict_types=1);

namespace Bookmarks;

use PDO;

/** The `artisan` command-line tool for admins. */
final class Console
{
    /** @param resource $out @param resource $err */
    public function __construct(private PDO $pdo, private $out = STDOUT, private $err = STDERR)
    {
    }

    /** @param list<string> $argv arguments after the script name */
    public function run(array $argv): int
    {
        // Flags such as --force are accepted and ignored: there is no
        // production/confirmation mode to override.
        $args = array_values(array_filter($argv, fn ($a) => !str_starts_with($a, '--')));
        $command = array_shift($args);

        try {
            return match ($command) {
                'migrate' => $this->migrate(),
                'migrate:fresh' => $this->migrateFresh(),
                'user:create' => $this->createUser($args),
                'token:create' => $this->createToken($args),
                null, 'list', 'help' => $this->help(),
                default => $this->fail("Unknown command: {$command}"),
            };
        } catch (\InvalidArgumentException $e) {
            return $this->fail($e->getMessage());
        }
    }

    private function migrate(): int
    {
        Database::migrate($this->pdo);
        $this->line('Database schema is up to date.');

        return 0;
    }

    private function migrateFresh(): int
    {
        Database::dropAll($this->pdo);
        Database::migrate($this->pdo);
        $this->line('Dropped all tables and recreated the schema.');

        return 0;
    }

    /** @param list<string> $args */
    private function createUser(array $args): int
    {
        if (count($args) < 2) {
            return $this->fail('Usage: artisan user:create <email> <name>');
        }
        $email = array_shift($args);
        $name = implode(' ', $args); // allow unquoted multi-word names

        $user = (new Users($this->pdo))->create($email, $name);
        $this->line("User created: {$user['email']} ({$user['name']}), id {$user['id']}");

        return 0;
    }

    /** @param list<string> $args */
    private function createToken(array $args): int
    {
        if (count($args) !== 1) {
            return $this->fail('Usage: artisan token:create <email>');
        }
        $users = new Users($this->pdo);
        $user = $users->findByEmail($args[0]);
        if ($user === null) {
            return $this->fail("No user with email {$args[0]}.");
        }

        $token = $users->createToken((int) $user['id']);
        $this->line("Token created for {$user['email']}. It is shown only once:");
        $this->line("Token: {$token}");

        return 0;
    }

    private function help(): int
    {
        $this->line(<<<'TXT'
            Usage: artisan <command> [arguments]

              migrate                      Create any missing tables
              migrate:fresh [--force]      Drop all tables and recreate the schema
              user:create <email> <name>   Create a user
              token:create <email>         Issue an API token for a user
            TXT);

        return 0;
    }

    private function line(string $text): void
    {
        fwrite($this->out, $text . PHP_EOL);
    }

    private function fail(string $message): int
    {
        fwrite($this->err, "Error: {$message}" . PHP_EOL);

        return 1;
    }
}
