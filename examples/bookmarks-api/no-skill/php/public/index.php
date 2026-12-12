<?php

declare(strict_types=1);

require dirname(__DIR__) . '/src/bootstrap.php';

use Bookmarks\App;
use Bookmarks\Database;
use Bookmarks\Http\Request;

(new App(Database::connect()))->handle(Request::fromGlobals())->send();
