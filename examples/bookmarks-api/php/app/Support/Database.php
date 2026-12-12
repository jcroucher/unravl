<?php

namespace App\Support;

use PDO;
use PDOStatement;
use RuntimeException;

/** One Postgres connection, opened on the first query. */
final class Database
{
    public const LOCAL_URL = 'postgres://postgres:secret@127.0.0.1:5432/app';

    private ?PDO $pdo = null;

    /** @param array{dsn: string, database: string, username: ?string, password: ?string, connect_timeout: int, statement_timeout: string} $target */
    public function __construct(public readonly array $target)
    {
    }

    /** Parse the configuration up front, so a bad DATABASE_URL fails at startup, without connecting. */
    public static function fromConfig(array $config): self
    {
        $db = $config['database'];
        $url = $db['url'];
        if ($url === null && $db['connection'] === null && $db['host'] === null) {
            if ($config['env'] === 'production') {
                throw new RuntimeException('No database configured: set DATABASE_URL (or DB_HOST and friends).');
            }
            $url = self::LOCAL_URL;
        }

        if ($url === null) {
            if (($db['connection'] ?? 'pgsql') !== 'pgsql') {
                throw new RuntimeException('Only DB_CONNECTION=pgsql is supported.');
            }
            $parts = [
                'host' => $db['host'] ?? '127.0.0.1', 'port' => $db['port'] ?? '5432', 'dbname' => $db['database'] ?? 'laravel',
                'user' => $db['username'] ?? 'root', 'pass' => $db['password'] ?? '', 'params' => ['sslmode' => $db['sslmode'] ?? 'prefer'],
            ];
        } else {
            $parts = self::parseUrl($url, $config['laravel_cloud']);
        }

        $params = $parts['params'];
        $connectTimeout = isset($params['connect_timeout']) && ctype_digit($params['connect_timeout']) ? (int) $params['connect_timeout'] : $db['connect_timeout'];
        $statementTimeout = $params['statement_timeout'] ?? ($db['statement_timeout'] * 1000) . 'ms';
        unset($params['connect_timeout'], $params['statement_timeout']);
        $params += ['sslmode' => 'prefer'];

        $dsn = ['host' => $parts['host'], 'port' => $parts['port'], 'dbname' => $parts['dbname']];
        foreach (['sslmode', 'sslrootcert', 'sslcert', 'sslkey', 'application_name', 'options'] as $key) {
            if (isset($params[$key])) {
                $dsn[$key] = $params[$key];
            }
        }
        foreach ($dsn as $key => $value) {
            if (str_contains($value, ';')) {
                throw new RuntimeException("The database $key may not contain ';'.");
            }
            $dsn[$key] = $key . "='" . addcslashes($value, "'\\") . "'";
        }

        return new self([
            'dsn' => 'pgsql:' . implode(';', $dsn),
            'database' => $parts['dbname'],
            'username' => $parts['user'],
            'password' => $parts['pass'],
            'connect_timeout' => max(1, $connectTimeout),
            'statement_timeout' => $statementTimeout,
        ]);
    }

    /** @return array{host: string, port: string, dbname: string, user: ?string, pass: ?string, params: array<string, string>} */
    private static function parseUrl(string $url, bool $cloud): array
    {
        if ($cloud) {   // On Laravel Cloud a "+" in the credentials means a space.
            $url = preg_replace_callback('~^([a-z][a-z0-9+.\-]*://)([^/?#]*)@~i', static fn ($m) => $m[1] . str_replace('+', '%20', $m[2]) . '@', $url) ?? $url;
        }
        $p = parse_url($url);
        if ($p === false || !in_array(strtolower($p['scheme'] ?? ''), ['postgres', 'postgresql'], true) || ($p['host'] ?? '') === '') {
            throw new RuntimeException('DATABASE_URL is not a valid postgres:// URL.');
        }
        $params = [];
        foreach (explode('&', $p['query'] ?? '') as $pair) {
            if ($pair !== '') {
                [$key, $value] = explode('=', $pair, 2) + [1 => ''];
                $params[rawurldecode($key)] = rawurldecode($value);
            }
        }

        return [
            'host' => trim($p['host'], '[]'),
            'port' => (string) ($p['port'] ?? 5432),
            'dbname' => rawurldecode(ltrim($p['path'] ?? '', '/')) ?: 'postgres',
            'user' => isset($p['user']) ? rawurldecode($p['user']) : null,
            'pass' => isset($p['pass']) ? rawurldecode($p['pass']) : null,
            'params' => $params,
        ];
    }

    public function pdo(): PDO
    {
        if ($this->pdo === null) {
            // pdo_pgsql appends its own connect_timeout (ATTR_TIMEOUT, 30 s by default) to the DSN.
            $pdo = new PDO($this->target['dsn'], $this->target['username'], $this->target['password'], [
                PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION,
                PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
                PDO::ATTR_TIMEOUT => $this->target['connect_timeout'],
            ]);
            $pdo->prepare("SELECT set_config('statement_timeout', ?, false)")->execute([$this->target['statement_timeout']]);
            $this->pdo = $pdo;
        }

        return $this->pdo;
    }

    public function query(string $sql, array $bindings = []): PDOStatement
    {
        $statement = $this->pdo()->prepare($sql);
        $statement->execute($bindings);

        return $statement;
    }

    /** Run $callback in a transaction; roll back if it throws. */
    public function transaction(callable $callback): mixed
    {
        $this->pdo()->beginTransaction();
        try {
            $result = $callback($this);
            $this->pdo()->commit();

            return $result;
        } catch (\Throwable $e) {
            $this->pdo()->rollBack();
            throw $e;
        }
    }
}
