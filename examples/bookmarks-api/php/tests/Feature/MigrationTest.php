<?php

namespace Tests\Feature;

use App\Console\Commands;
use App\Support\Migrator;
use Tests\TestCase;

final class MigrationTest extends TestCase
{
    public function test_migrate_rollback_and_migrate_again(): void
    {
        $migrator = new Migrator($this->app->db, __DIR__ . '/../../database/migrations');

        $this->assertSame([], $migrator->migrate());
        $this->assertCount(3, $migrator->rollback());
        $this->assertFalse((bool) $this->app->db->query("SELECT to_regclass('bookmarks') IS NOT NULL")->fetchColumn());
        $this->assertCount(3, $migrator->migrate());
        $this->assertSame([], $migrator->migrate());
        $this->assertSame(1, (int) $this->app->db->query('SELECT MAX(batch) FROM migrations')->fetchColumn());
        $this->assertSame('10s', $this->app->db->query('SHOW statement_timeout')->fetchColumn());
    }

    public function test_production_refuses_without_force(): void
    {
        $app = (require __DIR__ . '/../../bootstrap/app.php')(static::testEnv(['APP_ENV' => 'production']));
        [$out, $err] = [fopen('php://memory', 'w+'), fopen('php://memory', 'w+')];

        foreach (['migrate', 'migrate:rollback', 'migrate:fresh'] as $command) {
            $this->assertSame(1, (new Commands($app, $out, $err))->run([$command]), $command);
        }
        rewind($err);
        $this->assertStringContainsString('Application in production. Use --force to run.', stream_get_contents($err));
        $this->assertSame(0, (new Commands($app, $out, $err))->run(['migrate', '--force']));
        $this->assertTrue(Commands::allowedToRun(['env' => 'local'], false));
        $this->assertFalse(Commands::allowedToRun(['env' => 'production'], false));
    }
}
