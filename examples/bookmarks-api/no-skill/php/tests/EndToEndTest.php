<?php

declare(strict_types=1);

namespace Tests;

/**
 * Drives the real `artisan` script and the real front controller through
 * PHP's built-in web server, using a throwaway SQLite file.
 */
final class EndToEndTest extends \PHPUnit\Framework\TestCase
{
    private static string $dbPath;
    private static int $port;
    /** @var resource */
    private static $server;

    public static function setUpBeforeClass(): void
    {
        self::$dbPath = tempnam(sys_get_temp_dir(), 'bookmarks-e2e-') . '.sqlite';
        self::artisan('migrate:fresh', '--force');

        $root = dirname(__DIR__);
        self::$port = 18000 + random_int(0, 999);
        self::$server = proc_open(
            [PHP_BINARY, '-S', '127.0.0.1:' . self::$port, '-t', "{$root}/public", "{$root}/public/index.php"],
            [0 => ['pipe', 'r'], 1 => ['file', '/dev/null', 'w'], 2 => ['file', '/dev/null', 'w']],
            $pipes,
            null,
            ['DB_PATH' => self::$dbPath],
        );

        for ($i = 0; $i < 50; $i++) {
            if (@fsockopen('127.0.0.1', self::$port) !== false) {
                return;
            }
            usleep(100_000);
        }
        throw new \RuntimeException('Built-in server did not start');
    }

    public static function tearDownAfterClass(): void
    {
        proc_terminate(self::$server);
        proc_close(self::$server);
        @unlink(self::$dbPath);
    }

    /** @return array{0:int,1:string} */
    private static function artisan(string ...$args): array
    {
        $cmd = array_merge([PHP_BINARY, dirname(__DIR__) . '/artisan'], $args);
        $proc = proc_open($cmd, [1 => ['pipe', 'w'], 2 => ['pipe', 'w']], $pipes, null, ['DB_PATH' => self::$dbPath]);
        $out = stream_get_contents($pipes[1]) . stream_get_contents($pipes[2]);

        return [proc_close($proc), $out];
    }

    /** @return array{0:int,1:mixed,2:string} status, decoded body, raw headers */
    private function http(string $method, string $path, ?string $token = null, ?array $json = null): array
    {
        $headers = ['Accept: application/json'];
        if ($token !== null) {
            $headers[] = "Authorization: Bearer {$token}";
        }
        $content = '';
        if ($json !== null) {
            $headers[] = 'Content-Type: application/json';
            $content = json_encode($json);
        }
        $context = stream_context_create(['http' => [
            'method' => $method,
            'header' => implode("\r\n", $headers),
            'content' => $content,
            'ignore_errors' => true,
        ]]);
        $body = file_get_contents('http://127.0.0.1:' . self::$port . $path, false, $context);
        $responseHeaders = http_get_last_response_headers() ?? [];
        preg_match('/\d{3}/', $responseHeaders[0], $m);

        return [(int) $m[0], json_decode((string) $body, true), implode("\n", $responseHeaders)];
    }

    private function token(string $email): string
    {
        $this->assertSame(0, self::artisan('user:create', $email, 'E2E User')[0]);
        [$code, $out] = self::artisan('token:create', $email);
        $this->assertSame(0, $code);
        $this->assertSame(1, preg_match('/^Token: (\S+)$/m', $out, $m));

        return $m[1];
    }

    public function test_full_flow_over_http(): void
    {
        $alice = $this->token('alice@e2e.test');
        $bob = $this->token('bob@e2e.test');

        [$status] = $this->http('GET', '/api/bookmarks');
        $this->assertSame(401, $status);

        [$status, $body, $headers] = $this->http('POST', '/api/bookmarks', $alice, ['url' => 'https://php.net', 'tags' => ['php']]);
        $this->assertSame(201, $status);
        $this->assertStringContainsStringIgnoringCase('content-type: application/json', $headers);
        $id = $body['data']['id'];

        $this->http('POST', '/api/bookmarks', $alice, ['url' => 'https://go.dev', 'title' => 'Go']);

        [$status, $body] = $this->http('GET', '/api/bookmarks', $alice);
        $this->assertSame(200, $status);
        $this->assertSame(['https://go.dev', 'https://php.net'], array_column($body['data'], 'url'));

        [, $body] = $this->http('GET', '/api/bookmarks?tag=php', $alice);
        $this->assertSame(['https://php.net'], array_column($body['data'], 'url'));

        [, $body] = $this->http('GET', '/api/bookmarks', $bob);
        $this->assertSame([], $body['data']);
        [$status] = $this->http('DELETE', "/api/bookmarks/{$id}", $bob);
        $this->assertSame(404, $status);

        [$status] = $this->http('POST', '/api/bookmarks', $alice, ['title' => 'missing url']);
        $this->assertSame(422, $status);

        [$status] = $this->http('DELETE', "/api/bookmarks/{$id}", $alice);
        $this->assertSame(204, $status);
        [, $body] = $this->http('GET', '/api/bookmarks', $alice);
        $this->assertSame(['https://go.dev'], array_column($body['data'], 'url'));
    }
}
