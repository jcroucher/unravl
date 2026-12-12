<?php

declare(strict_types=1);

namespace Bookmarks;

use PDO;

final class Users
{
    public function __construct(private PDO $pdo)
    {
    }

    /** @return array{id:int,email:string,name:string}|null */
    public function findByEmail(string $email): ?array
    {
        $stmt = $this->pdo->prepare('SELECT id, email, name FROM users WHERE email = ?');
        $stmt->execute([$email]);
        $row = $stmt->fetch();

        return $row === false ? null : $row;
    }

    /** @return array{id:int,email:string,name:string} */
    public function create(string $email, string $name): array
    {
        $email = trim($email);
        $name = trim($name);
        if (filter_var($email, FILTER_VALIDATE_EMAIL) === false) {
            throw new \InvalidArgumentException("Invalid email address: {$email}");
        }
        if ($name === '') {
            throw new \InvalidArgumentException('Name must not be empty.');
        }
        if ($this->findByEmail($email) !== null) {
            throw new \InvalidArgumentException("A user with email {$email} already exists.");
        }

        $stmt = $this->pdo->prepare('INSERT INTO users (email, name, created_at) VALUES (?, ?, ?)');
        $stmt->execute([$email, $name, Database::now()]);

        return ['id' => (int) $this->pdo->lastInsertId(), 'email' => $email, 'name' => $name];
    }

    /**
     * Issue a new token. Only a SHA-256 hash is stored, so the plain token
     * is returned once and cannot be recovered later.
     */
    public function createToken(int $userId): string
    {
        $token = bin2hex(random_bytes(32));
        $stmt = $this->pdo->prepare('INSERT INTO api_tokens (user_id, token_hash, created_at) VALUES (?, ?, ?)');
        $stmt->execute([$userId, hash('sha256', $token), Database::now()]);

        return $token;
    }

    /** @return array{id:int,email:string,name:string}|null */
    public function findByToken(string $token): ?array
    {
        if ($token === '') {
            return null;
        }
        $stmt = $this->pdo->prepare(
            'SELECT u.id, u.email, u.name FROM api_tokens t JOIN users u ON u.id = t.user_id WHERE t.token_hash = ?'
        );
        $stmt->execute([hash('sha256', $token)]);
        $row = $stmt->fetch();

        return $row === false ? null : $row;
    }
}
