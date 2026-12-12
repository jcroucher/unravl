<?php

use App\Http\Controllers\BookmarkController;
use App\Support\Router;

return static function (Router $router, BookmarkController $bookmarks): void {
    $router->get('/api/bookmarks', $bookmarks->index(...), ['auth']);
    $router->post('/api/bookmarks', $bookmarks->store(...), ['auth']);
    $router->delete('/api/bookmarks/{id}', $bookmarks->destroy(...), ['auth']);
};
