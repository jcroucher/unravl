<?php

namespace App\Support;

use Throwable;

/** Turns every error into a response: JSON under /api/ or for JSON clients, a small HTML page otherwise. */
final class ExceptionHandler
{
    public function __construct(private bool $debug)
    {
    }

    public function render(Request $request, Throwable $e): Response
    {
        if ($e instanceof ValidationException) {
            return Response::json(422, ['message' => $e->getMessage(), 'errors' => $e->errors]);
        }
        if ($e instanceof HttpException) {
            [$status, $message, $headers] = [$e->status, $e->getMessage(), $e->headers];
        } else {
            Log::error($e);
            [$status, $message, $headers] = [500, $this->debug ? Log::redact($e->getMessage()) : 'Server Error', []];
        }

        if (str_starts_with($request->rawPath(), '/api/') || $request->expectsJson()) {
            return Response::json($status, ['message' => $message], $headers);
        }
        $title = htmlspecialchars("$status $message", ENT_QUOTES | ENT_SUBSTITUTE, 'UTF-8');
        $html = "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>$title</title></head>"
            . "<body><h1>$title</h1></body></html>\n";

        return new Response($status, ['Content-Type' => 'text/html; charset=UTF-8'] + $headers, $html);
    }
}
