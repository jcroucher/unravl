<?php

declare(strict_types=1);

namespace Tests;

use Bookmarks\Console;

final class ConsoleTest extends TestCase
{
    /** @return array{0:int,1:string,2:string} exit code, stdout, stderr */
    private function artisan(string ...$argv): array
    {
        $out = fopen('php://memory', 'w+');
        $err = fopen('php://memory', 'w+');
        $code = (new Console($this->pdo, $out, $err))->run($argv);
        rewind($out);
        rewind($err);

        return [$code, stream_get_contents($out), stream_get_contents($err)];
    }

    public function test_user_create_and_token_create(): void
    {
        [$code] = $this->artisan('user:create', 'carol@example.com', 'Carol');
        $this->assertSame(0, $code);

        [$code, $out] = $this->artisan('token:create', 'carol@example.com');
        $this->assertSame(0, $code);
        $this->assertMatchesRegularExpression('/^Token: [0-9a-f]{64}$/m', $out);

        preg_match('/^Token: (\S+)$/m', $out, $m);
        $this->assertSame(200, $this->call('GET', '/api/bookmarks', $m[1])->status);
    }

    public function test_multi_word_names_are_joined(): void
    {
        $this->artisan('user:create', 'dan@example.com', 'Dan', 'Smith');

        $this->assertSame('Dan Smith', $this->pdo->query("SELECT name FROM users")->fetchColumn());
    }

    public function test_user_create_rejects_bad_input(): void
    {
        $this->assertSame(1, $this->artisan('user:create', 'not-an-email', 'X')[0]);
        $this->assertSame(1, $this->artisan('user:create', 'only@example.com')[0]);

        $this->artisan('user:create', 'dup@example.com', 'One');
        [$code, , $err] = $this->artisan('user:create', 'DUP@example.com', 'Two');
        $this->assertSame(1, $code);
        $this->assertStringContainsString('already exists', $err);
    }

    public function test_token_create_for_unknown_user_fails(): void
    {
        [$code, $out, $err] = $this->artisan('token:create', 'ghost@example.com');

        $this->assertSame(1, $code);
        $this->assertStringNotContainsString('Token:', $out);
        $this->assertStringContainsString('No user', $err);
    }

    public function test_migrate_fresh_wipes_data_and_is_repeatable(): void
    {
        [, $token] = $this->userWithToken();
        $this->call('POST', '/api/bookmarks', $token, ['url' => 'https://example.com', 'tags' => ['a']]);

        $this->assertSame(0, $this->artisan('migrate:fresh', '--force')[0]);
        $this->assertSame(0, $this->artisan('migrate:fresh', '--force')[0]);
        $this->assertSame(0, $this->artisan('migrate')[0]);

        foreach (['users', 'api_tokens', 'bookmarks', 'bookmark_tags'] as $table) {
            $this->assertSame(0, (int) $this->pdo->query("SELECT COUNT(*) FROM {$table}")->fetchColumn(), $table);
        }
        $this->assertSame(401, $this->call('GET', '/api/bookmarks', $token)->status);

        [, $fresh] = $this->userWithToken();
        $id = $this->call('POST', '/api/bookmarks', $fresh, ['url' => 'https://example.com'])->data['data']['id'];
        $this->assertSame(1, $id, 'ids restart after a fresh migration');
    }

    public function test_unknown_command_fails(): void
    {
        $this->assertSame(1, $this->artisan('frobnicate')[0]);
        $this->assertSame(0, $this->artisan()[0]);
    }
}
