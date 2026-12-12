<?php

namespace App\Models;

use App\Support\Database;

final class User
{
    /** Emails are stored trimmed and lowercased, and looked up the same way. */
    public static function normaliseEmail(string $email): string
    {
        return mb_strtolower(trim($email));
    }

    public static function create(Database $db, string $email, string $name): array
    {
        $now = gmdate('Y-m-d H:i:s');

        return $db->query(
            'INSERT INTO users (name, email, created_at, updated_at) VALUES (?, ?, ?, ?) RETURNING *',
            [$name, self::normaliseEmail($email), $now, $now],
        )->fetch();
    }

    public static function find(Database $db, int $id): ?array
    {
        return $db->query('SELECT * FROM users WHERE id = ?', [$id])->fetch() ?: null;
    }

    public static function findByEmail(Database $db, string $email): ?array
    {
        return $db->query('SELECT * FROM users WHERE email = ?', [self::normaliseEmail($email)])->fetch() ?: null;
    }
}
