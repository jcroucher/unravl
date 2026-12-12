<?php

namespace Tests;

use App\Models\PersonalAccessToken;
use App\Models\User;
use App\Support\Application;
use App\Support\Log;
use App\Support\Migrator;
use App\Support\Request;
use App\Support\Response;
use PHPUnit\Framework\TestCase as BaseTestCase;
use RuntimeException;

abstract class TestCase extends BaseTestCase
{
    protected Application $app;

    /** Every key the tests set, so a developer's .env can't change results. */
    protected static function testEnv(array $overrides = []): array
    {
        return $overrides + [
            'APP_ENV' => 'testing',
            'APP_DEBUG' => 'false',
            'DATABASE_URL' => getenv('DATABASE_URL') ?: 'postgres://postgres:secret@127.0.0.1:5432/app_test',
        ];
    }

    protected function setUp(): void
    {
        Log::$stream = 'php://memory';
        $this->app = (require __DIR__ . '/../bootstrap/app.php')(static::testEnv());
        if (!str_ends_with($this->app->db->target['database'], '_test')) {
            throw new RuntimeException('Refusing to reset a database whose name does not end in _test.');
        }
        (new Migrator($this->app->db, __DIR__ . '/../database/migrations'))->fresh();
    }

    protected function call(string $method, string $uri, mixed $json = null, array $headers = [], ?string $raw = null): Response
    {
        $headers += ['Accept' => 'application/json'];
        if ($json !== null || $raw !== null) {
            $headers += ['Content-Type' => 'application/json'];
        }
        $content = $raw ?? ($json === null ? '' : json_encode($json, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE));

        return $this->app->handle(new Request($method, $uri, $headers, $content));
    }

    protected function createUser(string $email = 'ann@example.com', string $name = 'Ann'): array
    {
        return User::create($this->app->db, $email, $name);
    }

    /** Headers that authenticate as $user (a fresh token each time). */
    protected function actingAs(array $user): array
    {
        return ['Authorization' => 'Bearer ' . PersonalAccessToken::create($this->app->db, (int) $user['id'])];
    }
}
