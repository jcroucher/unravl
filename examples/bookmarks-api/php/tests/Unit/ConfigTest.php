<?php

namespace Tests\Unit;

use App\Console\Commands;
use App\Support\Database;
use App\Support\Log;
use App\Support\Request;
use PHPUnit\Framework\TestCase;
use RuntimeException;

final class ConfigTest extends TestCase
{
    private static function config(array $env): array
    {
        return (require __DIR__ . '/../../config/app.php')($env);
    }

    private static function address(array $env): string
    {
        return Commands::serveAddress(self::config($env));
    }

    public function test_defaults_are_production_without_debug(): void
    {
        $config = self::config([]);

        $this->assertSame(['production', false], [$config['env'], $config['debug']]);
    }

    public function test_listening_rules(): void
    {
        $this->assertSame('127.0.0.1:8000', self::address([]));
        $this->assertSame('[::]:3000', self::address(['PORT' => '3000']));
        $this->assertSame('[::]:8000', self::address(['PORT' => 'nope']));
        $this->assertSame('[::]:8000', self::address(['PORT' => '70000']));
        foreach (['1', 'true', 'TRUE', 'on', 'On', 'yes', 'YES'] as $value) {
            $this->assertSame('[::]:8000', self::address(['LARAVEL_CLOUD' => $value]), $value);
        }
        foreach (['0', 'false', 'no', ''] as $value) {
            $this->assertSame('127.0.0.1:8000', self::address(['LARAVEL_CLOUD' => $value]), $value);
        }
        $this->assertSame('[::]:4000', self::address(['LARAVEL_CLOUD' => 'true', 'PORT' => '4000']));
        $this->assertSame('0.0.0.0:9000', self::address(['PORT' => '3000', 'SERVER_HOST' => '0.0.0.0', 'SERVER_PORT' => '9000']));
        $this->assertSame('0.0.0.0:3000', self::address(['PORT' => '3000', 'SERVER_HOST' => '0.0.0.0']));
    }

    public function test_database_url_and_plus_in_credentials(): void
    {
        $cloud = Database::fromConfig(self::config(['LARAVEL_CLOUD' => '1', 'DATABASE_URL' => 'postgres://cloud:pre+flight@db.example:6543/main?sslmode=require']));
        $local = Database::fromConfig(self::config(['DATABASE_URL' => 'postgres://u:a+b%20c@db.example/main']));

        $this->assertSame(['cloud', 'pre flight', 'main'], [$cloud->target['username'], $cloud->target['password'], $cloud->target['database']]);
        $this->assertSame("pgsql:host='db.example';port='6543';dbname='main';sslmode='require'", $cloud->target['dsn']);
        $this->assertSame('a+b c', $local->target['password']);
        $this->assertStringContainsString("sslmode='prefer'", $local->target['dsn']);
        $this->assertSame([5, '10000ms'], [$local->target['connect_timeout'], $local->target['statement_timeout']]);
    }

    public function test_timeouts_in_the_url_win(): void
    {
        $db = Database::fromConfig(self::config(['DATABASE_URL' => 'postgres://u:p@h/d?connect_timeout=2&statement_timeout=3s', 'DB_CONNECT_TIMEOUT' => '7']));

        $this->assertSame([2, '3s'], [$db->target['connect_timeout'], $db->target['statement_timeout']]);
        $this->assertStringNotContainsString('timeout', $db->target['dsn']);
    }

    public function test_laravel_db_variables(): void
    {
        $db = Database::fromConfig(self::config(['DB_CONNECTION' => 'pgsql', 'DB_HOST' => 'pg', 'DB_PORT' => '5433', 'DB_DATABASE' => 'main', 'DB_USERNAME' => 'cloud', 'DB_PASSWORD' => 'pre flight', 'DB_SSLMODE' => 'require']));

        $this->assertSame("pgsql:host='pg';port='5433';dbname='main';sslmode='require'", $db->target['dsn']);
        $this->assertSame(['cloud', 'pre flight'], [$db->target['username'], $db->target['password']]);
    }

    public function test_production_needs_a_database(): void
    {
        $this->expectExceptionMessage('No database configured');
        Database::fromConfig(self::config(['APP_ENV' => 'production']));
    }

    public function test_local_falls_back_to_the_local_url(): void
    {
        $this->assertSame('app', Database::fromConfig(self::config(['APP_ENV' => 'local']))->target['database']);
    }

    public function test_a_malformed_database_url_never_shows_its_password(): void
    {
        Log::$stream = $log = tempnam(sys_get_temp_dir(), 'log');
        $app = require __DIR__ . '/../../bootstrap/app.php';
        try {
            $app(['APP_ENV' => 'production', 'DATABASE_URL' => 'postgres://user:s3cret-pw@:nope']);
            $this->fail('expected an exception');
        } catch (RuntimeException $e) {
            Log::error($e);
            $this->assertStringNotContainsString('s3cret-pw', $e->getMessage());
        }
        Log::error('connect to postgres://user:s3cret-pw@db/app failed');
        $this->assertStringNotContainsString('s3cret-pw', file_get_contents($log));
        $this->assertStringContainsString('postgres://[redacted]@db/app', file_get_contents($log));
        unlink($log);
    }

    public function test_bootstrap_failure_in_the_front_controller_is_a_plain_500(): void
    {
        $output = shell_exec(sprintf(
            'cd %s && APP_ENV=production DATABASE_URL=%s php -d display_errors=0 -r %s 2>&1',
            escapeshellarg(dirname(__DIR__, 2)),
            escapeshellarg('postgres://user:s3cret-pw@:nope'),
            escapeshellarg('$_SERVER["REQUEST_URI"] = "/up"; require "public/index.php";'),
        ));

        $this->assertStringContainsString('Server Error', $output);
        $this->assertStringNotContainsString('s3cret-pw', $output);
    }

    public function test_bearer_token_parsing(): void
    {
        $token = static fn (string $header) => (new Request('GET', '/', ['Authorization' => $header]))->bearerToken();

        $this->assertSame('abc', $token('Bearer abc'));
        $this->assertSame('abc', $token('bearer   abc  '));
        $this->assertNull($token('Basic abc'));
        $this->assertNull($token('Bearer a b'));
        $this->assertNull($token('Bearer a,b'));
        $this->assertNull($token('Bearer '));
    }
}
