<?php

use App\Support\Response;
use App\Support\Router;

return static function (Router $router): void {
    // Health: no auth, no database, never reads input.
    $router->get('/up', fn () => Response::json(200, ['status' => 'up']), readsInput: false);
};
