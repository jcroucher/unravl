<?php

namespace App\Support;

/**
 * Verb + path → action. `{id}` matches ASCII digits that fit a signed 64-bit integer;
 * anything else in that segment is a different (unknown) path.
 */
final class Router
{
    /** @var list<array{method: string, path: string, regex: string, action: callable, middleware: list<string>, readsInput: bool}> */
    private array $routes = [];

    public function get(string $path, callable $action, array $middleware = [], bool $readsInput = true): void
    {
        $this->add('GET', $path, $action, $middleware, $readsInput);
    }

    public function post(string $path, callable $action, array $middleware = []): void
    {
        $this->add('POST', $path, $action, $middleware, true);
    }

    public function delete(string $path, callable $action, array $middleware = []): void
    {
        $this->add('DELETE', $path, $action, $middleware, true);
    }

    private function add(string $method, string $path, callable $action, array $middleware, bool $readsInput): void
    {
        $regex = '#^' . str_replace('\{id\}', '(?<id>[0-9]+)', preg_quote($path, '#')) . '$#';
        $this->routes[] = compact('method', 'path', 'regex', 'action', 'middleware', 'readsInput');
    }

    /**
     * The route for this method and path, with its parameters.
     * OPTIONS on a known path answers 200 with Allow; unknown path 404; wrong verb 405.
     *
     * @return array{0: array, 1: array<string, int>}|Response
     */
    public function match(string $method, string $path): array|Response
    {
        $allowed = [];
        foreach ($this->routes as $route) {
            if (!preg_match($route['regex'], $path, $m) || !self::fitsInt64($m['id'] ?? '0')) {
                continue;
            }
            if ($route['method'] === $method || ($method === 'HEAD' && $route['method'] === 'GET')) {
                return [$route, isset($m['id']) ? ['id' => (int) $m['id']] : []];
            }
            array_push($allowed, ...($route['method'] === 'GET' ? ['GET', 'HEAD'] : [$route['method']]));
        }
        if ($allowed === []) {
            throw new HttpException(404);
        }
        $allowed = array_unique($allowed);
        sort($allowed);
        $allow = implode(', ', $allowed);
        if ($method === 'OPTIONS') {
            return new Response(200, ['Allow' => $allow]);
        }
        throw new HttpException(405, null, ['Allow' => $allow]);
    }

    private static function fitsInt64(string $digits): bool
    {
        $digits = ltrim($digits, '0');

        return strlen($digits) < 19 || (strlen($digits) === 19 && strcmp($digits, '9223372036854775807') <= 0);
    }
}
