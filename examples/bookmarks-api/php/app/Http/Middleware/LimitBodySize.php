<?php

namespace App\Http\Middleware;

use App\Support\HttpException;
use App\Support\Request;
use App\Support\Response;
use Closure;

/** 413 for a body over 2 MiB, after routing and before auth. */
final class LimitBodySize
{
    public const MAX_BYTES = 2_097_152;

    public function handle(Request $request, Closure $next): Response
    {
        $declared = $request->header('Content-Length');
        if (($declared !== null && ctype_digit($declared) && (strlen(ltrim($declared, "0")) > 9 || (int) $declared > self::MAX_BYTES))
            || strlen($request->content) > self::MAX_BYTES) {
            throw new HttpException(413);
        }

        return $next($request);
    }
}
