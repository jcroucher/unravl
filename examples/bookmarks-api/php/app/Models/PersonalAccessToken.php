<?php

namespace App\Models;

use App\Support\Database;

final class PersonalAccessToken
{
    /** Issue a token: returns the plain "<id>|<secret>", shown once; only sha256(secret) is stored. */
    public static function create(Database $db, int $userId, string $name = 'cli'): string
    {
        $secret = bin2hex(random_bytes(32));
        $id = $db->query(
            'INSERT INTO personal_access_tokens (user_id, name, token, created_at) VALUES (?, ?, ?, ?) RETURNING id',
            [$userId, $name, hash('sha256', $secret), gmdate('Y-m-d H:i:s')],
        )->fetchColumn();

        return "$id|$secret";
    }

    public static function find(Database $db, int $id): ?array
    {
        return $db->query('SELECT * FROM personal_access_tokens WHERE id = ?', [$id])->fetch() ?: null;
    }

    public static function touch(Database $db, int $id): void
    {
        $db->query('UPDATE personal_access_tokens SET last_used_at = ? WHERE id = ?', [gmdate('Y-m-d H:i:s'), $id]);
    }
}
