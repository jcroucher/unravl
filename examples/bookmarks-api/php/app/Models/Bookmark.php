<?php

namespace App\Models;

use App\Support\Database;
use UnexpectedValueException;

final class Bookmark
{
    /** The user's bookmarks, newest first, optionally only those with $tag. */
    public static function forUser(Database $db, int $userId, ?string $tag = null): array
    {
        $sql = 'SELECT * FROM bookmarks WHERE user_id = ?';
        $bindings = [$userId];
        if ($tag !== null) {
            $sql .= ' AND tags @> ?::jsonb';
            $bindings[] = json_encode([$tag], JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR);
        }

        return $db->query($sql . ' ORDER BY created_at DESC, id DESC', $bindings)->fetchAll();
    }

    /** @param array{url: string, title: ?string, tags: list<string>} $fields */
    public static function create(Database $db, int $userId, array $fields): array
    {
        $now = gmdate('Y-m-d H:i:s');

        return $db->query(
            'INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at) VALUES (?, ?, ?, ?::jsonb, ?, ?) RETURNING *',
            [$userId, $fields['url'], $fields['title'], json_encode($fields['tags'], JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR), $now, $now],
        )->fetch();
    }

    public static function find(Database $db, int $id): ?array
    {
        return $db->query('SELECT * FROM bookmarks WHERE id = ?', [$id])->fetch() ?: null;
    }

    public static function delete(Database $db, int $id): void
    {
        $db->query('DELETE FROM bookmarks WHERE id = ?', [$id]);
    }

    /** The API resource: fields in this order, timestamps last, in Laravel's format. */
    public static function toResource(array $row): array
    {
        $tags = json_decode($row['tags'], true, 512, JSON_THROW_ON_ERROR);
        if (!is_array($tags) || !array_is_list($tags) || array_filter($tags, 'is_string') !== $tags) {
            throw new UnexpectedValueException("Bookmark {$row['id']} has tags that aren't a list of strings.");
        }

        return [
            'id' => (int) $row['id'],
            'url' => $row['url'],
            'title' => $row['title'],
            'tags' => $tags,
            'created_at' => str_replace(' ', 'T', $row['created_at']) . '.000000Z',
        ];
    }
}
