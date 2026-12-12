<?php

// Typed configuration, built once from the environment (real variables win over .env).

return static function (array $env): array {
    $bool = static fn (?string $v): bool => in_array(strtolower(trim((string) $v)), ['1', 'true', 'on', 'yes'], true);
    $int = static fn (?string $v, int $default): int => ($v !== null && preg_match('/^\s*[0-9]{1,9}\s*$/', $v)) ? (int) $v : $default;
    $str = static fn (string $key): ?string => isset($env[$key]) && $env[$key] !== '' ? (string) $env[$key] : null;

    $cloud = $bool($str('LARAVEL_CLOUD'));
    $portEnv = $str('PORT');
    $onHost = $portEnv !== null || $cloud;
    $port = ($portEnv !== null && preg_match('/^[0-9]{1,5}$/', $portEnv) && (int) $portEnv >= 1 && (int) $portEnv <= 65535) ? (int) $portEnv : 8000;
    $serverPort = $str('SERVER_PORT');

    return [
        'env' => $str('APP_ENV') ?? 'production',
        'debug' => $bool($str('APP_DEBUG') ?? 'false'),
        'laravel_cloud' => $cloud,
        'server' => [
            'host' => $str('SERVER_HOST') ?? ($onHost ? '::' : '127.0.0.1'),
            'port' => ($serverPort !== null && preg_match('/^[0-9]{1,5}$/', $serverPort) && (int) $serverPort >= 1 && (int) $serverPort <= 65535)
                ? (int) $serverPort
                : ($onHost ? $port : 8000),
        ],
        'database' => [
            'url' => $str('DATABASE_URL'),
            'connection' => $str('DB_CONNECTION'),
            'host' => $str('DB_HOST'),
            'port' => $str('DB_PORT'),
            'database' => $str('DB_DATABASE'),
            'username' => $str('DB_USERNAME'),
            'password' => $env['DB_PASSWORD'] ?? null,
            'sslmode' => $str('DB_SSLMODE'),
            'connect_timeout' => $int($str('DB_CONNECT_TIMEOUT'), 5),
            'statement_timeout' => $int($str('DB_STATEMENT_TIMEOUT'), 10),
        ],
    ];
};
