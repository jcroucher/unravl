<?php

namespace Tests\Feature;

use App\Console\Commands;
use App\Models\User;
use Tests\TestCase;

final class ConsoleTest extends TestCase
{
    /** @return array{0: int, 1: string, 2: string} exit code, stdout, stderr */
    private function artisan(string ...$argv): array
    {
        [$out, $err] = [fopen('php://memory', 'w+'), fopen('php://memory', 'w+')];
        $code = (new Commands($this->app, $out, $err))->run($argv);
        rewind($out);
        rewind($err);

        return [$code, stream_get_contents($out), stream_get_contents($err)];
    }

    public function test_list(): void
    {
        [$code, $out] = $this->artisan('list');

        $this->assertSame(0, $code);
        $this->assertStringContainsString('user:create', $out);
        $this->assertStringContainsString('token:create', $out);
    }

    public function test_user_create_stores_the_email_trimmed_and_lowercased(): void
    {
        [$code, $out] = $this->artisan('user:create', ' Ann@Example.COM ', 'Ann Smith');

        $this->assertSame(0, $code);
        $this->assertStringContainsString('ann@example.com', $out);
        $user = User::findByEmail($this->app->db, 'ANN@example.com');
        $this->assertSame(['ann@example.com', 'Ann Smith'], [$user['email'], $user['name']]);
    }

    public function test_user_create_rejects_duplicates_bad_emails_and_missing_arguments(): void
    {
        $this->artisan('user:create', 'ann@example.com', 'Ann');

        $this->assertSame([1, '', "The email has already been taken.\n"], $this->artisan('user:create', 'ANN@example.com', 'Other'));
        $this->assertSame([1, '', "The email field must be a valid email address.\n"], $this->artisan('user:create', 'nope', 'Nope'));
        $this->assertSame([1, '', "Usage: php artisan user:create <email> <name>\n"], $this->artisan('user:create', 'bob@example.com'));
    }

    public function test_token_create_prints_the_token_once(): void
    {
        $this->artisan('user:create', 'ann@example.com', 'Ann');

        [$code, $out] = $this->artisan('token:create', 'Ann@example.com');

        $this->assertSame(0, $code);
        $this->assertMatchesRegularExpression('/^Token: [0-9]+\|[0-9a-f]{64}$/m', $out);
        preg_match('/^Token: (\S+)$/m', $out, $m);
        $this->assertSame(200, $this->call('GET', '/api/bookmarks', headers: ['Authorization' => "Bearer $m[1]"])->status);
        $this->assertStringNotContainsString(explode('|', $m[1])[1], json_encode($this->app->db->query('SELECT * FROM personal_access_tokens')->fetchAll()));
    }

    public function test_token_create_errors(): void
    {
        $this->assertSame([1, '', "Usage: php artisan token:create <email> [name]\n"], $this->artisan('token:create'));
        $this->assertSame([1, '', "No user with the email bob@example.com.\n"], $this->artisan('token:create', 'bob@example.com'));
    }

    public function test_unknown_command(): void
    {
        [$code, , $err] = $this->artisan('nope');

        $this->assertSame(1, $code);
        $this->assertStringContainsString('not defined', $err);
    }
}
