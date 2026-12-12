<?php

namespace App\Support;

use RuntimeException;

/** abort(status, message): an early return with an HTTP status, rendered by the ExceptionHandler. */
final class HttpException extends RuntimeException
{
    public const MESSAGES = [
        400 => 'Bad Request',
        401 => 'Unauthenticated.',
        404 => 'Not Found',
        405 => 'Method Not Allowed',
        413 => 'The POST data is too large.',
        500 => 'Server Error',
    ];

    public function __construct(public readonly int $status, ?string $message = null, public readonly array $headers = [])
    {
        parent::__construct($message ?? self::MESSAGES[$status] ?? 'Error');
    }
}
