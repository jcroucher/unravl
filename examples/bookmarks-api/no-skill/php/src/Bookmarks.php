<?php

declare(strict_types=1);

namespace Bookmarks;

use PDO;

/** Data access for bookmarks. Every method is scoped to one user. */
final class Bookmarks
{
    public function __construct(private PDO $pdo)
    {
    }

    /** @return list<array<string,mixed>> newest first */
    public function listFor(int $userId, ?string $tag = null): array
    {
        $sql = 'SELECT b.id, b.url, b.title, b.created_at FROM bookmarks b WHERE b.user_id = :user';
        $params = ['user' => $userId];
        if ($tag !== null) {
            $sql .= ' AND EXISTS (SELECT 1 FROM bookmark_tags t WHERE t.bookmark_id = b.id AND t.tag = :tag)';
            $params['tag'] = $tag;
        }
        $sql .= ' ORDER BY b.created_at DESC, b.id DESC';

        $stmt = $this->pdo->prepare($sql);
        $stmt->execute($params);
        $rows = $stmt->fetchAll();

        $tags = $this->tagsFor(array_column($rows, 'id'));

        return array_map(fn (array $row) => $this->present($row, $tags[$row['id']] ?? []), $rows);
    }

    /** @param list<string> $tags */
    public function create(int $userId, string $url, ?string $title, array $tags): array
    {
        $this->pdo->beginTransaction();
        try {
            $now = Database::now();
            $stmt = $this->pdo->prepare('INSERT INTO bookmarks (user_id, url, title, created_at) VALUES (?, ?, ?, ?)');
            $stmt->execute([$userId, $url, $title, $now]);
            $id = (int) $this->pdo->lastInsertId();

            $tagStmt = $this->pdo->prepare('INSERT INTO bookmark_tags (bookmark_id, position, tag) VALUES (?, ?, ?)');
            foreach (array_values($tags) as $i => $tag) {
                $tagStmt->execute([$id, $i, $tag]);
            }
            $this->pdo->commit();
        } catch (\Throwable $e) {
            $this->pdo->rollBack();
            throw $e;
        }

        return $this->present(['id' => $id, 'url' => $url, 'title' => $title, 'created_at' => $now], array_values($tags));
    }

    /** Returns false when the bookmark does not exist or belongs to someone else. */
    public function delete(int $userId, int $id): bool
    {
        $stmt = $this->pdo->prepare('DELETE FROM bookmarks WHERE id = ? AND user_id = ?');
        $stmt->execute([$id, $userId]);

        return $stmt->rowCount() > 0;
    }

    /** @param list<int> $ids @return array<int, list<string>> */
    private function tagsFor(array $ids): array
    {
        if ($ids === []) {
            return [];
        }
        $placeholders = implode(',', array_fill(0, count($ids), '?'));
        $stmt = $this->pdo->prepare(
            "SELECT bookmark_id, tag FROM bookmark_tags WHERE bookmark_id IN ({$placeholders}) ORDER BY bookmark_id, position"
        );
        $stmt->execute($ids);

        $out = [];
        foreach ($stmt->fetchAll() as $row) {
            $out[(int) $row['bookmark_id']][] = $row['tag'];
        }

        return $out;
    }

    /** @param list<string> $tags */
    private function present(array $row, array $tags): array
    {
        return [
            'id' => (int) $row['id'],
            'url' => $row['url'],
            'title' => $row['title'],
            'tags' => $tags,
            'created_at' => $row['created_at'],
        ];
    }
}
