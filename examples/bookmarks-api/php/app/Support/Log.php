<?php

namespace App\Support;

use Throwable;

/** Logs to stderr (LOG_CHANNEL=stderr), with credentials removed. */
final class Log
{
    /** Where lines go; tests point it at a memory stream to silence and inspect them. */
    public static string $stream = 'php://stderr';

    public static function error(string|Throwable $error): void
    {
        $line = $error instanceof Throwable
            ? get_class($error) . ': ' . $error->getMessage() . ' at ' . $error->getFile() . ':' . $error->getLine()
            : $error;
        file_put_contents(self::$stream, '[' . gmdate('Y-m-d H:i:s') . '] production.ERROR: ' . self::redact($line) . "\n", FILE_APPEND);
    }

    /** Replace "scheme://user:password@" with "scheme://[redacted]@". */
    public static function redact(string $text): string
    {
        return preg_replace('~([a-z][a-z0-9+.\-]*://)[^/\n]*@~i', '$1[redacted]@', $text) ?? '[unprintable]';
    }
}
