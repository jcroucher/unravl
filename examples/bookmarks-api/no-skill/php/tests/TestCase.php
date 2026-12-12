<?php

declare(strict_types=1);

namespace Tests;

use Bookmarks\App;
use Bookmarks\Database;
use Bookmarks\Http\Request;
use Bookmarks\Http\Response;
use Bookmarks\Users;
use PDO;

abstract class TestCase extends \PHPUnit\Framework\TestCase
{
    protected PDO $pdo;
    protected App $app;

    protected function setUp(): void
    {
        $this->pdo = Database::connect(':memory:');
        Database::migrate($this->pdo);
        $this->app = new App($this->pdo);
    }

    /** @return array{0:int,1:string} user id and token */
    protected function userWithToken(string $email = 'alice@example.com'): array
    {
        $users = new Users($this->pdo);
        $user = $users->create($email, 'Test User');

        return [$user['id'], $users->createToken($user['id'])];
    }

    protected function call(string $method, string $uri, ?string $token = null, mixed $json = null, ?string $rawBody = null): Response
    {
        $path = (string) parse_url($uri, PHP_URL_PATH);
        parse_str((string) parse_url($uri, PHP_URL_QUERY), $query);
        $headers = ['accept' => 'application/json'];
        if ($token !== null) {
            $headers['authorization'] = "Bearer {$token}";
        }
        $body = $rawBody ?? ($json === null ? '' : json_encode($json));
        if ($body !== '') {
            $headers['content-type'] = 'application/json';
        }

        $response = $this->app->handle(new Request($method, $path, $query, $headers, $body));
        // Round-trip through JSON so tests see exactly what a client would.
        if ($response->status !== 204) {
            return new Response($response->status, json_decode($response->body(), true), $response->headers);
        }

        return $response;
    }
}
