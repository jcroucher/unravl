<?php

declare(strict_types=1);

namespace Bookmarks;

use PDO;

final class Database
{
    public static function defaultPath(): string
    {
        $path = getenv('DB_PATH');

        return $path !== false && $path !== '' ? $path : dirname(__DIR__) . '/database/database.sqlite';
    }

    public static function connect(?string $path = null): PDO
    {
        $path ??= self::defaultPath();
        $pdo = new PDO('sqlite:' . $path, null, null, [
            PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
            PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
            PDO::ATTR_STRINGIFY_FETCHES => false,
        ]);
        // The server and the CLI may touch the file at the same time.
        $pdo->exec('PRAGMA busy_timeout = 5000');
        $pdo->exec('PRAGMA foreign_keys = ON');

        return $pdo;
    }

    /** Create any missing tables. Safe to run repeatedly. */
    public static function migrate(PDO $pdo): void
    {
        $pdo->exec(<<<'SQL'
            CREATE TABLE IF NOT EXISTS users (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                email TEXT NOT NULL UNIQUE COLLATE NOCASE,
                name TEXT NOT NULL,
                created_at TEXT NOT NULL
            );
            CREATE TABLE IF NOT EXISTS api_tokens (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                token_hash TEXT NOT NULL UNIQUE,
                created_at TEXT NOT NULL,
                last_used_at TEXT
            );
            CREATE TABLE IF NOT EXISTS bookmarks (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                url TEXT NOT NULL,
                title TEXT,
                created_at TEXT NOT NULL
            );
            CREATE INDEX IF NOT EXISTS bookmarks_user_created ON bookmarks(user_id, created_at, id);
            CREATE TABLE IF NOT EXISTS bookmark_tags (
                bookmark_id INTEGER NOT NULL REFERENCES bookmarks(id) ON DELETE CASCADE,
                position INTEGER NOT NULL,
                tag TEXT NOT NULL,
                PRIMARY KEY (bookmark_id, tag)
            );
            CREATE INDEX IF NOT EXISTS bookmark_tags_tag ON bookmark_tags(tag);
            SQL);
    }

    public static function dropAll(PDO $pdo): void
    {
        $pdo->exec('PRAGMA foreign_keys = OFF');
        foreach (['bookmark_tags', 'bookmarks', 'api_tokens', 'users'] as $table) {
            $pdo->exec("DROP TABLE IF EXISTS {$table}");
        }
        $pdo->exec('PRAGMA foreign_keys = ON');
    }

    public static function now(): string
    {
        return (new \DateTimeImmutable('now', new \DateTimeZone('UTC')))->format('Y-m-d\TH:i:s.u\Z');
    }
}
