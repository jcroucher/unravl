<?php

namespace App\Support;

/**
 * Runs database/migrations/*.php (each returns ['up' => SQL, 'down' => SQL]) once each, in name
 * order, recorded in `migrations` in batches. Holds a Postgres advisory lock while it works, so
 * two deploys can't migrate at once.
 */
final class Migrator
{
    private const LOCK_KEY = 7_284_119_041;

    public function __construct(private Database $db, private string $path)
    {
    }

    /** @return list<string> the migrations that ran */
    public function migrate(): array
    {
        return $this->locked(function (): array {
            $this->db->pdo()->exec('CREATE TABLE IF NOT EXISTS migrations (id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)');
            $done = $this->db->query('SELECT migration FROM migrations')->fetchAll(\PDO::FETCH_COLUMN);
            $batch = (int) $this->db->query('SELECT COALESCE(MAX(batch), 0) FROM migrations')->fetchColumn() + 1;
            $ran = [];
            foreach ($this->files() as $name => $file) {
                if (in_array($name, $done, true)) {
                    continue;
                }
                $sql = require $file;
                $this->db->transaction(function (Database $db) use ($sql, $name, $batch): void {
                    $db->pdo()->exec($sql['up']);
                    $db->query('INSERT INTO migrations (migration, batch) VALUES (?, ?)', [$name, $batch]);
                });
                $ran[] = $name;
            }

            return $ran;
        });
    }

    /** @return list<string> the migrations rolled back */
    public function rollback(): array
    {
        return $this->locked(function (): array {
            if (!$this->db->query("SELECT to_regclass('migrations') IS NOT NULL")->fetchColumn()) {
                return [];
            }
            $rows = $this->db->query('SELECT migration FROM migrations WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY migration DESC')
                ->fetchAll(\PDO::FETCH_COLUMN);
            $files = $this->files();
            foreach ($rows as $name) {
                $sql = require $files[$name];
                $this->db->transaction(function (Database $db) use ($sql, $name): void {
                    $db->pdo()->exec($sql['down']);
                    $db->query('DELETE FROM migrations WHERE migration = ?', [$name]);
                });
            }

            return $rows;
        });
    }

    /** Drop every table in the current schema (not the schema itself), then migrate. */
    public function fresh(): array
    {
        $this->locked(function (): void {
            $tables = $this->db->query('SELECT tablename FROM pg_tables WHERE schemaname = current_schema()')->fetchAll(\PDO::FETCH_COLUMN);
            foreach ($tables as $table) {
                $this->db->pdo()->exec('DROP TABLE IF EXISTS "' . str_replace('"', '""', $table) . '" CASCADE');
            }
        });

        return $this->migrate();
    }

    /** @return array<string, string> name => file, in name order */
    private function files(): array
    {
        $files = [];
        foreach (glob($this->path . '/*.php') as $file) {
            $files[basename($file, '.php')] = $file;
        }
        ksort($files, SORT_STRING);

        return $files;
    }

    /**
     * Hold the advisory lock on this process's one connection. Waiting for it is exempt from the
     * statement timeout; the connection's previous timeout is restored once the lock is held.
     */
    private function locked(callable $work): mixed
    {
        $previous = $this->db->query('SHOW statement_timeout')->fetchColumn();
        $this->db->pdo()->exec('SET statement_timeout = 0');
        $this->db->query('SELECT pg_advisory_lock(?)', [self::LOCK_KEY]);
        $this->db->query("SELECT set_config('statement_timeout', ?, false)", [$previous]);
        try {
            return $work();
        } finally {
            $this->db->query('SELECT pg_advisory_unlock(?)', [self::LOCK_KEY]);
        }
    }
}
