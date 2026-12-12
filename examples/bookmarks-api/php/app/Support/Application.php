<?php

namespace App\Support;

use Closure;
use Throwable;

/** The HTTP kernel: route → global middleware → route middleware → input → action; errors in one place. */
final class Application
{
    /**
     * @param list<object> $middleware global, run after routing (objects with handle(Request, Closure): Response)
     * @param array<string, object> $routeMiddleware by name, as routes list them
     */
    public function __construct(
        public readonly array $config,
        public readonly Database $db,
        private Router $router,
        private array $middleware,
        private array $routeMiddleware,
        private ExceptionHandler $handler,
    ) {
    }

    public function handle(Request $request): Response
    {
        try {
            $response = $this->dispatch($request);
        } catch (Throwable $e) {
            $response = $this->handler->render($request, $e);
        }
        $response->headers += ['X-Content-Type-Options' => 'nosniff', 'X-Frame-Options' => 'SAMEORIGIN'];
        if ($request->method === 'HEAD') {
            $response->body = '';
        }

        return $response;
    }

    private function dispatch(Request $request): Response
    {
        $request->path = $request->decodedPath();
        $match = $this->router->match($request->method, $request->path);
        if ($match instanceof Response) {
            return $match;   // OPTIONS
        }
        [$route, $request->params] = $match;

        $action = function (Request $request) use ($route): Response {
            if ($route['readsInput']) {
                $request->parseInput();
            }

            return ($route['action'])($request, ...$request->params);
        };
        $layers = [...$this->middleware, ...array_map(fn (string $name) => $this->routeMiddleware[$name], $route['middleware'])];
        $next = array_reduce(array_reverse($layers), fn (Closure $next, object $layer) => fn (Request $r) => $layer->handle($r, $next), $action);

        return $next($request);
    }
}
