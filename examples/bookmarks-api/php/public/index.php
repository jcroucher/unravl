<?php

// Front controller: build the app, handle the request, send the response.

ini_set('display_errors', '0');
ini_set('log_errors', '0');
ini_set('default_mimetype', '');   // no Content-Type on a 204
error_reporting(E_ALL);
set_error_handler(static fn (int $no, string $msg, string $file, int $line) => throw new ErrorException($msg, 0, $no, $file, $line));

require __DIR__ . '/../vendor/autoload.php';

use App\Support\Log;
use App\Support\Request;
use App\Support\Response;

try {
    $response = (require __DIR__ . '/../bootstrap/app.php')()->handle(Request::fromGlobals());
} catch (Throwable $e) {   // bootstrap failed (bad config): log the detail, answer a plain 500
    Log::error($e);
    $response = new Response(500, ['Content-Type' => 'text/plain; charset=UTF-8', 'X-Content-Type-Options' => 'nosniff', 'X-Frame-Options' => 'SAMEORIGIN'], "Server Error\n");
}
$response->send();
