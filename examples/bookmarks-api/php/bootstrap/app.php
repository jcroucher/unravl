<?php

use App\Http\Controllers\BookmarkController;
use App\Http\Middleware\Authenticate;
use App\Http\Middleware\LimitBodySize;
use App\Support\Application;
use App\Support\Database;
use App\Support\Env;
use App\Support\ExceptionHandler;
use App\Support\Router;

// The one place things are wired. $env defaults to the real environment over .env.
return static function (?array $env = null): Application {
    $config = (require __DIR__ . '/../config/app.php')($env ?? Env::load(__DIR__ . '/../.env'));
    $db = Database::fromConfig($config);

    $router = new Router();
    (require __DIR__ . '/../routes/web.php')($router);
    (require __DIR__ . '/../routes/api.php')($router, new BookmarkController($db));

    return new Application(
        $config,
        $db,
        $router,
        middleware: [new LimitBodySize()],
        routeMiddleware: ['auth' => new Authenticate($db)],
        handler: new ExceptionHandler($config['debug']),
    );
};
